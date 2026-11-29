package main

import (
	"crypto/tls"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/skip2/go-qrcode"
)

//go:embed all:web
var embedded embed.FS

type launchOptions struct {
	startLAN  bool
	allowHTTP bool
}

func main() {
	runtime.LockOSThread()
	port := flag.Int("port", 8787, "TCP port to listen on")
	certificate := flag.String("cert", "", "PEM TLS certificate and optional chain")
	key := flag.String("key", "", "PEM TLS private key")
	hostname := flag.String("hostname", "", "browser hostname covered by the TLS certificate")
	var options launchOptions
	flag.BoolVar(&options.startLAN, "start-lan", false, "start listening on the selected LAN adapter at launch")
	flag.BoolVar(&options.allowHTTP, "allow-http", false, "enable unencrypted HTTP on a trusted test network")
	flag.Parse()
	if err := run(*port, *certificate, *key, *hostname, options); err != nil {
		walk.MsgBox(nil, "Cheese Board", err.Error(), walk.MsgBoxIconError)
	}
}

func run(port int, certificate, key, hostname string, options launchOptions) error {
	if port < 1 || port > 65535 {
		return errors.New("The port must be between 1 and 65535.")
	}
	if (certificate == "") != (key == "") || (hostname != "" && certificate == "") {
		return errors.New("HTTPS needs both -cert and -key. Use -hostname for a name covered by that certificate.")
	}
	var config *tls.Config
	if certificate != "" {
		identity, err := tls.LoadX509KeyPair(certificate, key)
		if err != nil {
			return fmt.Errorf("could not load the HTTPS certificate: %w", err)
		}
		config = &tls.Config{Certificates: []tls.Certificate{identity}, MinVersion: tls.VersionTLS12}
	}
	assets, err := fs.Sub(embedded, "web")
	if err != nil {
		return err
	}
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		return errors.New("The CouchMouse Web build is missing. Run tools/build_cheeseboard.ps1 from the repository.")
	}
	return desktop(port, hostname, config, assets, options)
}

