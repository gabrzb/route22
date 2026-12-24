package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/profile"
	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/form"
)

func profileName(p settings.Profile) string {
	if p.Alias != "" {
		return p.Alias
	}
	return profile.Endpoint(p)
}

func (m *Model) loadProfiles() {
	profiles, err := m.store.Profiles()
	m.reportSettings(err)
	if err == nil {
		m.profiles = profiles
		m.profileIndex = min(m.profileIndex, max(0, len(m.visibleProfiles())-1))
	}
}

// visibleProfiles are the saved servers the search finds, grouped: servers
// with a group first, by group name, then the others, each keeping the
// order of the search.
func (m *Model) visibleProfiles() []settings.Profile {
	matches := profile.Match(m.profiles, m.profileSearch.Value())
	slices.SortStableFunc(matches, func(a, b settings.Profile) int {
		switch {
		case a.Group == "" || b.Group == "":
			return strings.Compare(b.Group, a.Group) // "" sorts last
		}
		return strings.Compare(profile.Fold(a.Group), profile.Fold(b.Group))
	})
	return matches
}

func (m *Model) openProfiles() tea.Cmd {
	m.showProfiles, m.profileIndex = true, 0
	m.loadProfiles()
	m.profileSearch = m.newSearch("Search by alias, host or user")
	return m.profileSearch.Focus()
}

// resizeSearches fits the search field of every open list to the window.
func (m *Model) resizeSearches() {
	width := m.searchWidth()
	if m.showProfiles {
		m.profileSearch.SetWidth(width)
	}
	if m.snippets != nil {
		m.snippets.search.SetWidth(width)
	}
	if m.tunnelList != nil {
		m.tunnelList.search.SetWidth(width)
	}
	if m.knownHosts != nil {
		m.knownHosts.search.SetWidth(width)
	}
}

// profileKey sends text to the search bar; arrows, Enter, Delete and Esc act on the list.
func (m *Model) profileKey(msg tea.KeyPressMsg) tea.Cmd {
	matches := m.visibleProfiles()
	switch key := msg.String(); key {
	case "esc":
		if m.profileSearch.Value() != "" {
			m.profileSearch.SetValue("")
			m.profileIndex = 0
			return nil
		}
		m.showProfiles = false
	case "up", "down", "pgup", "pgdown":
		m.profileIndex, _ = moveCursor(key, m.profileIndex, len(matches), components.ListRows(m.layout().main, components.SearchListTop))
	case "enter", "delete":
		if len(matches) == 0 {
			return nil
		}
		p := matches[m.profileIndex]
		if key == "enter" {
			for i, t := range m.tabs {
				if t.profile == p {
					m.active, m.showProfiles = i, false
					return m.resumeSession(t)
				}
			}
			t, err := m.addSession(p)
			m.reportSettings(err)
			if err != nil {
				return nil
			}
			m.showProfiles = false
			return m.resumeSession(t)
		}
		return m.start(&form.Form{Title: "Forget saved server",
			OnSubmit: func([]string) (tea.Cmd, error) {
				err := m.store.DeleteProfile(p)
				m.reportSettings(err)
				if err != nil {
					return nil, nil
				}
				m.loadProfiles()
				return m.forgetSecret(p), nil
			}})
	case "ctrl+o":
		m.importConfigHosts()
	default:
		return m.updateProfileSearch(msg)
	}
	return nil
}

// configHosts lists the hosts of ~/.ssh/config. Tests replace it.
var configHosts = remote.ConfigHosts

// importConfigHosts saves the hosts ~/.ssh/config names that are not saved
// yet. Their port and user stay empty, so the config keeps filling them in.
func (m *Model) importConfigHosts() {
	hosts, err := configHosts()
	if err != nil {
		m.settingsNotice = newNotice("", fmt.Errorf("read ~/.ssh/config: %w", err))
		return
	}
	saved := map[string]bool{}
	for _, p := range m.profiles {
		saved[strings.ToLower(p.Host)] = true
	}
	imported := 0
	for _, host := range hosts {
		if saved[strings.ToLower(host)] {
			continue
		}
		if err := m.store.SaveProfile(settings.Profile{Host: host}); err != nil {
			m.reportSettings(err)
			return
		}
		saved[strings.ToLower(host)] = true
		imported++
	}
	m.loadProfiles()
	m.settingsNotice = newNotice(fmt.Sprintf("Imported %d servers from ~/.ssh/config", imported), nil)
}

func (m *Model) updateProfileSearch(msg tea.Msg) tea.Cmd {
	return updateSearch(&m.profileSearch, &m.profileIndex, msg)
}

func (m *Model) forgetSecret(p settings.Profile) tea.Cmd {
	if m.secrets == nil {
		return nil
	}
	secrets, account := m.secrets, profile.Endpoint(p)
	return func() tea.Msg {
		_ = secrets.Delete(account)
		return nil
	}
}
