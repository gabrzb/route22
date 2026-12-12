package tui

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/profile"
	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/form"
)

// tunnelPicker is the open list of the current session's tunnels.
type tunnelPicker struct {
	index  int // in visible
	search textinput.Model
}

// tunnelItem is a row of the list: a saved tunnel (ID set), a recent one or
// one open by other means, such as the session's Tunnels field.
type tunnelItem struct {
	settings.Tunnel
	recent, open bool
}

func (m *Model) openTunnelList(t *tab) tea.Cmd {
	if t == nil || m.store == nil {
		return nil
	}
	m.tunnelList = &tunnelPicker{search: m.newSearch("Search by name or tunnel")}
	return m.tunnelList.search.Focus()
}

// tunnelItems lists the saved tunnels, then the recent ones and the open ones
// not saved.
func tunnelItems(t *tab) []tunnelItem {
	var items []tunnelItem
	listed := func(spec string) bool {
		return slices.ContainsFunc(items, func(i tunnelItem) bool { return i.Spec == spec })
	}
	for _, saved := range t.savedTunnels {
		items = append(items, tunnelItem{Tunnel: saved, open: t.tunnelOpen(saved.Spec)})
	}
	for _, spec := range t.recentTunnels {
		if !listed(spec) {
			items = append(items, tunnelItem{Tunnel: settings.Tunnel{Spec: spec}, recent: true, open: t.tunnelOpen(spec)})
		}
	}
	for _, tunnel := range t.tunnels {
		if spec := tunnel.Forward().Spec(); !listed(spec) {
			items = append(items, tunnelItem{Tunnel: settings.Tunnel{Spec: spec}, open: true})
		}
	}
	return items
}

// visible keeps the tunnels whose name or spec has every word searched.
func (l *tunnelPicker) visible(t *tab) []tunnelItem {
	terms := strings.Fields(profile.Fold(l.search.Value()))
	return slices.DeleteFunc(tunnelItems(t), func(i tunnelItem) bool {
		text := profile.Fold(i.Name + " " + i.Spec)
		return slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(text, term) })
	})
}

// tunnelListKey sends text to the search field; the list takes the rest.
func (m *Model) tunnelListKey(msg tea.KeyPressMsg) tea.Cmd {
	l, t := m.tunnelList, m.current()
	if t == nil {
		m.tunnelList = nil
		return nil
	}
	items := l.visible(t)
	var item *tunnelItem
	if l.index < len(items) {
		item = &items[l.index]
	}
	switch key := msg.String(); key {
	case "esc":
		if l.search.Value() != "" {
			l.search.SetValue("")
			l.index = 0
			return nil
		}
		m.tunnelList = nil
	case "up", "down", "pgup", "pgdown":
		l.index, _ = moveCursor(key, l.index, len(items), components.ListRows(m.layout().main, components.SearchListTop))
	case "enter":
		if item == nil || t.busy {
			return nil
		}
		if i := slices.IndexFunc(t.tunnels, func(x *remote.Tunnel) bool { return x.Forward().Spec() == item.Spec }); i >= 0 {
			t.closeTunnel(t.tunnels[i])
			return nil
		}
		cmd, err := m.openTunnel(t, item.Spec)
		if err != nil {
			t.report("", err)
		}
		// Opening moves a recent tunnel first.
		spec := item.Spec
		l.follow(t, func(i tunnelItem) bool { return i.Spec == spec })
		return cmd
	case "ctrl+n":
		return m.tunnelSaveForm(t, settings.Tunnel{SessionID: t.savedID})
	case "ctrl+e":
		if item != nil {
			// A recent or open tunnel is saved as a new one.
			return m.tunnelSaveForm(t, settings.Tunnel{ID: item.ID, SessionID: t.savedID, Name: item.Name, Spec: item.Spec})
		}
	case "ctrl+o":
		return m.tunnelForm(t)
	case "delete":
		switch {
		case item == nil || (item.ID == 0 && !item.recent):
			return nil
		case item.ID == 0:
			t.recentTunnels = slices.DeleteFunc(slices.Clone(t.recentTunnels), func(s string) bool { return s == item.Spec })
			m.reportSettings(m.store.SaveRecentTunnels(t.savedID, t.recentTunnels))
			l.index = min(l.index, max(0, len(items)-2))
			return nil
		}
		id := item.ID
		return m.start(&form.Form{Title: "Delete the tunnel " + item.Name,
			OnSubmit: func([]string) (tea.Cmd, error) {
				if err := m.store.DeleteTunnel(id); err != nil {
					return nil, err
				}
				return nil, m.reloadTunnels(t)
			}})
	default:
		return updateSearch(&l.search, &l.index, msg)
	}
	return nil
}

