package main

import "errors"

// Layout matches XINPUT_GAMEPAD. Stick Y is positive up on Windows.
type gamepadReport struct {
	buttons                   uint16
	leftTrigger, rightTrigger uint8
	leftX, leftY              int16
	rightX, rightY            int16
}

func decodeGamepad(values []int) (gamepadReport, error) {
	const buttonMask = 0x7fdb // CouchMouse HID button indices.
	if len(values) != 8 || values[0]&^buttonMask != 0 || values[1] < 0 || values[1] > 8 {
		return gamepadReport{}, errors.New("invalid gamepad buttons")
	}
	for _, axis := range values[2:6] {
		if axis < -32767 || axis > 32767 {
			return gamepadReport{}, errors.New("invalid gamepad axis")
		}
	}
	for _, trigger := range values[6:] {
		if trigger < 0 || trigger > 255 {
			return gamepadReport{}, errors.New("invalid gamepad trigger")
		}
	}
	dpad := [...]uint16{1, 1 | 8, 8, 2 | 8, 2, 2 | 4, 4, 1 | 4, 0}
	buttons := dpad[values[1]]
	for hidBit, xboxBit := range [...]uint16{
		0x1000, 0x2000, 0, 0x4000, 0x8000, 0, 0x0100, 0x0200,
		0, 0, 0x0020, 0x0010, 0x0400, 0x0040, 0x0080,
	} {
		if values[0]&(1<<hidBit) != 0 {
			buttons |= xboxBit
		}
	}
	return gamepadReport{
		buttons: buttons,
		leftX:   int16(values[2]), leftY: -int16(values[3]),
		rightX: int16(values[4]), rightY: -int16(values[5]),
		leftTrigger: uint8(values[6]), rightTrigger: uint8(values[7]),
	}, nil
}
