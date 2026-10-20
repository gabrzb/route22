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
