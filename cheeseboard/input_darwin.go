package main

/*
#cgo LDFLAGS: -framework ApplicationServices
#include <ApplicationServices/ApplicationServices.h>
#include <Carbon/Carbon.h>

static bool mousePosition(CGPoint *position) {
	CGEventRef event = CGEventCreate(NULL);
	if (!event) return false;
	*position = CGEventGetLocation(event);
	CFRelease(event);
	return true;
}

static CGEventFlags modifierFlags(unsigned char mask) {
	CGEventFlags flags = 0;
	if (mask & 0x11) flags |= kCGEventFlagMaskControl;
	if (mask & 0x22) flags |= kCGEventFlagMaskShift;
	if (mask & 0x44) flags |= kCGEventFlagMaskAlternate;
	if (mask & 0x88) flags |= kCGEventFlagMaskCommand;
	return flags;
}

static bool postMouse(CGEventType type, CGPoint position, CGMouseButton button,
	int count, unsigned char modifiers) {
	CGEventRef event = CGEventCreateMouseEvent(NULL, type, position, button);
	if (!event) return false;
	CGEventSetIntegerValueField(event, kCGMouseEventClickState, count);
	CGEventSetFlags(event, modifierFlags(modifiers));
	CGEventPost(kCGHIDEventTap, event);
	CFRelease(event);
	return true;
}

static bool postScroll(int distance, unsigned char modifiers) {
	CGEventRef event = CGEventCreateScrollWheelEvent(NULL, kCGScrollEventUnitPixel, 1, distance);
	if (!event) return false;
	CGEventSetFlags(event, modifierFlags(modifiers));
	CGEventPost(kCGHIDEventTap, event);
	CFRelease(event);
	return true;
}

static bool postKey(CGKeyCode key, bool down, bool modifier, unsigned char modifiers,
	const UniChar *text, UniCharCount count) {
	CGEventRef event = CGEventCreateKeyboardEvent(NULL, key, down);
	if (!event) return false;
	if (modifier) CGEventSetType(event, kCGEventFlagsChanged);
	CGEventSetFlags(event, modifierFlags(modifiers));
	if (count) CGEventKeyboardSetUnicodeString(event, count, text);
	CGEventPost(kCGHIDEventTap, event);
	CFRelease(event);
	return true;
}
*/
import "C"

import (
	"errors"
	"math"
	"time"
	"unicode/utf16"
)

type macClick struct {
	position C.CGPoint
	when     time.Time
	count    C.int
}

type macDesktop struct {
	buttons   int
	modifiers byte
	clicks    [5]macClick
}

var macButtons = [5]struct {
	button         C.CGMouseButton
	down, up, drag C.CGEventType
}{
	1: {C.kCGMouseButtonLeft, C.kCGEventLeftMouseDown, C.kCGEventLeftMouseUp, C.kCGEventLeftMouseDragged},
	2: {C.kCGMouseButtonRight, C.kCGEventRightMouseDown, C.kCGEventRightMouseUp, C.kCGEventRightMouseDragged},
	4: {C.kCGMouseButtonCenter, C.kCGEventOtherMouseDown, C.kCGEventOtherMouseUp, C.kCGEventOtherMouseDragged},
}

var errMacEvent = errors.New("could not create a macOS input event")

func openDesktop(b *board) (func(), error) {
	desktop := &macDesktop{}
	if !desktop.available() {
		C.CGRequestPostEventAccess()
		return nil, errors.New("allow Cheese Board to control the Mac in Privacy & Security > Accessibility, then restart it")
	}
	b.mouse, b.keyboard = desktop, desktop
	b.wheelUnits = 40 // Quartz accepts pixel distances for smooth scrolling.
	return func() {}, nil
}

func (*macDesktop) available() bool { return bool(C.CGPreflightPostEventAccess()) }

