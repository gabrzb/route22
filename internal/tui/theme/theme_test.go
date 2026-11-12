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

	if got := th.Inherited("tab.active"); got != "accent" {
		t.Fatalf("tab.active inherits from %q, want accent", got)
	}
	if got := th.Inherited("file.directory"); got != "" {
		t.Fatalf("file.directory inherits from %q, want the fallback", got)
	}
}

func TestEveryTokenHasAKnownGroupAndAnEarlierParent(t *testing.T) {
	seen := map[string]bool{}
	groups := map[string]bool{}
	for _, g := range Groups {
		groups[g] = true
	}
	var p Palette
	fields := map[any]string{}
	for _, token := range Tokens {
		if !groups[token.Group] {
			t.Fatalf("%s has unknown group %q", token.Name, token.Group)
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
