package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

func TestTerminalTabBarDrawsTabsOnABaseLine(t *testing.T) {
	p := theme.BuiltIn()[1].Palette(false)
	tabs := []TerminalTab{{Label: "bash"}, {Label: "bash", Unread: true}}
	bar, hits := TerminalTabBar(p, tabs, 0, 40, true, "↑ 3/9")
	want := []string{
		"╭──────────╮╭──────────╮                ",
		"│ 1 bash × ││ 2 bash • │ +        ↑ 3/9 ",
		"│          └┴──────────┴───────────────╮",
	}
	if got := strings.Split(ansi.Strip(bar), "\n"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("bar =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// Only the active tab has a ×; it comes before its tab and covers the space on each side of it.
	wantHits := []TabHit{{8, 11, 0, true}, {0, 12, 0, false}, {12, 24, 1, false}, {24, 27, NewTerminalTab, false}}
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

	// A background tab on the left edge stands on the panel's left border.
	bar, _ = TerminalTabBar(p, tabs, 1, 40, false, "")
	if got := strings.Split(ansi.Strip(bar), "\n")[2]; got != "├────────┴┘            └───────────────╮" {
		t.Fatalf("base line = %q", got)
	}
}

func TestTerminalTabBarKeepsActiveTabAndButtonVisible(t *testing.T) {
	p := theme.BuiltIn()[1].Palette(false)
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

func TestTerminalTabBarShortensLongLabels(t *testing.T) {
	p := theme.BuiltIn()[1].Palette(false)
	tabs := []TerminalTab{{Label: "deploy@web-01.example.com: ~/releases/current"}}
	bar, _ := TerminalTabBar(p, tabs, 0, 60, true, "")
	if got := strings.Split(ansi.Strip(bar), "\n")[1]; !strings.HasPrefix(got, "│ 1 deploy@web-01.example.c… × │ + ") {
		t.Fatalf("label row = %q", got)
	}
}

func TestBackgroundTabsAreDimmedAboveTheBaseLine(t *testing.T) {
	p := theme.BuiltIn()[1].Palette(false)
	tabs := []TerminalTab{{Label: "bash"}, {Label: "bash"}, {Label: "bash"}}
	bar, _ := TerminalTabBar(p, tabs, 1, 40, true, "")
	base := strings.Split(bar, "\n")[2]
	edge, muted := theme.Style(p.Accent), theme.Style(p.Muted)
	// The base line keeps the panel's color, the left edge included; only the
	// joints where a background tab's sides meet it are dimmed.
	want := edge.Render("├") + edge.Render("────────") + muted.Render("┴") +
		edge.Render("┘") + edge.Render("          ") + edge.Render("└") +
		muted.Render("┴") + edge.Render("────────") + muted.Render("┴")
	if !strings.HasPrefix(base, want) {
		t.Fatalf("base line =\n%q\nwant prefix\n%q", base, want)
	}
}
