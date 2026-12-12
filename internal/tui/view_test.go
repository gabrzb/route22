package tui

import "testing"

func TestWindowTitleNamesTheSessionUnlessLocked(t *testing.T) {
	m := &Model{width: 100, height: 30}
	if got := m.View().WindowTitle; got != AppName {
		t.Fatalf("without sessions the title = %q", got)
	}
	m.tabs = []*tab{{name: "deploy@db\x1b]0;evil\a"}}
	if got := m.View().WindowTitle; got != "deploy@db�]0;evil� · "+AppName {
		t.Fatalf("the title should name the session, without control characters: %q", got)
	}
	m.locked = true
	if got := m.View().WindowTitle; got != AppName {
		t.Fatalf("a locked screen should not name the session: %q", got)
	}
}
