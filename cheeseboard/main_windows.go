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
	"net/netip"
	"runtime"
	"strconv"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/skip2/go-qrcode"
)

//go:embed all:web
var embedded embed.FS

type networkAddress struct {
	label string
	ip    string
}

func networkAddresses() []networkAddress {
	addresses := []networkAddress{{label: "This computer only (127.0.0.1)", ip: "127.0.0.1"}}
	interfaces, _ := net.Interfaces()
	for _, adapter := range interfaces {
		if adapter.Flags&net.FlagUp == 0 {
			continue
		}
		assigned, _ := adapter.Addrs()
		for _, address := range assigned {
			prefix, err := netip.ParsePrefix(address.String())
			if err == nil && prefix.Addr().Is4() && prefix.Addr().IsPrivate() {
				ip := prefix.Addr().String()
				addresses = append(addresses, networkAddress{label: adapter.Name + " (" + ip + ")", ip: ip})
			}
		}
	}
	return addresses
}

func main() {
	runtime.LockOSThread()
	port := flag.Int("port", 8787, "TCP port to listen on")
	certificate := flag.String("cert", "", "PEM TLS certificate and optional chain")
	key := flag.String("key", "", "PEM TLS private key")
	hostname := flag.String("hostname", "", "browser hostname covered by the TLS certificate")
	flag.Parse()
	if err := run(*port, *certificate, *key, *hostname); err != nil {
		walk.MsgBox(nil, "Cheese Board", err.Error(), walk.MsgBoxIconError)
	}
}

func run(port int, certificate, key, hostname string) error {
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
	return desktop(port, hostname, config, assets)
}

func desktop(port int, hostname string, tlsConfig *tls.Config, assets fs.FS) error {
	addresses := networkAddresses()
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
	var receiver *board
	var server *http.Server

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
		approve.SetEnabled(waiting != "")
		revoke.SetEnabled(paired || waiting != "" || value != "")
		if value != "" {
			code.SetText("Pairing code: " + value)
		} else {
			code.SetText("")
		}
		switch {
		case waiting != "":
			status.SetText("Approve the pairing request from " + waiting)
		case connected != "":
			status.SetText("Connected: " + connected)
		case paired:
			status.SetText("Paired. Waiting for the browser to connect.")
		default:
			status.SetText("Listening. Open the URL on your phone, then show a pairing code.")
		}
	}
	shutDown := func() {
		if receiver == nil {
			return
		}
		receiver.resetPairing(true)
		_ = server.Close()
		receiver, server = nil, nil
		qr.SetImage(nil)
		if bitmap != nil {
			bitmap.Dispose()
			bitmap = nil
		}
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
		if tlsConfig == nil && index != 0 && !allowHTTP.Checked() {
			showError(errors.New("Configure HTTPS or enable HTTP for a trusted test network."))
			return
		}
		listenAt := net.JoinHostPort(ip, strconv.Itoa(port))
		listener, err := net.Listen("tcp4", listenAt)
		if err != nil {
			showError(err)
			return
		}
		publicHost := ip
		if hostname != "" {
			publicHost = hostname
		}
		if !(tlsConfig == nil && port == 80 || tlsConfig != nil && port == 443) {
			publicHost = net.JoinHostPort(publicHost, strconv.Itoa(port))
		}
		b := newBoard(publicHost, tlsConfig != nil, windowsMouse{}, assets)
		codeImage, err := qrcode.New(b.origin, qrcode.Medium)
		if err == nil {
			bitmap, err = walk.NewBitmapFromImage(codeImage.Image(156))
		}
		if err != nil {
			_ = listener.Close()
			showError(err)
			return
		}
		_ = qr.SetImage(bitmap)
		address.SetText(b.origin)
		if tlsConfig != nil {
			listener = tls.NewListener(listener, tlsConfig)
		}
		s := &http.Server{
			Handler: b, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second,
			WriteTimeout: 40 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10,
		}
		receiver, server = b, s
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
			declarative.Label{Text: "Network address"},
			declarative.ComboBox{AssignTo: &network, Model: labels, CurrentIndex: 0},
			declarative.CheckBox{AssignTo: &allowHTTP, Text: "Allow unencrypted HTTP on a trusted test network", Visible: tlsConfig == nil},
			declarative.Composite{Layout: declarative.HBox{MarginsZero: true}, Children: []declarative.Widget{
				declarative.PushButton{AssignTo: &start, Text: "Start", OnClicked: startServer},
				declarative.PushButton{AssignTo: &stop, Text: "Stop", OnClicked: shutDown},
			}},
			declarative.LineEdit{AssignTo: &address, ReadOnly: true},
			declarative.ImageView{AssignTo: &qr, MinSize: declarative.Size{Width: 156, Height: 156}, Mode: declarative.ImageViewModeCenter},
			declarative.Label{AssignTo: &status, Text: "Stopped"},
			declarative.Label{AssignTo: &code, Text: ""},
			declarative.Composite{Layout: declarative.HBox{MarginsZero: true}, Children: []declarative.Widget{
				declarative.PushButton{AssignTo: &pair, Text: "Show pairing code", OnClicked: func() {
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
