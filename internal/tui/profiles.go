package tui

import (
	"fmt"
	"net"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/form"
)

// profileEndpoint names a profile by user:port, leaving out the user and the
// port when they come from ~/.ssh/config. It also names the saved password.
func profileEndpoint(p settings.Profile) string {
	endpoint := p.Host
	if p.Port != "" {
		endpoint = net.JoinHostPort(p.Host, p.Port)
	}
	if p.User != "" {
		endpoint = p.User + "@" + endpoint
	}
	return endpoint
}

func profileName(p settings.Profile) string {
	if p.Alias != "" {
		return p.Alias
	}
	return profileEndpoint(p)
}

func (m *Model) loadProfiles() {
	profiles, err := m.store.Profiles()
	m.reportSettings(err)
	if err == nil {
		m.profiles = profiles
		m.profileIndex = min(m.profileIndex, max(0, len(m.visibleProfiles())-1))
	}
}

// fold lowercases and drops Portuguese accents, so "producao" finds "Produção".
var accents = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "é", "e", "è", "e", "ê", "e",
	"í", "i", "ì", "i", "ó", "o", "ò", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c",
)

func fold(s string) string { return accents.Replace(strings.ToLower(s)) }

// matchProfiles keeps the profiles whose alias, user, host or port contain every
// word of the query, ignoring case and accents. Substrings suit short, structured
// names better than fuzzy matching, which would match "10.5" in most addresses.
// Profiles whose alias or host starts with the first word come first.
func matchProfiles(profiles []settings.Profile, query string) []settings.Profile {
	terms := strings.Fields(fold(query))
	if len(terms) == 0 {
		return profiles
	}
	var matches []settings.Profile
	for _, p := range profiles {
		text := fold(p.Alias + " " + profileEndpoint(p) + " " + p.Group)
		if !slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(text, term) }) {
			matches = append(matches, p)
		}
	}
	prefix := func(p settings.Profile) bool {
		return strings.HasPrefix(fold(p.Alias), terms[0]) || strings.HasPrefix(fold(p.Host), terms[0])
	}
	slices.SortStableFunc(matches, func(a, b settings.Profile) int {
		switch {
		case prefix(a) == prefix(b):
			return 0
		case prefix(a):
			return -1
		default:
			return 1
		}
	})
	return matches
}

// visibleProfiles are the saved servers the search finds, grouped: servers
// with a group first, by group name, then the others, each keeping the
// order of the search.
func (m *Model) visibleProfiles() []settings.Profile {
	matches := matchProfiles(m.profiles, m.profileSearch.Value())
	slices.SortStableFunc(matches, func(a, b settings.Profile) int {
		switch {
		case a.Group == "" || b.Group == "":
			return strings.Compare(b.Group, a.Group) // "" sorts last
		}
		return strings.Compare(fold(a.Group), fold(b.Group))
	})
	return matches
}

func (m *Model) openProfiles() tea.Cmd {
	m.showProfiles, m.profileIndex = true, 0
	m.loadProfiles()
	m.profileSearch = m.newSearch("Search by alias, host or user")
	return m.profileSearch.Focus()
}

func (m *Model) resizeProfileSearch() {
	m.profileSearch.SetWidth(max(1, m.layout().main.Dx()-4-ansi.StringWidth(m.profileSearch.Prompt)-1))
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
	before := m.profileSearch.Value()
	var cmd tea.Cmd
	m.profileSearch, cmd = m.profileSearch.Update(msg)
	if m.profileSearch.Value() != before {
		m.profileIndex = 0
	}
	return cmd
}

func (m *Model) forgetSecret(p settings.Profile) tea.Cmd {
	if m.secrets == nil {
		return nil
	}
	secrets, account := m.secrets, profileEndpoint(p)
	return func() tea.Msg {
		_ = secrets.Delete(account)
		return nil
	}
}
