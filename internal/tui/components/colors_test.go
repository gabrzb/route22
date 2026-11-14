package components

import (
	"image"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/theme"
)

func customPalette() theme.Palette {
	return theme.Theme{Colors: map[string]theme.Color{
		"accent":               theme.Same("#70DFDC"),
		"status.connected":     theme.Same("#00FF00"),
		"status.disconnected":  theme.Same("#FF0000"),
		"file.directory":       theme.Same("#0000FF"),
		"file.special":         theme.Same("#FF00FF"),
		"selection.background": theme.Same("#333333"),
	}}.Palette(false)
}

func TestSidebarColorsSessionStates(t *testing.T) {
	p := customPalette()
	items := []SidebarItem{{Icon: "●", State: Connected, Name: "up"}, {Icon: "○", State: Disconnected, Name: "down"}}
	rect := image.Rect(0, 0, 30, 10)
	connected, disconnected := theme.Style(p.Connected).Render("●"), theme.Style(p.Disconnected).Render("○")

	bar := Sidebar(p, rect, items, 0, false)
	if !strings.Contains(bar, connected) || !strings.Contains(bar, disconnected) {
		t.Fatal("each session icon should take its state's color")
	}
	// The selected row of the focused list takes the selection colors whole.
	bar = Sidebar(p, rect, items, 0, true)
	if strings.Contains(bar, connected) || !strings.Contains(bar, disconnected) {
		t.Fatal("the selected row of a focused list should keep one color")
	}
}

func TestFilePaneColorsFoldersAndSpecialFiles(t *testing.T) {
	p := customPalette()
	entries := []FileEntry{{Name: "src", Dir: true}, {Name: "link"}, {Name: "notes.txt", Regular: true}}
	entry := func(i int) FileEntry { return entries[i] }
	pane := FilePane(p, image.Rect(0, 0, 40, 10), "Remote", "/", len(entries), 2, entry, "", true)
	if !strings.Contains(pane, theme.Style(p.FileDirectory).Render("▸ src/")) ||
		!strings.Contains(pane, theme.Style(p.FileSpecial).Render("· link")) {
		t.Fatalf("folders and special files should take their colors:\n%q", pane)
	}
}

func TestSelectionBackgroundSpansTheRow(t *testing.T) {
	p := customPalette()
	row := Row(p, "name", 20, true, true)
	if ansi.StringWidth(row) != 20 || !strings.Contains(row, "48;2;51;51;51") {
		t.Fatalf("the selected row should fill its width with the background: %q", row)
	}
	if plain := Row(theme.BuiltIn()[1].Palette(false), "name", 20, true, true); ansi.StringWidth(plain) != ansi.StringWidth("› name") {
		t.Fatal("without a selection background the row should not be padded")
	}
}
