package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
)

type testMouse struct{ events chan string }

func (m testMouse) move(dx, dy, wheel int32) error {
	m.events <- fmt.Sprintf("move %d %d %d", dx, dy, wheel)
	return nil
}

func (m testMouse) button(mask int, down bool) error {
	m.events <- fmt.Sprintf("button %d %t", mask, down)
	return nil
}

func (testMouse) available() bool { return true }

type blockingReleaseMouse struct {
	desktopMouse
	releasing chan struct{}
	resume    chan struct{}
}

func (m blockingReleaseMouse) button(mask int, down bool) error {
	if !down {
		close(m.releasing)
		<-m.resume
	}
	return m.desktopMouse.button(mask, down)
}

func waitEvent(t *testing.T, mouse testMouse, want string) {
	t.Helper()
	select {
	case got := <-mouse.events:
		if got != want {
			t.Fatalf("mouse event = %q, want %q", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("mouse event %q did not arrive", want)
	}
}

func testBoard(t *testing.T, secure bool, configure ...func(*board)) (*board, *http.Client, testMouse) {
	t.Helper()
	server := httptest.NewUnstartedServer(nil)
	mouse := testMouse{events: make(chan string, 32)}
	board := newBoard(server.Listener.Addr().String(), secure, mouse,
		fstest.MapFS{"index.html": {Data: []byte("CouchMouse Web")}})
	for _, setup := range configure {
		setup(board)
	}
	server.Config.Handler = board
	if secure {
		server.StartTLS()
	} else {
		server.Start()
	}
	t.Cleanup(func() { board.resetPairing(true); server.Close() })
	client := server.Client()
	client.Timeout = 3 * time.Second
	client.Jar, _ = cookiejar.New(nil)
	return board, client, mouse
}

func postCode(client *http.Client, origin, source, code string) (*http.Response, error) {
	request, err := http.NewRequest(http.MethodPost, origin+"/pair", strings.NewReader(`{"code":`+fmt.Sprintf("%q", code)+`}`))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Origin", source)
	return client.Do(request)
}

func waitPending(t *testing.T, b *board) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if _, waiting, _, _ := b.status(); waiting != "" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("pairing request did not arrive")
}

func pairBrowser(t *testing.T, b *board, client *http.Client) {
	t.Helper()
	if err := b.beginPairing(); err != nil {
		t.Fatal(err)
	}
	code, _, _, _ := b.status()
	result := make(chan error, 1)
	go func() {
		response, err := postCode(client, b.origin, b.origin, code)
		if err == nil {
			response.Body.Close()
			cookies := response.Cookies()
			if response.StatusCode != http.StatusNoContent || len(cookies) != 1 ||
				!cookies[0].HttpOnly || cookies[0].Secure != b.secure ||
				cookies[0].SameSite != http.SameSiteStrictMode {
				err = fmt.Errorf("unexpected pairing response: %s", response.Status)
			}
		}
		result <- err
	}()
	waitPending(t, b)
	if response, err := client.Get(b.origin + "/session"); err != nil {
		t.Fatal(err)
	} else {
		response.Body.Close()
		if response.StatusCode != http.StatusUnauthorized {
			t.Fatalf("browser authorized before local approval: %s", response.Status)
		}
	}
	b.approve()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func dialBrowser(b *board, client *http.Client) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	endpoint, _ := url.Parse(b.origin + "/input")
	endpoint.Scheme = "ws"
	if b.secure {
		endpoint.Scheme = "wss"
	}
	return websocket.Dial(ctx, endpoint.String(), &websocket.DialOptions{
		HTTPClient: client, Subprotocols: []string{protocol},
		HTTPHeader: http.Header{"Origin": {b.origin}},
	})
}

func sendInput(t *testing.T, c *websocket.Conn, message string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, []byte(message)); err != nil {
		t.Fatal(err)
	}
	_, response, err := c.Read(ctx)
	if err != nil || string(response) != "ack" {
		t.Fatalf("ack = %q, error = %v", response, err)
	}
}

