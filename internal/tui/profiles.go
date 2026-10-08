package tui

import (
	"net"

	tea "charm.land/bubbletea/v2"

	"ssh-client/internal/settings"
)

func profileEndpoint(p settings.Profile) string {
	return p.User + "@" + net.JoinHostPort(p.Host, p.Port)
}

func profileName(p settings.Profile) string {
	if p.Alias != "" {
		return p.Alias
	}
	return profileEndpoint(p)
}

func profileDetails(p settings.Profile) string {
	if p.Alias != "" {
		return p.Alias + " (" + profileEndpoint(p) + ")"
	}
	return profileEndpoint(p)
}

func (m *Model) loadProfiles() {
	profiles, err := m.store.Profiles()
	m.reportSettings(err)
	if err == nil {
		m.profiles = profiles
		m.profileIndex = min(m.profileIndex, max(0, len(profiles)-1))
	}
}

func (m *Model) profileKey(key string) tea.Cmd {
	switch key {
	case "esc", "p":
		m.showProfiles = false
	case "n":
		return m.connectForm(settings.Profile{Port: "22"})
	case "up", "k":
		m.profileIndex = max(0, m.profileIndex-1)
	case "down", "j":
		m.profileIndex = min(max(0, len(m.profiles)-1), m.profileIndex+1)
	case "enter", "delete":
		if len(m.profiles) == 0 {
			return nil
		}
		p := m.profiles[m.profileIndex]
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
		return m.start(&form{title: "Esquecer servidor salvo", detail: profileDetails(p), danger: true,
			onSubmit: func([]string) (tea.Cmd, error) {
				err := m.store.DeleteProfile(p)
				m.reportSettings(err)
				if err == nil {
					m.loadProfiles()
				}
				return nil, nil
			}})
	}
	return nil
}
