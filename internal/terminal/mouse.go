package terminal

import "fmt"

// MouseMode is the mouse tracking a remote program asked for, by the number
// of its DEC private mode.
type MouseMode int

const (
	MouseOff    MouseMode = 0
	MouseClicks MouseMode = 1000 // presses and releases
	MouseDrags  MouseMode = 1002 // and motion while a button is down
	MouseMotion MouseMode = 1003 // and every motion
)

// Mouse buttons as the protocol numbers them.
const (
	ButtonLeft      = 0
	ButtonMiddle    = 1
	ButtonRight     = 2
	ButtonNone      = 3 // motion without a button
	ButtonWheelUp   = 64
	ButtonWheelDown = 65
)

// MouseEvent is a mouse action at a cell of the screen.
type MouseEvent struct {
	X, Y             int
	Button           int
	Release, Motion  bool
	Shift, Alt, Ctrl bool
}

// Mouse is the tracking the remote program turned on.
func (s *Screen) Mouse() MouseMode { return s.mouse }

// EncodeMouse returns the sequence the remote program expects for e, or ""
// when it did not ask for that kind of event.
func (s *Screen) EncodeMouse(e MouseEvent) string {
	switch {
	case s.mouse == MouseOff:
		return ""
	case e.Motion && (s.mouse == MouseClicks || e.Button == ButtonNone && s.mouse != MouseMotion):
		return ""
	}
	code := e.Button
	if e.Motion {
		code += 32
	}
	if e.Shift {
		code += 4
	}
	if e.Alt {
		code += 8
	}
	if e.Ctrl {
		code += 16
	}
	if s.mouseSGR {
		final := 'M'
		if e.Release {
			final = 'm'
		}
		return fmt.Sprintf("\x1b[<%d;%d;%d%c", code, e.X+1, e.Y+1, final)
	}
	// The original encoding has no button for releases and fits 223 columns.
	if e.Release {
		code = code&^3 | ButtonNone
	}
	if e.X+1 > 223 || e.Y+1 > 223 {
		return ""
	}
	return string([]byte{0x1b, '[', 'M', byte(32 + code), byte(32 + e.X + 1), byte(32 + e.Y + 1)})
}
