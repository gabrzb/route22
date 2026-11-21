package theme

import (
	"testing"

	"charm.land/lipgloss/v2"
)

func TestCurrentNameMapsLegacyNames(t *testing.T) {
	if got := CurrentName("Âmbar"); got != "Amber" {
		t.Fatalf("CurrentName(Âmbar) = %q", got)
	}
	if got := CurrentName("Dracula"); got != "Dracula" {
		t.Fatalf("a current name should stay, got %q", got)
	}
}

func TestPaletteFollowsTerminalBackground(t *testing.T) {
	themes := BuiltIn()
	none := themes[0].Palette(false)
	if none.Accent != nil || none.Muted != nil || none.BorderFocused != nil || none.Error == nil {
		t.Fatalf("without a theme only errors should be colored: %+v", none)
	}
	if themes[0].FollowsBackground() {
		t.Fatal("without a theme the background should not matter")
	}
	for _, theme := range themes[1:] {
		dark, light := theme.Palette(false), theme.Palette(true)
		if dark.Accent == nil || dark.Accent == light.Accent || dark.Muted == light.Muted || !theme.FollowsBackground() {
			t.Fatalf("%s should pick its colors for each background", theme.Name)
		}
	}
}

func TestUnsetTokensInheritFromTheirParents(t *testing.T) {
	th := Theme{Name: "Test", Colors: map[string]Color{
		"accent":        {"#112233", "#445566"},
		"tab.unread":    Same("#ABCDEF"),
		"border.normal": Same(Default),
		"error":         {Dark: "9"},
	}}
	p := th.Palette(false)
	accent := lipgloss.Color("#112233")
	if p.BorderFocused != accent || p.TabActive != accent || p.Selection != accent || p.LogoMark != accent {
		t.Fatalf("tokens under accent should take it: %+v", p)
	}
	if p.TabUnread != lipgloss.Color("#ABCDEF") {
		t.Fatal("a token with its own value should keep it")
	}
	if p.Border != nil || p.Muted != lipgloss.Color("#7F8E96") {
		t.Fatal("default should keep the terminal's color, and muted its fallback")
	}
	if light := th.Palette(true); light.Error != lipgloss.Color("9") || light.TabActive != lipgloss.Color("#445566") {
		t.Fatal("a color with one value should use it on both backgrounds")
	}
	if p.Text != nil || p.Connected != nil || p.SelectionBackground != nil {
		t.Fatal("tokens without a value or fallback should keep the terminal's colors")
	}

}

func TestGroupsAreContiguousAndParentsComeFirst(t *testing.T) {
	seen := map[string]bool{}
	// The editor starts a heading whenever the group changes.
	closed := map[string]bool{}
	var p Palette
	fields := map[any]string{}
	for i, token := range Tokens {
		if token.Group == "" || closed[token.Group] {
			t.Fatalf("%s has an empty group or one that already ended: %q", token.Name, token.Group)
		}
		if i > 0 && Tokens[i-1].Group != token.Group {
			closed[Tokens[i-1].Group] = true
		}
		if token.Parent != "" && !seen[token.Parent] {
			t.Fatalf("%s comes before its parent %s", token.Name, token.Parent)
		}
		field := token.field(&p)
		if other, ok := fields[field]; ok {
			t.Fatalf("%s and %s share a palette field", token.Name, other)
		}
		fields[field] = token.Name
		seen[token.Name] = true
	}
}

func TestCloneSharesNoColors(t *testing.T) {
	original := BuiltIn()[1]
	copy := original.Clone("Mine")
	copy.Colors["accent"] = Same("#000000")
	if original.Colors["accent"] == copy.Colors["accent"] || copy.BuiltIn || copy.Name != "Mine" {
		t.Fatal("a clone should be an independent theme of the user's")
	}
	if BuiltIn()[1].Colors["accent"] != original.Colors["accent"] {
		t.Fatal("changing a copy should not change the built-in themes")
	}
}

func TestContrast(t *testing.T) {
	black, white := lipgloss.Color("#000000"), lipgloss.Color("#FFFFFF")
	if ratio, ok := Contrast(white, black); !ok || ratio < 20.9 || ratio > 21.1 {
		t.Fatalf("white on black = %.2f, %v", ratio, ok)
	}
	if ratio, ok := Contrast(lipgloss.Color("#7F8E96"), lipgloss.Color("#0D0D0D")); !ok || ratio < MinContrast {
		t.Fatalf("the default muted gray should read on a dark background: %.2f", ratio)
	}
	if ratio, _ := Contrast(lipgloss.Color("#333333"), black); ratio >= MinContrast {
		t.Fatalf("dark gray on black should be low contrast: %.2f", ratio)
	}
	for _, unknown := range [][2]any{{nil, black}, {white, nil}, {lipgloss.Color("1"), black}} {
		fg, _ := unknown[0].(interface{ RGBA() (r, g, b, a uint32) })
		bg, _ := unknown[1].(interface{ RGBA() (r, g, b, a uint32) })
		if _, ok := Contrast(fg, bg); ok {
			t.Fatalf("contrast with an unknown color should not be measured: %v", unknown)
		}
	}
}

func TestBuiltInThemesAreReadable(t *testing.T) {
	backgrounds := map[bool][]string{
		false: {"#000000", "#1E1E1E", "#282C34"},
		true:  {"#FFFFFF", "#FAFAFA", "#F0F0F0"},
	}
	names := map[string]bool{}
	for _, th := range BuiltIn() {
		if th.Description == "" || names[th.Name] {
			t.Fatalf("%q needs a description and a name of its own", th.Name)
		}
		names[th.Name] = true
		for light, bgs := range backgrounds {
			p := th.Palette(light)
			for _, token := range Tokens {
				// Selected text is measured on its own background, below.
				if token.Name == "selection.background" || (token.Name == "selection.text" && p.SelectionBackground != nil) {
					continue
				}
				fg := p.Get(token.Name)
				for _, bg := range bgs {
					if ratio, ok := Contrast(fg, lipgloss.Color(bg)); ok && ratio < MinContrast {
						t.Errorf("%s light=%v: %s has contrast %.2f on %s", th.Name, light, token.Name, ratio, bg)
					}
				}
			}
			if ratio, ok := Contrast(p.Selection, p.SelectionBackground); ok && ratio < 4.5 {
				t.Errorf("%s light=%v: selected text has contrast %.2f", th.Name, light, ratio)
			}
		}
	}
}
