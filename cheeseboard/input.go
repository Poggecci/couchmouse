package main

import (
	"bytes"
	"errors"
	"math"
	"unicode"
	"unicode/utf8"
)

type desktopKeyboard interface {
	key(usage byte, down bool) error
	text(value string) error
}

type desktopGamepad interface {
	update(gamepadReport) error
	close()
}

var errGamepadUnavailable = errors.New("virtual gamepad unavailable")
var errTextUnavailable = errors.New("text input unavailable")

type inputSession struct {
	mouse         desktopMouse
	keyboard      desktopKeyboard
	newGamepad    func() (desktopGamepad, error)
	gamepad       desktopGamepad
	keys          [256]bool
	mask          int
	wheelUnits    float64
	dx, dy, wheel float64
}

func (p *inputSession) handle(data []byte) (ping bool, err error) {
	var msg struct {
		Type    string   `json:"type"`
		DX      *float64 `json:"dx"`
		DY      *float64 `json:"dy"`
		Wheel   *float64 `json:"wheel"`
		Mask    *int     `json:"mask"`
		Keys    []int    `json:"keys"`
		Text    *string  `json:"text"`
		Gamepad []int    `json:"gamepad"`
	}
	if err := decodeJSON(bytes.NewReader(data), &msg); err != nil {
		return false, err
	}
	fields := 0
	for _, present := range []bool{
		msg.DX != nil || msg.DY != nil || msg.Wheel != nil,
		msg.Mask != nil, msg.Keys != nil, msg.Text != nil, msg.Gamepad != nil,
	} {
		if present {
			fields++
		}
	}
	switch msg.Type {
	case "move":
		if fields != 1 || msg.DX == nil || msg.DY == nil || msg.Wheel == nil ||
			math.Abs(*msg.DX) > 4096 || math.Abs(*msg.DY) > 4096 || math.Abs(*msg.Wheel) > 256 {
			break
		}
		p.dx += *msg.DX
		p.dy += *msg.DY
		p.wheel += *msg.Wheel * p.wheelUnits
		x, y, scroll := int32(p.dx), int32(p.dy), int32(p.wheel)
		p.dx -= float64(x)
		p.dy -= float64(y)
		p.wheel -= float64(scroll)
		if x != 0 || y != 0 || scroll != 0 {
			return false, p.mouse.move(x, y, scroll)
		}
		return false, nil
	case "buttons":
		if fields == 1 && msg.Mask != nil && *msg.Mask >= 0 && *msg.Mask <= 7 {
			return false, p.setButtons(*msg.Mask)
		}
	case "keyboard":
		if fields == 1 && p.keyboard != nil && len(msg.Keys) == 8 {
			return false, p.setKeys(msg.Keys)
		}
	case "text":
		if fields == 1 && p.keyboard != nil && msg.Text != nil && validText(*msg.Text) {
			for _, held := range p.keys {
				if held {
					return false, errors.New("release keyboard keys before inserting text")
				}
			}
			return false, p.keyboard.text(*msg.Text)
		}
	case "gamepad":
		if fields == 1 && msg.Gamepad != nil {
			report, err := decodeGamepad(msg.Gamepad)
			if err != nil {
				return false, err
			}
			return false, p.setGamepad(report)
		}
	case "gamepad-stop":
		if fields == 0 {
			p.closeGamepad()
			return false, nil
		}
	case "ping":
		if fields == 0 {
			return true, nil
		}
	}
	return false, errors.New("invalid input message")
}

func validText(value string) bool {
	if len(value) == 0 || len(value) > 512 || utf8.RuneCountInString(value) > 128 {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return false
		}
	}
	return true
}

func (p *inputSession) setKeys(report []int) error {
	if report[0] < 0 || report[0] > 255 || report[1] != 0 {
		return errors.New("invalid keyboard modifiers")
	}
	var next [256]bool
	for bit := 0; bit < 8; bit++ {
		next[0xe0+bit] = report[0]&(1<<bit) != 0
	}
	for _, usage := range report[2:] {
		if usage == 0 {
			continue
		}
		if usage < 0x04 || usage > 0x65 || next[usage] {
			return errors.New("invalid keyboard usage")
		}
		next[usage] = true
	}
	// Release regular keys before modifiers, then press modifiers before keys.
	for _, down := range []bool{false, true} {
		for i := range p.keys {
			usage := i
			if down {
				usage = 255 - i
			}
			if next[usage] != down || p.keys[usage] == down {
				continue
			}
			if err := p.keyboard.key(byte(usage), down); err != nil {
				return err
			}
			p.keys[usage] = down
		}
	}
	return nil
}

func (p *inputSession) setButtons(mask int) error {
	for _, button := range []int{1, 2, 4} {
		if (p.mask^mask)&button == 0 {
			continue
		}
		if err := p.mouse.button(button, mask&button != 0); err != nil {
			return err
		}
		p.mask ^= button
	}
	return nil
}

func (p *inputSession) release() {
	for _, button := range []int{1, 2, 4} {
		if p.mask&button != 0 {
			// A failure on one button should not prevent releasing the others.
			_ = p.mouse.button(button, false)
		}
	}
	for usage, held := range p.keys {
		if held {
			_ = p.keyboard.key(byte(usage), false)
		}
	}
	p.closeGamepad()
}

func (p *inputSession) closeGamepad() {
	if p.gamepad != nil {
		p.gamepad.close()
		p.gamepad = nil
	}
}

func (p *inputSession) setGamepad(report gamepadReport) error {
	if p.gamepad == nil {
		if p.newGamepad == nil {
			return errGamepadUnavailable
		}
		target, err := p.newGamepad()
		if err != nil {
			return errGamepadUnavailable
		}
		p.gamepad = target
	}
	if err := p.gamepad.update(report); err != nil {
		p.closeGamepad()
		return errGamepadUnavailable
	}
	return nil
}