// tunnelSaveForm adds a saved tunnel, or edits the one with tunnel's ID.
func (m *Model) tunnelSaveForm(t *tab, tunnel settings.Tunnel) tea.Cmd {
	title := "New tunnel"
	if tunnel.ID != 0 {
		title = "Edit tunnel"
	}
	return m.start(&form.Form{
		Title:       title,
		SubmitLabel: "Save",
		Details:     []string{tunnelHelp},
		Fields: []form.Field{
			form.Input("Name", tunnel.Name, false).WithPlaceholder("Such as database"),
			form.Input("Tunnel", tunnel.Spec, false).WithPlaceholder("L 8080:localhost:80"),
		},
		OnSubmit: func(values []string) (tea.Cmd, error) {
			tunnel.Name = strings.TrimSpace(values[0])
			if tunnel.Name == "" || strings.TrimSpace(values[1]) == "" {
				return nil, errors.New("fill in the name and the tunnel")
			}
			if slices.ContainsFunc(t.savedTunnels, func(s settings.Tunnel) bool {
				return s.ID != tunnel.ID && strings.EqualFold(s.Name, tunnel.Name)
			}) {
				return nil, fmt.Errorf("this session already has a tunnel named %s", tunnel.Name)
			}
			forward, err := remote.ParseForward(values[1])
			if err != nil {
				return nil, err
			}
			tunnel.Spec = forward.Spec()
			if err := m.store.SaveTunnel(tunnel); err != nil {
				return nil, err
			}
			err = m.reloadTunnels(t)
			if m.tunnelList != nil {
				m.tunnelList.follow(t, func(i tunnelItem) bool { return i.ID != 0 && i.Name == tunnel.Name && i.Spec == tunnel.Spec })
			}
			return nil, err
		},
	})
}

// follow moves the cursor to the first tunnel that matches, since saving or
// opening a tunnel can move it in the list.
func (l *tunnelPicker) follow(t *tab, match func(tunnelItem) bool) {
	if i := slices.IndexFunc(l.visible(t), match); i >= 0 {
		l.index = i
	}
}

func (m *Model) reloadTunnels(t *tab) error {
	saved, err := m.store.Tunnels(t.savedID)
	if err != nil {
		return err
	}
	t.savedTunnels = saved
	if m.tunnelList != nil {
		m.tunnelList.index = min(m.tunnelList.index, max(0, len(m.tunnelList.visible(t))-1))
	}
	return nil
}

func (m *Model) tunnelListView(rect image.Rectangle) string {
	l, t := m.tunnelList, m.current()
	var items []tunnelItem
	total := 0
	if t != nil {
		items, total = l.visible(t), len(tunnelItems(t))
	}
	rows := make([]components.ListItem, len(items))
	for i, item := range items {
		state := "  "
		if item.open {
			state = "⇢ "
		}
		switch {
		case item.ID != 0:
			rows[i] = components.ListItem{Name: state + item.Name, Detail: item.Spec}
		case item.recent:
			rows[i] = components.ListItem{Name: state + item.Spec, Detail: "recent"}
		default:
			rows[i] = components.ListItem{Name: state + item.Spec, Detail: "open"}
		}
	}
	title := "Tunnels"
	if t != nil {
		title += " · " + t.name
	}
	return components.SearchList(m.colors(), rect, title, l.search.View(), l.search.Value() != "",
		rows, total, l.index, "No tunnels yet: press Ctrl+N to save one or Ctrl+O to open one", "No tunnels found")
}
