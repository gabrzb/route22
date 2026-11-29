package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/tui/filelist"
	"github.com/gabrzb/route22/internal/tui/form"
)

// viewKey changes the view of a pane: S cycles the order, . hides or shows
// dotfiles and / asks for a filter. It reports whether the key was one of them.
func (m *Model) viewKey(v *filelist.View, key string, apply func()) (tea.Cmd, bool) {
	switch key {
	case "S":
		v.Order = (v.Order + 1) % 3
	case ".":
		v.HideDotfiles = !v.HideDotfiles
	case "/":
		return m.start(&form.Form{Title: "Filter the listing", SubmitLabel: "Filter",
			Details: []string{"Show the entries whose name has this text, ignoring case. Leave it empty to show all."},
			Fields:  []form.Field{form.Input("Name has", v.Filter, false)},
			OnSubmit: func(values []string) (tea.Cmd, error) {
				v.Filter = strings.TrimSpace(values[0])
				apply()
				return nil, nil
			}}), true
	default:
		return nil, false
	}
	apply()
	return nil, true
}
