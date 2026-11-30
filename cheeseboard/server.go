package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	protocol      = "cheeseboard.v0"
	sessionCookie = "cheeseboard_session"
	inputLease    = time.Second
)

type desktopMouse interface {
	move(dx, dy, wheel int32) error
	button(mask int, down bool) error
	available() bool
}

type pairingRequest struct {
	peer     string
	phrase   string
	deadline time.Time
	hash     [sha256.Size]byte
	decided  chan struct{}
	approved bool
}

var pairingPhrase = regexp.MustCompile(`^[a-z]{3,8} [a-z]{3,8} [a-z]{3,8}$`)

type controller struct {
	stop context.CancelFunc
	done chan struct{}
	peer string
}

type board struct {
	address    string
	origin     string
	mouse      desktopMouse
	assets     http.Handler
	keyboard   desktopKeyboard
	newGamepad func() (desktopGamepad, error)
	wheelUnits float64

	mu         sync.Mutex
	closed     bool
	code       string
	expires    time.Time
	attempts   int
	pending    *pairingRequest
	credential [sha256.Size]byte
	paired     bool
	active     *controller
}

func newBoard(address string, mouse desktopMouse, assets fs.FS) *board {
	return &board{
		address: address, origin: "http://" + address,
		mouse: mouse, assets: http.FileServerFS(assets), wheelUnits: 120,
	}
}

func (b *board) beginPairing() error {
	value, err := rand.Int(rand.Reader, big.NewInt(100000000))
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return errors.New("server is stopped")
	}
	b.rejectPending()
	b.code = fmt.Sprintf("%08d", value.Int64())
	b.expires = time.Now().Add(2 * time.Minute)
	b.attempts = 0
	return nil
}

func (b *board) pairingURL(code string) string {
	return b.origin + "/?" + url.Values{"pair": {code}}.Encode()
}

func (b *board) decidePairing(request *pairingRequest, approve bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if request == nil || b.pending != request || request.approved || !time.Now().Before(request.deadline) {
		return false
	}
	if approve {
		request.approved = true
		close(request.decided)
	} else {
		b.rejectPending()
	}
	return true
}

// These helpers run with b.mu held.
func (b *board) rejectPending() {
	if b.pending != nil {
		if !b.pending.approved {
			close(b.pending.decided)
		}
		b.pending = nil
	}
}

func (b *board) revokeController() {
	b.credential = [sha256.Size]byte{}
	b.paired = false
	if b.active != nil {
		b.active.stop()
	}
}

func (b *board) resetPairing(closeBoard bool) {
	b.mu.Lock()
	b.closed = b.closed || closeBoard
	b.code = ""
	b.rejectPending()
	b.revokeController()
	active := b.active
	b.mu.Unlock()
	if closeBoard && active != nil {
		// The hijacked WebSocket owns input cleanup outside http.Server.Close.
		<-active.done
	}
}

func (b *board) status() (code string, waiting *pairingRequest, connected string, paired bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if time.Now().Before(b.expires) {
		code = b.code
	}
	waiting = b.pending
	if b.active != nil {
		connected = b.active.peer
	}
	return code, waiting, connected, b.paired
}