func TestSecureSessionMotionButtonsAndReleaseOnRevocation(t *testing.T) {
	b, client, mouse := testBoard(t, true)
	if conn, response, err := dialBrowser(b, client); err == nil || response == nil || response.StatusCode != 401 {
		if conn != nil {
			conn.CloseNow()
		}
		t.Fatalf("unauthenticated handshake: response %v, error %v", response, err)
	}
	pairBrowser(t, b, client)
	conn, _, err := dialBrowser(b, client)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	sendInput(t, conn, `{"type":"move","dx":0.5,"dy":-0.5,"wheel":0.25}`)
	waitEvent(t, mouse, "move 0 0 30")
	sendInput(t, conn, `{"type":"buttons","mask":3}`)
	waitEvent(t, mouse, "button 1 true")
	waitEvent(t, mouse, "button 2 true")
	sendInput(t, conn, `{"type":"move","dx":0.5,"dy":-0.5,"wheel":-1}`)
	waitEvent(t, mouse, "move 1 -1 -120")
	sendInput(t, conn, `{"type":"buttons","mask":2}`)
	waitEvent(t, mouse, "button 1 false")
	if conn2, response, err := dialBrowser(b, client); err == nil || response == nil || response.StatusCode != 409 {
		if conn2 != nil {
			conn2.CloseNow()
		}
		t.Fatalf("duplicate controller: response %v, error %v", response, err)
	}
	b.resetPairing(false)
	waitEvent(t, mouse, "button 2 false")
	response, err := client.Get(b.origin + "/session")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 401 {
		t.Fatalf("revoked credential: %s", response.Status)
	}
}

func TestQRLoadsAppAndRequiresOneTimeDesktopApproval(t *testing.T) {
	b, client, _ := testBoard(t, false)
	if err := b.beginPairing(); err != nil {
		t.Fatal(err)
	}
	code, _, _, _ := b.status()
	link, err := url.Parse(b.pairingURL(code))
	if err != nil || link.Query().Get("pair") != code {
		t.Fatalf("QR does not carry the current pairing code: %v", err)
	}
	response, err := client.Get(link.String())
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 200 || response.Header.Get("Cache-Control") != "no-store" ||
		response.Header.Get("Referrer-Policy") != "no-referrer" || len(response.Cookies()) != 0 {
		t.Fatalf("unexpected QR landing response: %s", response.Status)
	}

	result := make(chan int, 1)
	go func() {
		reply, err := postCode(client, b.origin, b.origin, link.Query().Get("pair"))
		if err != nil {
			result <- 0
			return
		}
		reply.Body.Close()
		result <- reply.StatusCode
	}()
	waitPending(t, b)
	select {
	case status := <-result:
		t.Fatalf("pairing returned %d before approval", status)
	default:
	}
	b.approve()
	if status := <-result; status != 204 {
		t.Fatalf("pairing after approval = %d", status)
	}
	response, err = postCode(client, b.origin, b.origin, code)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 403 {
		t.Fatalf("QR code replay = %s", response.Status)
	}
}