func desktop(port int, hostname string, tlsConfig *tls.Config, assets fs.FS, options launchOptions) error {
	addresses := networkAddresses()
	if options.startLAN && addresses[0].ip.IsLoopback() {
		return errors.New("No LAN address is available. Connect this PC to Ethernet or Wi-Fi and reopen Cheese Board.")
	}
	labels := make([]string, len(addresses))
	for i, address := range addresses {
		labels[i] = address.label
	}
	var window *walk.MainWindow
	var network *walk.ComboBox
	var allowHTTP *walk.CheckBox
	var start, stop, pair, approve, revoke *walk.PushButton
	var address *walk.LineEdit
	var status, code *walk.Label
	var qr *walk.ImageView
	var bitmap *walk.Bitmap
	var qrValue string
	var receiver *board
	var server *http.Server
	var desktopOnly bool

	updateQR := func(value string) error {
		if qrValue == value {
			return nil
		}
		var next *walk.Bitmap
		if value != "" {
			image, err := qrcode.New(receiver.pairingURL(value), qrcode.Medium)
			if err != nil {
				return err
			}
			next, err = walk.NewBitmapFromImage(image.Image(156))
			if err != nil {
				return err
			}
		}
		if next == nil {
			qr.SetImage(nil)
		} else {
			qr.SetImage(next)
		}
		if bitmap != nil {
			bitmap.Dispose()
		}
		bitmap, qrValue = next, value
		return nil
	}

	refresh := func() {
		listening := receiver != nil
		start.SetEnabled(!listening)
		network.SetEnabled(!listening)
		allowHTTP.SetEnabled(!listening)
		stop.SetEnabled(listening)
		pair.SetEnabled(listening)
		if !listening {
			address.SetText("")
			status.SetText("Stopped")
			code.SetText("")
			approve.SetEnabled(false)
			revoke.SetEnabled(false)
			return
		}
		value, waiting, connected, paired := receiver.status()
		if value == "" && waiting == "" && !paired {
			if err := receiver.beginPairing(); err != nil {
				status.SetText("Could not generate a pairing code. Select New pairing code to try again.")
				return
			}
			value, waiting, connected, paired = receiver.status()
		}
		pair.SetEnabled(waiting == "")
		approve.SetEnabled(waiting != "")
		revoke.SetEnabled(paired || waiting != "")
		if value != "" {
			code.SetText("Pairing code: " + value)
		} else {
			code.SetText("")
		}
		if !desktopOnly {
			if err := updateQR(value); err != nil {
				status.SetText("Could not display the QR code. Enter the pairing code manually.")
				return
			}
		}
		switch {
		case waiting != "":
			status.SetText("Approve the pairing request from " + waiting)
		case connected != "":
			status.SetText("Connected: " + connected)
		case paired:
			status.SetText("Paired. Waiting for the browser to connect.")
		case desktopOnly:
			status.SetText("Desktop-only test. Open the address above and enter the pairing code.")
		default:
			status.SetText("Scan the QR code with your phone, then approve here.")
		}
	}
	shutDown := func() {
		if receiver == nil {
			return
		}
		receiver.resetPairing(true)
		_ = server.Close()
		_ = updateQR("")
		receiver, server = nil, nil
		refresh()
	}
	showError := func(err error) {
		walk.MsgBox(window, "Cheese Board", err.Error(), walk.MsgBoxIconError)
	}
	startServer := func() {
		index := network.CurrentIndex()
		if index < 0 {
			return
		}
		ip := addresses[index].ip
		loopback := ip.IsLoopback()
		if tlsConfig == nil && !loopback && !allowHTTP.Checked() {
			showError(errors.New("Configure HTTPS or enable HTTP for a trusted test network."))
			return
		}
		listenAt := net.JoinHostPort(ip.String(), strconv.Itoa(port))
		listener, err := net.Listen("tcp4", listenAt)
		if err != nil {
			showError(err)
			return
		}
		publicHost := ip.String()
		if hostname != "" {
			publicHost = hostname
		}
		if !(tlsConfig == nil && port == 80 || tlsConfig != nil && port == 443) {
			publicHost = net.JoinHostPort(publicHost, strconv.Itoa(port))
		}
		b := newBoard(publicHost, tlsConfig != nil, windowsMouse{}, assets)
		b.keyboard = windowsKeyboard{}
		if bus, err := openGamepadBus(); err == nil {
			bus.close()
			b.newGamepad = newWindowsGamepad
		}
		address.SetText(b.origin)
		if tlsConfig != nil {
			listener = tls.NewListener(listener, tlsConfig)
		}
		s := &http.Server{
			Handler: b, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second,
			WriteTimeout: 40 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10,
		}
		receiver, server, desktopOnly = b, s, loopback
		go func() {
			if err := s.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				window.Synchronize(func() {
					if server == s {
						shutDown()
						showError(err)
					}
				})
			}
		}()
		refresh()
	}
	form := declarative.MainWindow{
		AssignTo: &window, Title: "Cheese Board", Size: declarative.Size{Width: 500, Height: 460},
		MinSize: declarative.Size{Width: 460, Height: 420}, Layout: declarative.VBox{},
		Children: []declarative.Widget{
			declarative.Label{Text: "Network for your phone"},
			declarative.ComboBox{AssignTo: &network, Model: labels, CurrentIndex: 0},
			declarative.CheckBox{AssignTo: &allowHTTP, Text: "Allow unencrypted HTTP on a trusted test network", Visible: tlsConfig == nil, Checked: options.allowHTTP},
			declarative.Composite{Layout: declarative.HBox{MarginsZero: true}, Children: []declarative.Widget{
				declarative.PushButton{AssignTo: &start, Text: "Start", OnClicked: startServer},
				declarative.PushButton{AssignTo: &stop, Text: "Stop", OnClicked: shutDown},
			}},
			declarative.LineEdit{AssignTo: &address, ReadOnly: true},
			declarative.ImageView{AssignTo: &qr, MinSize: declarative.Size{Width: 156, Height: 156}, Mode: declarative.ImageViewModeCenter},
			declarative.Label{AssignTo: &status, Text: "Stopped"},
			declarative.Label{AssignTo: &code, Text: ""},
			declarative.Composite{Layout: declarative.HBox{MarginsZero: true}, Children: []declarative.Widget{
				declarative.PushButton{AssignTo: &pair, Text: "New pairing code", OnClicked: func() {
					if err := receiver.beginPairing(); err != nil {
						showError(err)
					}
					refresh()
				}},
				declarative.PushButton{AssignTo: &approve, Text: "Approve", OnClicked: func() { receiver.approve(); refresh() }},
				declarative.PushButton{AssignTo: &revoke, Text: "Revoke", OnClicked: func() { receiver.resetPairing(false); refresh() }},
			}},
		},
	}
	if err := form.Create(); err != nil {
		return err
	}
	refresh()
	if options.startLAN {
		startServer()
	}
	done := make(chan struct{})
	window.Closing().Attach(func(_ *bool, _ walk.CloseReason) {
		close(done)
		shutDown()
	})
	go func() {
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				window.Synchronize(refresh)
			}
		}
	}()
	window.Run()
	return nil
}
