package main

import (
	"bytes"
	"errors"
	"math"
)

type pointerSession struct {
	mouse         desktopMouse
	mask          int
	dx, dy, wheel float64
}

func (p *pointerSession) handle(data []byte) (ping bool, err error) {
	var msg struct {
		Type  string   `json:"type"`
		DX    *float64 `json:"dx"`
		DY    *float64 `json:"dy"`
		Wheel *float64 `json:"wheel"`
		Mask  *int     `json:"mask"`
	}
	if err := decodeJSON(bytes.NewReader(data), &msg); err != nil {
		return false, err
	}
	noMove := msg.DX == nil && msg.DY == nil && msg.Wheel == nil
	switch msg.Type {
	case "move":
		if msg.DX == nil || msg.DY == nil || msg.Wheel == nil || msg.Mask != nil ||
			math.Abs(*msg.DX) > 4096 || math.Abs(*msg.DY) > 4096 || math.Abs(*msg.Wheel) > 256 {
			break
		}
		p.dx += *msg.DX
		p.dy += *msg.DY
		p.wheel += *msg.Wheel * 120 // Win32 WHEEL_DELTA per detent.
		x, y, scroll := int32(p.dx), int32(p.dy), int32(p.wheel)
		p.dx -= float64(x)
		p.dy -= float64(y)
		p.wheel -= float64(scroll)
		if x != 0 || y != 0 || scroll != 0 {
			return false, p.mouse.move(x, y, scroll)
		}
		return false, nil
	case "buttons":
		if noMove && msg.Mask != nil && *msg.Mask >= 0 && *msg.Mask <= 7 {
			return false, p.setButtons(*msg.Mask)
		}
	case "ping":
		if noMove && msg.Mask == nil {
			return true, nil
		}
	}
	return false, errors.New("invalid input message")
}

func (p *pointerSession) setButtons(mask int) error {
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

func (p *pointerSession) release() {
	for _, button := range []int{1, 2, 4} {
		if p.mask&button != 0 {
			// A failure on one button should not prevent releasing the others.
			_ = p.mouse.button(button, false)
		}
	}
}
