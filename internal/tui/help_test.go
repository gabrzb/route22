package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestHelpOpensWithShortcutsAtNarrowWidth(t *testing.T) {
	m := &Model{width: 50, height: 18}
	if strings.Contains(ansi.Strip(m.View().Content), "Shift+Tab") {
		t.Fatal("the full shortcut list should stay inside help")
	}

	m.Update(tea.KeyPressMsg(tea.Key{Code: '?', Text: "?"}))
	if !strings.Contains(ansi.Strip(m.View().Content), "Tab / Shift+Tab") {
		t.Fatal("the help pane should show session navigation on narrow terminals")
	}
}
