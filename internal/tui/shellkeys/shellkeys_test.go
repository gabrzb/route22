package shellkeys

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestEncodeDeliversRemoteControls(t *testing.T) {
	tests := []struct {
		name string
		key  tea.Key
		app  bool
		want string
	}{
		{"interrupt", tea.Key{Code: 'c', Mod: tea.ModCtrl}, false, "\x03"},
		{"tab completion", tea.Key{Code: tea.KeyTab}, false, "\t"},
		{"application cursor", tea.Key{Code: tea.KeyUp}, true, "\x1bOA"},
		{"text", tea.Key{Code: 'é', Text: "é"}, false, "é"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Encode(tt.key, tt.app); got != tt.want {
				t.Fatalf("terminal key = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEncodeCoversEveryKeyFamily(t *testing.T) {
	tests := []struct {
		name string
		key  tea.Key
		app  bool
		want string
	}{
		// Cursor keys: CSI normally, SS3 in application mode, CSI 1;mod with modifiers.
		{"up", tea.Key{Code: tea.KeyUp}, false, "\x1b[A"},
		{"home", tea.Key{Code: tea.KeyHome}, false, "\x1b[H"},
		{"end in application mode", tea.Key{Code: tea.KeyEnd}, true, "\x1bOF"},
		{"shift+up", tea.Key{Code: tea.KeyUp, Mod: tea.ModShift}, false, "\x1b[1;2A"},
		{"ctrl+right ignores application mode", tea.Key{Code: tea.KeyRight, Mod: tea.ModCtrl}, true, "\x1b[1;5C"},
		{"alt+shift+left", tea.Key{Code: tea.KeyLeft, Mod: tea.ModAlt | tea.ModShift}, false, "\x1b[1;4D"},

		// Numbered keys: CSI n~, with the modifier as a second parameter.
		{"insert", tea.Key{Code: tea.KeyInsert}, false, "\x1b[2~"},
		{"delete", tea.Key{Code: tea.KeyDelete}, false, "\x1b[3~"},
		{"ctrl+delete", tea.Key{Code: tea.KeyDelete, Mod: tea.ModCtrl}, false, "\x1b[3;5~"},
		{"page down", tea.Key{Code: tea.KeyPgDown}, false, "\x1b[6~"},
		{"f5", tea.Key{Code: tea.KeyF5}, false, "\x1b[15~"},
		{"f12", tea.Key{Code: tea.KeyF12}, false, "\x1b[24~"},

		// F1 to F4 use SS3, or CSI 1;mod with modifiers.
		{"f1", tea.Key{Code: tea.KeyF1}, false, "\x1bOP"},
		{"f4", tea.Key{Code: tea.KeyF4}, false, "\x1bOS"},
		{"shift+f2", tea.Key{Code: tea.KeyF2, Mod: tea.ModShift}, false, "\x1b[1;2Q"},

		// Editing keys.
		{"enter", tea.Key{Code: tea.KeyEnter}, false, "\r"},
		{"alt+enter", tea.Key{Code: tea.KeyEnter, Mod: tea.ModAlt}, false, "\x1b\r"},
		{"shift+tab", tea.Key{Code: tea.KeyTab, Mod: tea.ModShift}, false, "\x1b[Z"},
		{"backspace", tea.Key{Code: tea.KeyBackspace}, false, "\x7f"},
		{"escape", tea.Key{Code: tea.KeyEscape}, false, "\x1b"},

		// Control characters.
		{"ctrl+a", tea.Key{Code: 'a', Mod: tea.ModCtrl}, false, "\x01"},
		{"ctrl+[ is escape", tea.Key{Code: '[', Mod: tea.ModCtrl}, false, "\x1b"},
		{"ctrl+space is NUL", tea.Key{Code: ' ', Mod: tea.ModCtrl}, false, "\x00"},
		{"ctrl+? is DEL", tea.Key{Code: '?', Mod: tea.ModCtrl}, false, "\x7f"},
		{"ctrl+alt+a", tea.Key{Code: 'a', Mod: tea.ModCtrl | tea.ModAlt}, false, "\x1b\x01"},

		// Text.
		{"alt+x", tea.Key{Code: 'x', Text: "x", Mod: tea.ModAlt}, false, "\x1bx"},
		{"printable code without text", tea.Key{Code: 'z'}, false, "z"},
		{"key without a sequence", tea.Key{Code: tea.KeyCapsLock}, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Encode(tt.key, tt.app); got != tt.want {
				t.Fatalf("Encode = %q, want %q", got, tt.want)
			}
		})
	}
}
