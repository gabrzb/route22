// Package shellkeys encodes key presses as the bytes a remote terminal expects.
package shellkeys

import (
	"fmt"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

var cursorKeys = map[rune]byte{
	tea.KeyUp: 'A', tea.KeyDown: 'B', tea.KeyRight: 'C', tea.KeyLeft: 'D',
	tea.KeyHome: 'H', tea.KeyEnd: 'F',
}

var numberedKeys = map[rune]int{
	tea.KeyInsert: 2, tea.KeyDelete: 3, tea.KeyPgUp: 5, tea.KeyPgDown: 6,
	tea.KeyF5: 15, tea.KeyF6: 17, tea.KeyF7: 18, tea.KeyF8: 19,
	tea.KeyF9: 20, tea.KeyF10: 21, tea.KeyF11: 23, tea.KeyF12: 24,
}

// Encode returns the sequence for the key, using SS3 cursor keys when the remote
// application enabled application cursor mode. Keys without a sequence return "".
func Encode(key tea.Key, applicationCursor bool) string {
	modifier := 1
	if key.Mod&tea.ModShift != 0 {
		modifier++
	}
	if key.Mod&tea.ModAlt != 0 {
		modifier += 2
	}
	if key.Mod&tea.ModCtrl != 0 {
		modifier += 4
	}
	if final, ok := cursorKeys[key.Code]; ok {
		if modifier != 1 {
			return fmt.Sprintf("\x1b[1;%d%c", modifier, final)
		}
		if applicationCursor {
			return "\x1bO" + string(final)
		}
		return "\x1b[" + string(final)
	}
	if number, ok := numberedKeys[key.Code]; ok {
		if modifier != 1 {
			return fmt.Sprintf("\x1b[%d;%d~", number, modifier)
		}
		return fmt.Sprintf("\x1b[%d~", number)
	}
	if key.Code >= tea.KeyF1 && key.Code <= tea.KeyF4 {
		final := 'P' + key.Code - tea.KeyF1
		if modifier != 1 {
			return fmt.Sprintf("\x1b[1;%d%c", modifier, final)
		}
		return "\x1bO" + string(final)
	}

	var text string
	switch key.Code {
	case tea.KeyEnter:
		text = "\r"
	case tea.KeyTab:
		if key.Mod&tea.ModShift != 0 {
			return "\x1b[Z"
		}
		text = "\t"
	case tea.KeyBackspace:
		text = "\x7f"
	case tea.KeyEscape:
		text = "\x1b"
	default:
		switch {
		case key.Mod&tea.ModCtrl != 0:
			code := unicode.ToUpper(key.Code)
			if code >= '@' && code <= '_' {
				text = string(code & 0x1f)
			} else if code == ' ' {
				text = "\x00"
			} else if code == '?' {
				text = "\x7f"
			}
		case key.Text != "":
			text = key.Text
		case unicode.IsPrint(key.Code):
			text = string(key.Code)
		}
	}
	if text != "" && key.Mod&tea.ModAlt != 0 {
		text = "\x1b" + text
	}
	return text
}
