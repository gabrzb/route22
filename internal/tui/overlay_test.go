package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui/form"
)

func TestOverlaysStackInOneOrder(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SaveProfile(settings.Profile{Host: "a.test", Port: "22", User: "u"}); err != nil {
		t.Fatal(err)
	}
	m := &Model{width: 80, height: 24, store: store}
	if m.hasOverlay() || m.topOverlay() != noOverlay || m.paneOverlay() != noOverlay {
		t.Fatal("no overlay should be open at start")
	}
	m.openProfiles()
	m.start(&form.Form{Title: "Forget saved server", OnSubmit: func([]string) (tea.Cmd, error) { return nil, nil }})
	if m.topOverlay() != formOverlay || m.paneOverlay() != profilesOverlay {
		t.Fatalf("a dialog over the saved servers: top=%v pane=%v", m.topOverlay(), m.paneOverlay())
	}
	// A confirmation takes no text, so a paste reaches the search below it.
	m.Update(tea.PasteMsg{Content: "a.te"})
	if m.profileSearch.Value() != "a.te" {
		t.Fatalf("paste should pass through the confirmation to the search, got %q", m.profileSearch.Value())
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyF1}))
	if m.topOverlay() != helpOverlay || m.paneOverlay() != helpOverlay {
		t.Fatal("help should open over the dialog and take the main pane")
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	if m.topOverlay() != formOverlay {
		t.Fatal("closing help should return to the dialog under it")
	}
}
