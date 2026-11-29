package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ViGEmBus device interface and public user-mode ABI:
// https://github.com/nefarius/ViGEmClient/blob/master/include/ViGEm/km/BusShared.h
var vigemInterface = windows.GUID{
	Data1: 0x96e42b22, Data2: 0xf5e9, Data3: 0x42f8,
	Data4: [8]byte{0xb0, 0x43, 0xed, 0x0f, 0x93, 0x2f, 0x01, 0x4f},
}

const (
	busWrite      = 0x2a<<16 | 2<<14 // FILE_DEVICE_BUS_EXTENDER, FILE_WRITE_DATA
	vigemPlug     = busWrite | 0x801<<2
	vigemUnplug   = busWrite | 0x802<<2
	vigemVersion  = busWrite | 0x803<<2
	vigemWait     = busWrite | 0x804<<2
	vigemSubmit   = busWrite | 0xa02<<2
	vigemABIMajor = 1
)

type vigemGamepad struct {
	handle windows.Handle
	event  windows.Handle
	serial uint32
}

func openGamepadBus() (*vigemGamepad, error) {
	paths, err := windows.CM_Get_Device_Interface_List("", &vigemInterface, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		name, err := windows.UTF16PtrFromString(path)
		if err != nil {
			continue
		}
		handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
		if err != nil {
			continue
		}
		event, err := windows.CreateEvent(nil, 1, 0, nil)
		if err != nil {
			_ = windows.CloseHandle(handle)
			continue
		}
		bus := &vigemGamepad{handle: handle, event: event}
		check := [2]uint32{8, vigemABIMajor}
		if err := bus.control(vigemVersion, unsafe.Pointer(&check), 8); err == nil {
			return bus, nil
		}
		bus.close()
	}
	return nil, errGamepadUnavailable
}

func newWindowsGamepad() (desktopGamepad, error) {
	bus, err := openGamepadBus()
	if err != nil {
		return nil, err
	}
	type plugRequest struct {
		size, serial, target uint32
		vendor, product      uint16
	}
	request := plugRequest{size: 16, vendor: 0x045e, product: 0x028e}
	// Existing virtual controller applications may already own a slot.
	for serial := uint32(1); serial <= 64; serial++ {
		request.serial = serial
		err = bus.control(vigemPlug, unsafe.Pointer(&request), request.size)
		if err == nil {
			bus.serial = serial
			break
		}
		if err != windows.ERROR_INVALID_PARAMETER && err != windows.ERROR_ALREADY_EXISTS {
			break
		}
	}
	if bus.serial == 0 {
		bus.close()
		return nil, fmt.Errorf("plug virtual Xbox controller: %w", err)
	}
	wait := [2]uint32{8, bus.serial}
	if err := bus.control(vigemWait, unsafe.Pointer(&wait), 8); err != nil {
		bus.close()
		return nil, fmt.Errorf("wait for virtual Xbox controller: %w", err)
	}
	return bus, nil
}

func (p *vigemGamepad) control(code uint32, buffer unsafe.Pointer, size uint32) error {
	_ = windows.ResetEvent(p.event)
	overlapped := windows.Overlapped{HEvent: p.event}
	var count uint32
	err := windows.DeviceIoControl(p.handle, code, (*byte)(buffer), size, nil, 0, &count, &overlapped)
	if err != windows.ERROR_IO_PENDING {
		return err
	}
	result, waitErr := windows.WaitForSingleObject(p.event, 750)
	if waitErr != nil || result != windows.WAIT_OBJECT_0 {
		_ = windows.CancelIoEx(p.handle, &overlapped)
		_ = windows.GetOverlappedResult(p.handle, &overlapped, &count, true)
		if waitErr != nil {
			return waitErr
		}
		return windows.ERROR_TIMEOUT
	}
	return windows.GetOverlappedResult(p.handle, &overlapped, &count, false)
}

func (p *vigemGamepad) update(report gamepadReport) error {
	request := struct {
		size, serial uint32
		report       gamepadReport
	}{size: 20, serial: p.serial, report: report}
	return p.control(vigemSubmit, unsafe.Pointer(&request), request.size)
}

func (p *vigemGamepad) close() {
	if p.serial != 0 {
		_ = p.update(gamepadReport{})
		unplug := [2]uint32{8, p.serial}
		_ = p.control(vigemUnplug, unsafe.Pointer(&unplug), 8)
	}
	_ = windows.CloseHandle(p.event)
	_ = windows.CloseHandle(p.handle)
}