func (d *macDesktop) move(dx, dy, wheel int32) error {
	if dx != 0 || dy != 0 {
		var position C.CGPoint
		if !C.mousePosition(&position) {
			return errMacEvent
		}
		position.x += C.CGFloat(dx)
		position.y += C.CGFloat(dy)
		kind, button, count := C.CGEventType(C.kCGEventMouseMoved), C.CGMouseButton(C.kCGMouseButtonLeft), C.int(0)
		for _, mask := range []int{1, 2, 4} {
			if d.buttons&mask != 0 {
				kind, button, count = macButtons[mask].drag, macButtons[mask].button, d.clicks[mask].count
				break
			}
		}
		if !C.postMouse(kind, position, button, count, C.uchar(d.modifiers)) {
			return errMacEvent
		}
	}
	if wheel != 0 && !C.postScroll(C.int(wheel), C.uchar(d.modifiers)) {
		return errMacEvent
	}
	return nil
}

func (d *macDesktop) button(mask int, down bool) error {
	var position C.CGPoint
	if !C.mousePosition(&position) {
		return errMacEvent
	}
	button := macButtons[mask]
	kind, click := button.up, d.clicks[mask]
	if down {
		kind = button.down
		now := time.Now()
		distance := math.Hypot(float64(position.x-click.position.x), float64(position.y-click.position.y))
		count := C.int(1)
		if now.Sub(click.when) <= 500*time.Millisecond && distance <= 4 {
			count += click.count
		}
		click = macClick{position: position, when: now, count: count}
	}
	if !C.postMouse(kind, position, button.button, click.count, C.uchar(d.modifiers)) {
		return errMacEvent
	}
	d.clicks[mask] = click
	d.buttons ^= mask
	return nil
}

func (d *macDesktop) key(usage byte, down bool) error {
	if usage == 0x65 { // The Mac keyboard has no application-menu key.
		return nil
	}
	modifier := usage >= 0xe0
	mask := d.modifiers
	if modifier {
		bit := byte(1 << (usage - 0xe0))
		if down {
			mask |= bit
		} else {
			mask &^= bit
		}
	}
	if !C.postKey(usageMac[usage], C.bool(down), C.bool(modifier), C.uchar(mask), nil, 0) {
		return errMacEvent
	}
	d.modifiers = mask
	return nil
}

func (d *macDesktop) text(value string) error {
	for _, char := range value {
		if char == '\n' || char == '\t' {
			usage := byte(0x28)
			if char == '\t' {
				usage = 0x2b
			}
			if err := d.key(usage, true); err != nil {
				return err
			}
			if err := d.key(usage, false); err != nil {
				return err
			}
			continue
		}
		var units [2]C.UniChar
		units[0] = C.UniChar(char)
		count := C.UniCharCount(1)
		if char > 0xffff {
			high, low := utf16.EncodeRune(char)
			units[0], units[1], count = C.UniChar(high), C.UniChar(low), 2
		}
		if !C.postKey(0, true, false, 0, &units[0], count) || !C.postKey(0, false, false, 0, &units[0], count) {
			return errMacEvent
		}
	}
	return nil
}

