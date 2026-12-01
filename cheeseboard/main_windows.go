package main

import (
	"errors"
	"flag"
	"io/fs"
	"net/http"
	"runtime"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/skip2/go-qrcode"
)

func main() {
	runtime.LockOSThread()
	port := flag.Int("port", 8787, "TCP port to listen on")
	startLAN := flag.Bool("start-lan", false, "start listening on the selected LAN adapter at launch")
	flag.Parse()
	if err := run(*port, *startLAN); err != nil {
		walk.MsgBox(nil, "Cheese Board", err.Error(), walk.MsgBoxIconError)
	}
}

func run(port int, startLAN bool) error {
	assets, err := receiverAssets(port)
	if err != nil {
		return err
	}
	return desktop(port, assets, startLAN)
}

func desktop(port int, assets fs.FS, startLAN bool) error {
	addresses := networkAddresses()
	if startLAN && addresses[0].ip.IsLoopback() {
		return errors.New("No LAN address is available. Connect this PC to Ethernet or Wi-Fi and reopen Cheese Board.")
	}
	labels := make([]string, len(addresses))
	for i, address := range addresses {
		labels[i] = address.label
	}
	var window *walk.MainWindow
	var network *walk.ComboBox
	var start, stop, pair, approve, deny, revoke *walk.PushButton
	var address *walk.LineEdit
	var status, code *walk.Label
	var qr *walk.ImageView
	var bitmap *walk.Bitmap
	var qrValue string
	var receiver *board
	var server *http.Server
	var desktopOnly bool
	var displayedRequest *pairingRequest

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
		stop.SetEnabled(listening)
		pair.SetEnabled(listening)
		if !listening {
			displayedRequest = nil
			address.SetText("")
			status.SetText("Stopped")
			code.SetText("")
			approve.SetEnabled(false)
			deny.SetEnabled(false)
			revoke.SetEnabled(false)
			return
		}
		value, waiting, connected, paired := receiver.status()
		if value == "" && waiting == nil && !paired {
			if err := receiver.beginPairing(); err != nil {
				status.SetText("Could not generate a pairing code. Select New pairing code to try again.")
				return
			}
			value, waiting, connected, paired = receiver.status()
		}
		displayedRequest = waiting
		pair.SetEnabled(waiting == nil)
		approve.SetEnabled(waiting != nil)
		deny.SetEnabled(waiting != nil)
		revoke.SetEnabled(paired)
		if waiting != nil {
			code.SetText(waiting.phrase)
		} else if value != "" {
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
		case waiting != nil:
			status.SetText("Match the phrase on your phone. Request from " + waiting.peer)
		case connected != "":
			status.SetText("Connected: " + connected)
		case paired:
			status.SetText("Paired. Waiting for the browser to connect.")
		case desktopOnly:
			status.SetText("Desktop-only test. Open the address above and enter the pairing code.")
		default:
			status.SetText("Scan the QR code with your phone to start pairing.")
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
	decide := func(approved bool) {
		if receiver != nil {
			receiver.decidePairing(displayedRequest, approved)
			refresh()
		}
	}
	startServer := func() {
		index := network.CurrentIndex()
		if index < 0 {
			return
		}
		ip := addresses[index].ip
		loopback := ip.IsLoopback()
		listener, err := listenReceiver(ip, port)
		if err != nil {
			showError(err)
			return
		}
		b := newBoard(receiverAddress(ip.String(), port), windowsMouse{}, assets)
		b.keyboard = windowsKeyboard{}
		if bus, err := openGamepadBus(); err == nil {
			bus.close()
			b.newGamepad = newWindowsGamepad
		}
		address.SetText(b.origin)
		s := receiverServer(b)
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
			declarative.Label{Text: "Use a trusted local network. Pairing and input are unencrypted."},
			declarative.Composite{Layout: declarative.HBox{MarginsZero: true}, Children: []declarative.Widget{
				declarative.PushButton{AssignTo: &start, Text: "Start", OnClicked: startServer},
				declarative.PushButton{AssignTo: &stop, Text: "Stop", OnClicked: shutDown},
			}},
			declarative.LineEdit{AssignTo: &address, ReadOnly: true},
			declarative.ImageView{AssignTo: &qr, MinSize: declarative.Size{Width: 156, Height: 156}, Mode: declarative.ImageViewModeCenter},
			declarative.Label{AssignTo: &status, Text: "Stopped"},
			declarative.Label{AssignTo: &code, Text: "", Font: declarative.Font{PointSize: 13, Bold: true}},
			declarative.Composite{Layout: declarative.HBox{MarginsZero: true}, Children: []declarative.Widget{
				declarative.PushButton{AssignTo: &pair, Text: "New pairing code", OnClicked: func() {
					if err := receiver.beginPairing(); err != nil {
						showError(err)
					}
					refresh()
				}},
				declarative.PushButton{AssignTo: &approve, Text: "Approve", OnClicked: func() { decide(true) }},
				declarative.PushButton{AssignTo: &deny, Text: "Deny", OnClicked: func() { decide(false) }},
				declarative.PushButton{AssignTo: &revoke, Text: "Revoke", OnClicked: func() { receiver.resetPairing(false); refresh() }},
			}},
		},
	}
	if err := form.Create(); err != nil {
		return err
	}
	refresh()
	if startLAN {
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