func (b *board) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Host != b.address {
		http.Error(w, "Unexpected host", http.StatusMisdirectedRequest)
		return
	}
	switch r.URL.Path {
	case "/session":
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		b.mu.Lock()
		valid := b.authorized(r)
		b.mu.Unlock()
		if !valid {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if b.newGamepad != nil {
			w.Header().Set("X-Cheese-Board-Gamepad", "xinput")
		}
		w.WriteHeader(http.StatusNoContent)
	case "/pair", "/input":
		w.Header().Set("Cache-Control", "no-store")
		if r.Header.Get("Origin") != b.origin {
			http.Error(w, "Unexpected origin", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/pair" {
			b.pair(w, r)
		} else {
			b.input(w, r)
		}
	default:
		// Each desktop executable ships a matched client and protocol.
		w.Header().Set("Cache-Control", "no-cache")
		if r.URL.Query().Has("pair") {
			w.Header().Set("Cache-Control", "no-store")
		}
		b.assets.ServeHTTP(w, r)
	}
}

func (b *board) pair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var request struct {
		Code   string `json:"code"`
		Phrase string `json:"phrase"`
	}
	if err := decodeJSON(http.MaxBytesReader(w, r.Body, 256), &request); err != nil || !pairingPhrase.MatchString(request.Phrase) {
		http.Error(w, "Invalid pairing request", http.StatusBadRequest)
		return
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(secret[:])
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	pending := &pairingRequest{
		peer: peer, phrase: request.Phrase, hash: sha256.Sum256([]byte(token)), decided: make(chan struct{}),
	}
	b.mu.Lock()
	if b.closed || b.code == "" || time.Now().After(b.expires) || b.attempts >= 5 {
		b.mu.Unlock()
		w.WriteHeader(http.StatusForbidden)
		return
	}
	b.attempts++
	if subtle.ConstantTimeCompare([]byte(request.Code), []byte(b.code)) != 1 {
		b.mu.Unlock()
		w.WriteHeader(http.StatusForbidden)
		return
	}
	b.code = ""
	pending.deadline = time.Now().Add(30 * time.Second)
	b.pending = pending
	b.mu.Unlock()

	timer := time.NewTimer(time.Until(pending.deadline))
	defer timer.Stop()
	defer func() {
		b.mu.Lock()
		if b.pending == pending {
			b.pending = nil
		}
		b.mu.Unlock()
	}()
	select {
	case <-pending.decided:
		b.mu.Lock()
		approved := b.pending == pending && pending.approved && r.Context().Err() == nil
		if approved {
			b.revokeController()
			b.credential = pending.hash
			b.paired = true
			b.pending = nil
		}
		b.mu.Unlock()
		if !approved {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name: sessionCookie, Value: token, Path: "/",
			HttpOnly: true, SameSite: http.SameSiteStrictMode,
		})
		w.WriteHeader(http.StatusNoContent)
	case <-timer.C:
		w.WriteHeader(http.StatusRequestTimeout)
	case <-r.Context().Done():
	}
}

func (b *board) authorized(r *http.Request) bool {
	if !b.paired || b.closed {
		return false
	}
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || len(cookie.Value) != 43 {
		return false
	}
	hash := sha256.Sum256([]byte(cookie.Value))
	return subtle.ConstantTimeCompare(hash[:], b.credential[:]) == 1
}

func (b *board) input(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || r.Header.Get("Sec-WebSocket-Protocol") != protocol {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	b.mu.Lock()
	if !b.authorized(r) {
		b.mu.Unlock()
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if b.active != nil {
		b.mu.Unlock()
		w.WriteHeader(http.StatusConflict)
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	active := &controller{stop: stop, done: make(chan struct{}), peer: peer}
	b.active = active
	b.mu.Unlock()
	inputs := inputSession{mouse: b.mouse, keyboard: b.keyboard, newGamepad: b.newGamepad, wheelUnits: b.wheelUnits}
	defer func() {
		stop()
		inputs.release()
		b.mu.Lock()
		b.active = nil
		close(active.done)
		b.mu.Unlock()
	}()
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{protocol}})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(2048)
	deadline := time.Now().Add(inputLease)
	last := time.Now()
	budget := 120.0
	for {
		readCtx, cancel := context.WithDeadline(ctx, deadline)
		kind, data, err := conn.Read(readCtx)
		cancel()
		if err != nil || ctx.Err() != nil {
			return
		}
		now := time.Now()
		budget = min(120, budget+now.Sub(last).Seconds()*600) - 1
		last = now
		if kind != websocket.MessageText || budget < 0 || !b.mouse.available() {
			return
		}
		reply := "ack"
		ping, err := inputs.handle(data)
		if errors.Is(err, errGamepadUnavailable) {
			reply = "gamepad-unavailable"
		} else if errors.Is(err, errTextUnavailable) {
			reply = "text-unavailable"
		} else if err != nil {
			return
		}
		if ping {
			deadline = now.Add(inputLease)
			reply = "pong"
		}
		writeCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		err = conn.Write(writeCtx, websocket.MessageText, []byte(reply))
		cancel()
		if err != nil {
			return
		}
	}
}

func decodeJSON(reader io.Reader, value any) error {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("extra JSON data")
	}
	return nil
}
