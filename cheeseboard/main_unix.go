//go:build linux || (darwin && cgo)

package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/skip2/go-qrcode"
)

func main() {
	ip := flag.String("listen", "127.0.0.1", "local IPv4 address to listen on")
	port := flag.Int("port", 8787, "TCP port to listen on")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runTerminal(ctx, *ip, *port); err != nil {
		fmt.Fprintln(os.Stderr, "Cheese Board:", err)
		os.Exit(1)
	}
}

func runTerminal(ctx context.Context, address string, port int) error {
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return fmt.Errorf("invalid -listen address: %w", err)
	}
	assets, err := receiverAssets(port)
	if err != nil {
		return err
	}
	listener, err := listenReceiver(ip, port)
	if err != nil {
		return err
	}
	defer listener.Close()
	b := newBoard(receiverAddress(ip.String(), port), nil, assets)
	closeDesktop, err := openDesktop(b)
	if err != nil {
		return err
	}
	defer closeDesktop()
	s := receiverServer(b)
	defer s.Close()
	defer b.resetPairing(true)
	served := make(chan error, 1)
	go func() { served <- s.Serve(listener) }()

	fmt.Println("Cheese Board is listening at", b.origin)
	if !ip.IsLoopback() {
		fmt.Println("Use a trusted local network. Pairing and input are unencrypted.")
	}
	const help = "Commands: approve <phone phrase>, deny, new, revoke, quit"
	fmt.Println(help)
	commands := make(chan string)
	go func() {
		defer close(commands)
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			select {
			case commands <- strings.TrimSpace(scanner.Text()):
			case <-ctx.Done():
				return
			}
		}
	}()

	var lastCode, lastConnected string
	var displayedRequest *pairingRequest
	refresh := func() error {
		code, waiting, connected, paired := b.status()
		if code == "" && waiting == nil && !paired {
			if err := b.beginPairing(); err != nil {
				return err
			}
			code, _, _, _ = b.status()
		}
		if code != "" && code != lastCode {
			link := b.pairingURL(code)
			fmt.Printf("\nPairing code %s\n%s\n", code, link)
			if !ip.IsLoopback() {
				qr, err := qrcode.New(link, qrcode.Medium)
				if err != nil {
					return err
				}
				fmt.Print(qr.ToSmallString(false))
			}
		}
		if waiting != nil && waiting != displayedRequest {
			fmt.Printf("\nPairing request from %s\n%s\n", waiting.peer, waiting.phrase)
			fmt.Println("If the phrases match, type approve followed by the phrase from your phone. Otherwise type deny.")
		}
		if connected != "" && connected != lastConnected {
			fmt.Println("Connected:", connected)
		}
		lastCode, displayedRequest, lastConnected = code, waiting, connected
		return nil
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := refresh(); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case err := <-served:
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		case <-ticker.C:
		case command, ok := <-commands:
			if !ok || command == "quit" {
				return nil
			}
			action, phrase, _ := strings.Cut(command, " ")
			switch action {
			case "approve":
				if displayedRequest == nil || displayedRequest.phrase != phrase || !b.decidePairing(displayedRequest, true) {
					fmt.Println("Approval requires the phrase from your phone and an active pairing request.")
				}
			case "deny":
				b.decidePairing(displayedRequest, false)
			case "new":
				if err := b.beginPairing(); err != nil {
					return err
				}
			case "revoke":
				b.resetPairing(false)
			case "":
			default:
				fmt.Println(help)
			}
		}
	}
}