// USB HID keyboard usages mapped to physical macOS virtual key codes.
var usageMac = [256]C.CGKeyCode{
	0x04: C.kVK_ANSI_A, 0x05: C.kVK_ANSI_B, 0x06: C.kVK_ANSI_C, 0x07: C.kVK_ANSI_D,
	0x08: C.kVK_ANSI_E, 0x09: C.kVK_ANSI_F, 0x0a: C.kVK_ANSI_G, 0x0b: C.kVK_ANSI_H,
	0x0c: C.kVK_ANSI_I, 0x0d: C.kVK_ANSI_J, 0x0e: C.kVK_ANSI_K, 0x0f: C.kVK_ANSI_L,
	0x10: C.kVK_ANSI_M, 0x11: C.kVK_ANSI_N, 0x12: C.kVK_ANSI_O, 0x13: C.kVK_ANSI_P,
	0x14: C.kVK_ANSI_Q, 0x15: C.kVK_ANSI_R, 0x16: C.kVK_ANSI_S, 0x17: C.kVK_ANSI_T,
	0x18: C.kVK_ANSI_U, 0x19: C.kVK_ANSI_V, 0x1a: C.kVK_ANSI_W, 0x1b: C.kVK_ANSI_X,
	0x1c: C.kVK_ANSI_Y, 0x1d: C.kVK_ANSI_Z, 0x1e: C.kVK_ANSI_1, 0x1f: C.kVK_ANSI_2,
	0x20: C.kVK_ANSI_3, 0x21: C.kVK_ANSI_4, 0x22: C.kVK_ANSI_5, 0x23: C.kVK_ANSI_6,
	0x24: C.kVK_ANSI_7, 0x25: C.kVK_ANSI_8, 0x26: C.kVK_ANSI_9, 0x27: C.kVK_ANSI_0,
	0x28: C.kVK_Return, 0x29: C.kVK_Escape, 0x2a: C.kVK_Delete, 0x2b: C.kVK_Tab,
	0x2c: C.kVK_Space, 0x2d: C.kVK_ANSI_Minus, 0x2e: C.kVK_ANSI_Equal,
	0x2f: C.kVK_ANSI_LeftBracket, 0x30: C.kVK_ANSI_RightBracket, 0x31: C.kVK_ANSI_Backslash,
	0x32: C.kVK_ANSI_Backslash, 0x33: C.kVK_ANSI_Semicolon, 0x34: C.kVK_ANSI_Quote,
	0x35: C.kVK_ANSI_Grave, 0x36: C.kVK_ANSI_Comma, 0x37: C.kVK_ANSI_Period,
	0x38: C.kVK_ANSI_Slash, 0x39: C.kVK_CapsLock,
	0x3a: C.kVK_F1, 0x3b: C.kVK_F2, 0x3c: C.kVK_F3, 0x3d: C.kVK_F4, 0x3e: C.kVK_F5,
	0x3f: C.kVK_F6, 0x40: C.kVK_F7, 0x41: C.kVK_F8, 0x42: C.kVK_F9, 0x43: C.kVK_F10,
	0x44: C.kVK_F11, 0x45: C.kVK_F12, 0x46: C.kVK_F13, 0x47: C.kVK_F14, 0x48: C.kVK_F15,
	0x49: C.kVK_Help, 0x4a: C.kVK_Home, 0x4b: C.kVK_PageUp, 0x4c: C.kVK_ForwardDelete,
	0x4d: C.kVK_End, 0x4e: C.kVK_PageDown, 0x4f: C.kVK_RightArrow, 0x50: C.kVK_LeftArrow,
	0x51: C.kVK_DownArrow, 0x52: C.kVK_UpArrow, 0x53: C.kVK_ANSI_KeypadClear,
	0x54: C.kVK_ANSI_KeypadDivide, 0x55: C.kVK_ANSI_KeypadMultiply, 0x56: C.kVK_ANSI_KeypadMinus,
	0x57: C.kVK_ANSI_KeypadPlus, 0x58: C.kVK_ANSI_KeypadEnter,
	0x59: C.kVK_ANSI_Keypad1, 0x5a: C.kVK_ANSI_Keypad2, 0x5b: C.kVK_ANSI_Keypad3,
	0x5c: C.kVK_ANSI_Keypad4, 0x5d: C.kVK_ANSI_Keypad5, 0x5e: C.kVK_ANSI_Keypad6,
	0x5f: C.kVK_ANSI_Keypad7, 0x60: C.kVK_ANSI_Keypad8, 0x61: C.kVK_ANSI_Keypad9,
	0x62: C.kVK_ANSI_Keypad0, 0x63: C.kVK_ANSI_KeypadDecimal, 0x64: C.kVK_ISO_Section,
	0xe0: C.kVK_Control, 0xe1: C.kVK_Shift, 0xe2: C.kVK_Option, 0xe3: C.kVK_Command,
	0xe4: C.kVK_RightControl, 0xe5: C.kVK_RightShift, 0xe6: C.kVK_RightOption, 0xe7: C.kVK_RightCommand,
}
