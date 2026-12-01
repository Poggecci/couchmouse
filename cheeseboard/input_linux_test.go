package main

import (
	"os"
	"testing"

	"github.com/jezek/xgb/xproto"
)

func TestX11DesktopInput(t *testing.T) {
	if os.Getenv("CHEESEBOARD_TEST_X11") != "1" {
		t.Skip("run with CHEESEBOARD_TEST_X11=1 on an isolated Xvfb display")
	}
	b := &board{}
	closeDesktop, err := openDesktop(b)
	if err != nil {
		t.Fatal(err)
	}
	defer closeDesktop()
	desktop := b.mouse.(*x11Desktop)
	if !desktop.available() {
		t.Fatal("Xvfb desktop is unavailable")
	}
	input := inputSession{mouse: b.mouse, keyboard: b.keyboard, wheelUnits: b.wheelUnits}
	defer input.release()
	position := func() *xproto.QueryPointerReply {
		t.Helper()
		result, err := xproto.QueryPointer(desktop.conn, desktop.root).Reply()
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	keyDown := func() bool {
		t.Helper()
		result, err := xproto.QueryKeymap(desktop.conn).Reply()
		if err != nil {
			t.Fatal(err)
		}
		const x11A = 38
		return result.Keys[x11A/8]&(1<<(x11A%8)) != 0
	}
	before := position()
	for _, report := range []string{
		`{"type":"buttons","mask":1}`,
		`{"type":"move","dx":15,"dy":-10,"wheel":0}`,
		`{"type":"keyboard","keys":[0,0,4,0,0,0,0,0]}`,
	} {
		if _, err := input.handle([]byte(report)); err != nil {
			t.Fatal(err)
		}
	}
	after := position()
	if after.RootX <= before.RootX || after.RootY >= before.RootY || after.Mask&xproto.KeyButMaskButton1 == 0 {
		t.Fatalf("pointer did not drag: before=%+v, after=%+v", before, after)
	}
	if !keyDown() {
		t.Fatal("A key was not pressed")
	}
	input.release()
	if position().Mask&xproto.KeyButMaskButton1 != 0 || keyDown() {
		t.Fatal("session release left X11 input held")
	}
}
