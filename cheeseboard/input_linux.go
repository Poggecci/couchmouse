package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/screensaver"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

type x11Desktop struct {
	conn        *xgb.Conn
	root        xproto.Window
	screensaver bool
}

func openDesktop(b *board) (func(), error) {
	if os.Getenv("XDG_SESSION_TYPE") == "wayland" || os.Getenv("WAYLAND_DISPLAY") != "" {
		return nil, errors.New("Cheese Board needs a Linux Xorg session")
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return nil, fmt.Errorf("could not connect to the X11 desktop: %w", err)
	}
	if err := xtest.Init(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("the X11 desktop needs the XTEST extension: %w", err)
	}
	desktop := &x11Desktop{
		conn: conn, root: xproto.Setup(conn).DefaultScreen(conn).Root,
		screensaver: screensaver.Init(conn) == nil,
	}
	b.mouse, b.keyboard = desktop, desktop
	b.wheelUnits = 1 // X11 scroll buttons send whole detents.
	return conn.Close, nil
}

func (d *x11Desktop) available() bool {
	if !d.screensaver {
		return true
	}
	info, err := screensaver.QueryInfo(d.conn, xproto.Drawable(d.root)).Reply()
	return err == nil && (info.State == screensaver.StateOff || info.State == screensaver.StateDisabled)
}

func (d *x11Desktop) move(dx, dy, wheel int32) error {
	if dx != 0 || dy != 0 {
		if err := xtest.FakeInputChecked(d.conn, xproto.MotionNotify, 1, 0, 0, int16(dx), int16(dy), 0).Check(); err != nil {
			return err
		}
	}
	button := byte(4) // X11 wheel up
	if wheel < 0 {
		button = 5
		wheel = -wheel
	}
	for range wheel {
		press := xtest.FakeInputChecked(d.conn, xproto.ButtonPress, button, 0, 0, 0, 0, 0)
		release := xtest.FakeInputChecked(d.conn, xproto.ButtonRelease, button, 0, 0, 0, 0, 0)
		if err := errors.Join(press.Check(), release.Check()); err != nil {
			return err
		}
	}
	return nil
}

func (d *x11Desktop) button(mask int, down bool) error {
	button := [...]byte{1: 1, 2: 3, 4: 2}[mask]
	event := byte(xproto.ButtonRelease)
	if down {
		event = xproto.ButtonPress
	}
	return xtest.FakeInputChecked(d.conn, event, button, 0, 0, 0, 0, 0).Check()
}

func (d *x11Desktop) key(usage byte, down bool) error {
	key := usageEvdev[usage]
	if key == 0 {
		return fmt.Errorf("unsupported keyboard usage %#02x", usage)
	}
	event := byte(xproto.KeyRelease)
	if down {
		event = xproto.KeyPress
	}
	return xtest.FakeInputChecked(d.conn, event, key+8, 0, 0, 0, 0, 0).Check()
}

func (*x11Desktop) text(string) error { return errTextUnavailable }

// USB HID usages mapped to Linux input-event codes. Xorg's evdev keymap
// adds eight to each code, preserving physical positions across layouts.
var usageEvdev = [256]byte{
	0x04: 30, 0x05: 48, 0x06: 46, 0x07: 32, 0x08: 18, 0x09: 33,
	0x0a: 34, 0x0b: 35, 0x0c: 23, 0x0d: 36, 0x0e: 37, 0x0f: 38,
	0x10: 50, 0x11: 49, 0x12: 24, 0x13: 25, 0x14: 16, 0x15: 19,
	0x16: 31, 0x17: 20, 0x18: 22, 0x19: 47, 0x1a: 17, 0x1b: 45,
	0x1c: 21, 0x1d: 44, 0x1e: 2, 0x1f: 3, 0x20: 4, 0x21: 5,
	0x22: 6, 0x23: 7, 0x24: 8, 0x25: 9, 0x26: 10, 0x27: 11,
	0x28: 28, 0x29: 1, 0x2a: 14, 0x2b: 15, 0x2c: 57, 0x2d: 12,
	0x2e: 13, 0x2f: 26, 0x30: 27, 0x31: 43, 0x32: 43, 0x33: 39,
	0x34: 40, 0x35: 41, 0x36: 51, 0x37: 52, 0x38: 53, 0x39: 58,
	0x3a: 59, 0x3b: 60, 0x3c: 61, 0x3d: 62, 0x3e: 63, 0x3f: 64,
	0x40: 65, 0x41: 66, 0x42: 67, 0x43: 68, 0x44: 87, 0x45: 88,
	0x46: 99, 0x47: 70, 0x48: 119, 0x49: 110, 0x4a: 102, 0x4b: 104,
	0x4c: 111, 0x4d: 107, 0x4e: 109, 0x4f: 106, 0x50: 105, 0x51: 108,
	0x52: 103, 0x53: 69, 0x54: 98, 0x55: 55, 0x56: 74, 0x57: 78,
	0x58: 96, 0x59: 79, 0x5a: 80, 0x5b: 81, 0x5c: 75, 0x5d: 76,
	0x5e: 77, 0x5f: 71, 0x60: 72, 0x61: 73, 0x62: 82, 0x63: 83,
	0x64: 86, 0x65: 127,
	0xe0: 29, 0xe1: 42, 0xe2: 56, 0xe3: 125,
	0xe4: 97, 0xe5: 54, 0xe6: 100, 0xe7: 126,
}
