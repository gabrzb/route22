package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

func TestTerminalTabBarDrawsTabsOnABaseLine(t *testing.T) {
	p := theme.Get(1).Palette(false)
	tabs := []TerminalTab{{Label: "bash"}, {Label: "bash", Unread: true}}
	bar, hits := TerminalTabBar(p, tabs, 0, 40, true, "↑ 3/9")
	want := []string{
		"  ╭──────────╮╭────────────╮╭───╮       ",
		"▸ │ 1 bash × ││ 2 bash • × ││ + │  ↑ 3/9",
		"──┘          └┴────────────┴┴───┴───────",
	}
	if got := strings.Split(ansi.Strip(bar), "\n"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("bar =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// Each × comes before its tab and covers the space on each side of it.
	wantHits := []TabHit{{10, 13, 0, true}, {2, 14, 0, false}, {24, 27, 1, true}, {14, 28, 1, false},
		{28, 33, NewTerminalTab, false}}
	if len(hits) != len(wantHits) {
		t.Fatalf("hits = %+v", hits)
	}
	for i := range hits {
		if hits[i] != wantHits[i] {
			t.Fatalf("hits = %+v", hits)
		}
	}
	if label := []rune(strings.Split(ansi.Strip(bar), "\n")[1]); string(label[hits[0].Start:hits[0].End]) != " × " {
		t.Fatalf("the close hit covers %q", string(label[hits[0].Start:hits[0].End]))
	}

	// Without the focus marker the first tab sits on the left edge, and a bar
	// filled to the end closes the last tab there.
	bar, _ = TerminalTabBar(p, tabs[:1], 0, 17, false, "")
	if got := strings.Split(ansi.Strip(bar), "\n")[2]; got != "│          └┴───┘" {
		t.Fatalf("base line = %q", got)
	}
}

func TestTerminalTabBarKeepsActiveTabAndButtonVisible(t *testing.T) {
	p := theme.Get(1).Palette(false)
	many := make([]TerminalTab, 9)
	for i := range many {
		many[i].Label = "bash"
	}
	for _, active := range []int{0, 4, 8} {
		bar, hits := TerminalTabBar(p, many, active, 40, false, "")
		lines := strings.Split(ansi.Strip(bar), "\n")
		if len(lines) != TerminalTabBarHeight {
			t.Fatalf("active %d: bar has %d rows", active, len(lines))
		}
		for _, line := range lines {
			if ansi.StringWidth(line) != 40 {
				t.Fatalf("active %d: row %q should be 40 columns wide", active, line)
			}
		}
		visible := false
		for _, h := range hits {
			visible = visible || h.Index == active
		}
		if !visible || hits[len(hits)-1].Index != NewTerminalTab || !strings.Contains(lines[1], "…") {
			t.Fatalf("active %d: bar should show the active tab and the + button and mark hidden ones:\n%s", active, strings.Join(lines, "\n"))
		}
	}
}
