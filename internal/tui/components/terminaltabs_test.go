package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

func TestTerminalTabBarKeepsActiveTabAndButtonVisible(t *testing.T) {
	p := theme.Get(1).Palette(false)
	tabs := []TerminalTab{{Label: "bash"}, {Label: "bash", Unread: true}}
	bar, hits := TerminalTabBar(p, tabs, 0, 60, true)
	if got := ansi.Strip(bar); got != "▸ 1 bash │ 2 bash • │ +" {
		t.Fatalf("bar = %q", got)
	}
	if len(hits) != 3 || hits[0] != (TabHit{2, 8, 0}) || hits[2].Index != NewTerminalTab {
		t.Fatalf("hits = %+v", hits)
	}
	plain := ansi.Strip(bar)
	for _, h := range hits {
		if text := string([]rune(plain)[h.Start:h.End]); h.Index >= 0 && !strings.HasPrefix(text, "1 ") && !strings.HasPrefix(text, "2 ") {
			t.Fatalf("hit %+v covers %q", h, text)
		}
	}

	many := make([]TerminalTab, 9)
	for i := range many {
		many[i].Label = "bash"
	}
	for _, active := range []int{0, 4, 8} {
		bar, hits := TerminalTabBar(p, many, active, 30, false)
		plain := ansi.Strip(bar)
		if ansi.StringWidth(plain) > 30 || !strings.HasSuffix(plain, "+") {
			t.Fatalf("active %d: bar %q should fit in 30 columns and end with +", active, plain)
		}
		visible := false
		for _, h := range hits {
			visible = visible || h.Index == active
		}
		if !visible || !strings.Contains(plain, "…") {
			t.Fatalf("active %d: bar %q should show the active tab and mark hidden ones", active, plain)
		}
	}
}