func TestPingReturnsPong(t *testing.T) {
	b, client, _ := testBoard(t, false)
	pairBrowser(t, b, client)
	conn, _, err := dialBrowser(b, client)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"ping"}`)); err != nil {
		t.Fatal(err)
	}
	_, data, err := conn.Read(ctx)
	if err != nil || string(data) != "pong" {
		t.Fatalf("heartbeat reply = %q, error = %v", data, err)
	}
}

func TestLeaseReleasesHeldButton(t *testing.T) {
	b, client, mouse := testBoard(t, false)
	pairBrowser(t, b, client)
	conn, _, err := dialBrowser(b, client)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	sendInput(t, conn, `{"type":"buttons","mask":1}`)
	waitEvent(t, mouse, "button 1 true")
	waitEvent(t, mouse, "button 1 false")
}

func TestClosingBoardWaitsForHeldButtonRelease(t *testing.T) {
	releasing := make(chan struct{})
	resume := make(chan struct{})
	b, client, mouse := testBoard(t, false, func(b *board) {
		b.mouse = blockingReleaseMouse{desktopMouse: b.mouse, releasing: releasing, resume: resume}
	})
	allowRelease := sync.OnceFunc(func() { close(resume) })
	t.Cleanup(allowRelease)
	pairBrowser(t, b, client)
	conn, _, err := dialBrowser(b, client)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	sendInput(t, conn, `{"type":"buttons","mask":1}`)
	waitEvent(t, mouse, "button 1 true")

	closed := make(chan struct{})
	go func() {
		b.resetPairing(true)
		close(closed)
	}()
	select {
	case <-releasing:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not start releasing inputs")
	}
	select {
	case <-closed:
		t.Fatal("shutdown returned before the held button was released")
	case <-time.After(25 * time.Millisecond):
	}
	allowRelease()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("shutdown did not finish after the held button was released")
	}
	waitEvent(t, mouse, "button 1 false")
}

func TestPairingRejectsInvalidOriginAndLocksAfterFiveAttempts(t *testing.T) {
	b, client, _ := testBoard(t, false)
	if err := b.beginPairing(); err != nil {
		t.Fatal(err)
	}
	code, _, _, _ := b.status()
	for i, source := range []string{"https://other.invalid", b.origin, b.origin, b.origin, b.origin, b.origin, b.origin} {
		attempt := code
		if i > 0 && i < 6 {
			attempt = "invalid"
		}
		response, err := postCode(client, b.origin, source, attempt)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 403 {
			t.Fatalf("attempt %d status = %s", i, response.Status)
		}
	}
}

func TestMalformedMouseFramesDoNotInject(t *testing.T) {
	mouse := testMouse{events: make(chan string, 8)}
	pointer := inputSession{mouse: mouse}
	for _, message := range []string{
		`{"type":"buttons"}`, `{"type":"buttons","mask":8}`,
		`{"type":"move","dx":4097,"dy":0,"wheel":0}`,
		`{"type":"move","dx":0,"dy":0}`, `{"type":"ping"} []`,
		`{"type":"keyboard","key":"a"}`, `{"type":"ping","other":0}`,
	} {
		if _, err := pointer.handle([]byte(message)); err == nil {
			t.Errorf("accepted malformed frame %s", message)
		}
	}
	if len(mouse.events) != 0 {
		t.Fatal("malformed packets reached the input adapter")
	}
}

type testKeys struct{ events chan string }

func (k testKeys) key(usage byte, down bool) error {
	k.events <- fmt.Sprintf("key %02x %t", usage, down)
	return nil
}

func (k testKeys) text(value string) error {
	k.events <- value
	return nil
}

type testPad struct {
	reports chan gamepadReport
	closed  chan struct{}
}

func (p testPad) update(report gamepadReport) error {
	p.reports <- report
	return nil
}

func (p testPad) close() { close(p.closed) }

func TestLANKeyboardTextAndGamepadSharePairedSession(t *testing.T) {
	keys := testKeys{events: make(chan string, 16)}
	pad := testPad{reports: make(chan gamepadReport, 1), closed: make(chan struct{})}
	b, client, _ := testBoard(t, false, func(b *board) {
		b.keyboard = keys
		b.newGamepad = func() (desktopGamepad, error) { return pad, nil }
	})
	pairBrowser(t, b, client)
	response, err := client.Get(b.origin + "/session")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.Header.Get("X-Cheese-Board-Gamepad") != "xinput" {
		t.Fatal("virtual gamepad capability was not advertised")
	}
	conn, _, err := dialBrowser(b, client)
	if err != nil {
		t.Fatal(err)
	}
	sendInput(t, conn, `{"type":"keyboard","keys":[3,0,4,0,0,0,0,0]}`)
	sendInput(t, conn, `{"type":"keyboard","keys":[0,0,0,0,0,0,0,0]}`)
	sendInput(t, conn, `{"type":"text","text":"é🐭\nテスト"}`)
	sendInput(t, conn, `{"type":"gamepad","gamepad":[9,1,-100,200,300,-400,50,255]}`)
	sendInput(t, conn, `{"type":"keyboard","keys":[1,0,5,0,0,0,0,0]}`)
	conn.CloseNow()
	for _, want := range []string{
		"key e1 true", "key e0 true", "key 04 true",
		"key 04 false", "key e0 false", "key e1 false", "é🐭\nテスト",
		"key e0 true", "key 05 true", "key 05 false", "key e0 false",
	} {
		select {
		case got := <-keys.events:
			if got != want {
				t.Fatalf("input = %q, want %q", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("missing input %q", want)
		}
	}
	if got := <-pad.reports; got != (gamepadReport{buttons: 0x5009, leftX: -100, leftY: -200, rightX: 300, rightY: 400, leftTrigger: 50, rightTrigger: 255}) {
		t.Fatalf("unexpected XInput report %+v", got)
	}
	select {
	case <-pad.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("virtual controller was left plugged in after disconnect")
	}
}

func TestRejectMalformedKeyboardTextAndGamepad(t *testing.T) {
	keys := testKeys{events: make(chan string, 16)}
	inputs := inputSession{keyboard: keys}
	for _, frame := range []string{
		`{"type":"keyboard","keys":[256,0,0,0,0,0,0,0]}`,
		`{"type":"keyboard","keys":[0,1,4,0,0,0,0,0]}`,
		`{"type":"keyboard","keys":[0,0,4,4,0,0,0,0]}`,
		`{"type":"keyboard","keys":[0,0,255,0,0,0,0,0]}`,
		`{"type":"text","text":"\u0000"}`,
		`{"type":"text","text":"hi","mask":0}`,
		`{"type":"gamepad","gamepad":[4,0,0,0,0,0,0,0]}`,
		`{"type":"gamepad","gamepad":[0,0,32768,0,0,0,0,0]}`,
		`{"type":"gamepad","gamepad":[0,0,0,0,0,0,256,0]}`,
	} {
		if _, err := inputs.handle([]byte(frame)); err == nil {
			t.Errorf("accepted malformed %s", frame)
		}
	}
	if len(keys.events) != 0 {
		t.Fatal("invalid input reached the keyboard")
	}
}
