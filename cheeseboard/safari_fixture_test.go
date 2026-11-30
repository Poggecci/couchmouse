//go:build safari_fixture

package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"testing"
	"time"
)

var safariBind = flag.String("safari-bind", "127.0.0.1:0", "test receiver listen address")
var safariHost = flag.String("safari-host", "", "browser-facing hostname, without port")

type safariRecorder struct{}

func (safariRecorder) move(_, _, _ int32) error   { return nil }
func (safariRecorder) button(_ int, _ bool) error { return nil }
func (safariRecorder) available() bool            { return true }

func (safariRecorder) key(usage byte, down bool) error {
	fmt.Printf("KEY %02x %t\n", usage, down)
	return nil
}

func (safariRecorder) text(value string) error {
	fmt.Printf("TEXT %q\n", value)
	return nil
}

// The tagged fixture uses the real browser assets and pairing protocol. Its
// recorder has no native input adapter, even when reached by a remote browser.
func TestSafariFixture(t *testing.T) {
	assets := os.DirFS("web")
	for _, name := range []string{"index.html", "main.dart.js", "assets/FontManifest.json"} {
		if _, err := fs.Stat(assets, name); err != nil {
			t.Fatalf("build CouchMouse Web into cheeseboard/web: %v", err)
		}
	}
	bindHost, _, err := net.SplitHostPort(*safariBind)
	if err != nil || net.ParseIP(bindHost).To4() == nil || bindHost == "0.0.0.0" {
		t.Fatal("safari-bind must specify a concrete IPv4 address and port")
	}
	listener, err := net.Listen("tcp4", *safariBind)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if *safariHost != "" {
		if strings.ContainsAny(*safariHost, ":/\\?#@ \t\r\n") {
			t.Fatal("safari-host must be a hostname without a port")
		}
		host = *safariHost
	}
	recorder := safariRecorder{}
	b := newBoard(net.JoinHostPort(host, port), recorder, assets)
	b.keyboard = recorder
	server := &http.Server{
		Handler: b, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 35 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10,
	}
	defer server.Close()
	defer b.resetPairing(true)
	newLink := func() {
		if err := b.beginPairing(); err != nil {
			t.Fatal(err)
		}
		code, _, _, _ := b.status()
		fmt.Printf("SAFARI_READY %s\n", b.pairingURL(code))
	}
	newLink()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	serverResult := make(chan error, 1)
	go func() { serverResult <- server.Serve(listener) }()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case err := <-serverResult:
			t.Fatal(err)
		case <-ticker.C:
			code, pending, _, paired := b.status()
			if pending != nil {
				b.decidePairing(pending, true)
				fmt.Println("Approved test pairing")
			} else if code == "" && !paired {
				newLink()
			}
		}
	}
}
