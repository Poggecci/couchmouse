package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	sendInputProc            = user32.NewProc("SendInput")
	openInputDesktop         = user32.NewProc("OpenInputDesktop")
	closeDesktop             = user32.NewProc("CloseDesktop")
	getUserObjectInformation = user32.NewProc("GetUserObjectInformationW")
)

type windowsMouse struct{}

// Win32 INPUT starts with a DWORD and an aligned union whose largest member is
// MOUSEINPUT. Go aligns the nested struct and its ULONG_PTR on each target.
type input struct {
	kind  uint32
	mouse mouseInput
}

type mouseInput struct {
	dx, dy      int32
	data, flags uint32
	time        uint32
	extra       uintptr
}

func inject(event mouseInput) error {
	return injectInputs([]input{{mouse: event}})
}

func injectInputs(packets []input) error {
	if len(packets) == 0 {
		return nil
	}
	n, _, err := sendInputProc.Call(uintptr(len(packets)), uintptr(unsafe.Pointer(&packets[0])), unsafe.Sizeof(packets[0]))
	if n != uintptr(len(packets)) {
		return fmt.Errorf("SendInput delivered %d of %d events: %w", n, len(packets), err)
	}
	return nil
}

func (windowsMouse) move(dx, dy, wheel int32) error {
	if dx != 0 || dy != 0 {
		if err := inject(mouseInput{dx: dx, dy: dy, flags: 0x0001}); err != nil {
			return err
		}
	}
	if wheel != 0 {
		return inject(mouseInput{data: uint32(wheel), flags: 0x0800})
	}
	return nil
}

func (windowsMouse) button(mask int, down bool) error {
	var flag uint32
	switch mask {
	case 1:
		flag = 0x0002 // MOUSEEVENTF_LEFTDOWN
	case 2:
		flag = 0x0008 // MOUSEEVENTF_RIGHTDOWN
	case 4:
		flag = 0x0020 // MOUSEEVENTF_MIDDLEDOWN
	default:
		return fmt.Errorf("invalid button %d", mask)
	}
	if !down {
		flag <<= 1 // The respective UP flag immediately follows each DOWN flag.
	}
	return inject(mouseInput{flags: flag})
}

func (windowsMouse) available() bool {
	const desktopReadObjects = 0x0001
	const userObjectName = 2
	desktop, _, _ := openInputDesktop.Call(0, 0, desktopReadObjects)
	if desktop == 0 {
		return false
	}
	defer closeDesktop.Call(desktop)
	var name [64]uint16
	var size uint32
	valid, _, _ := getUserObjectInformation.Call(desktop, userObjectName,
		uintptr(unsafe.Pointer(&name[0])), unsafe.Sizeof(name), uintptr(unsafe.Pointer(&size)))
	return valid != 0 && windows.UTF16ToString(name[:]) == "Default"
}
