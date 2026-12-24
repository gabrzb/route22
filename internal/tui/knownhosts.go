package tui

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/profile"
	"github.com/gabrzb/route22/internal/remote"
	"github.com/gabrzb/route22/internal/tui/components"
	"github.com/gabrzb/route22/internal/tui/form"
	"github.com/gabrzb/route22/internal/tui/theme"
)

// The known_hosts operations. Tests replace them so they never touch the
// real file.
var (
	knownHosts       = remote.KnownHosts
	forgetKnownHosts = remote.ForgetKnownHosts
	replaceHostKey   = remote.ReplaceHostKey
)

const searchPrompt = "/ "

// newSearch is the search field above a list overlay.
func (m *Model) newSearch(placeholder string) textinput.Model {
	search := textinput.New()
	search.Prompt = searchPrompt
	search.Placeholder = placeholder
	search.CharLimit = 256
	search.SetStyles(theme.InputStyles(m.colors()))
	search.SetWidth(m.searchWidth())
	return search
}

// searchWidth leaves room for the pane's borders, the prompt and the cursor.
func (m *Model) searchWidth() int {
	return max(1, m.layout().main.Dx()-4-ansi.StringWidth(searchPrompt)-1)
}

// updateSearch passes msg to a list's search field and moves the cursor back
// to the first match when the text changes, so it never points past them.
func updateSearch(search *textinput.Model, index *int, msg tea.Msg) tea.Cmd {
	before := search.Value()
	var cmd tea.Cmd
	*search, cmd = search.Update(msg)
	if search.Value() != before {
		*index = 0
	}
	return cmd
}

// knownHostsPicker is the open list of the user's known_hosts.
type knownHostsPicker struct {
	items  []remote.KnownHost
	index  int // in visible
	search textinput.Model
}

func (m *Model) openKnownHosts() tea.Cmd {
	items, err := knownHosts()
	if err != nil {
		m.settingsNotice = newNotice("", fmt.Errorf("read known_hosts: %w", err))
		return nil
	}
	m.knownHosts = &knownHostsPicker{items: items, search: m.newSearch("Search by host or fingerprint")}
	return m.knownHosts.search.Focus()
}

func (k *knownHostsPicker) visible() []remote.KnownHost {
	terms := strings.Fields(profile.Fold(k.search.Value()))
	return slices.DeleteFunc(slices.Clone(k.items), func(h remote.KnownHost) bool {
		text := profile.Fold(h.Hosts + " " + h.Type + " " + h.Fingerprint + " " + h.Marker)
		return slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(text, term) })
	})
}

func (m *Model) knownHostsKey(msg tea.KeyPressMsg) tea.Cmd {
	k := m.knownHosts
	matches := k.visible()
	switch key := msg.String(); key {
	case "esc":
		if k.search.Value() != "" {
			k.search.SetValue("")
			k.index = 0
			return nil
		}
		m.knownHosts = nil
	case "up", "down", "pgup", "pgdown":
		k.index, _ = moveCursor(key, k.index, len(matches), components.ListRows(m.layout().main, components.SearchListTop))
	case "delete":
		if len(matches) == 0 {
			return nil
		}
		entry := matches[k.index]
		return m.start(&form.Form{Title: "Forget the key of " + entry.Hosts,
			Details: []string{entry.Type + " " + entry.Fingerprint, "The next connection will ask whether to trust the server again."},
			OnSubmit: func([]string) (tea.Cmd, error) {
				if err := forgetKnownHosts(entry); err != nil {
					return nil, err
				}
				items, err := knownHosts()
				if err != nil {
					return nil, err
				}
				k.items = items
				k.index = min(k.index, max(0, len(k.visible())-1))
				m.settingsNotice = newNotice("Forgot the key of "+entry.Hosts, nil)
				return nil, nil
			}})
	default:
		return updateSearch(&k.search, &k.index, msg)
	}
	return nil
}

func (m *Model) knownHostsView(rect image.Rectangle) string {
	k := m.knownHosts
	matches := k.visible()
	items := make([]components.ListItem, len(matches))
	for i, h := range matches {
		name := h.Hosts
		if h.Marker != "" {
			name = h.Marker + " " + name
		}
		items[i] = components.ListItem{Name: name, Detail: h.Type + " " + h.Fingerprint}
	}
	return components.SearchList(m.colors(), rect, "Known hosts", k.search.View(), k.search.Value() != "",
		items, len(k.items), k.index, "~/.ssh/known_hosts has no keys", "No keys found")
}

// replaceKeyForm shows the old and new keys of a server whose key changed
// and, once the user checked the new one with the server, replaces it and
// connects again. No starts selected, as in every confirmation.
func (m *Model) replaceKeyForm(t *tab, changed *remote.ChangedHostError, retry func() tea.Cmd) tea.Cmd {
	details := []string{"The key of " + changed.Host + " is not the one saved. This happens when the server is " +
		"reinstalled, but also when someone is intercepting the connection. Replace it only after checking the new key with the server."}
	for _, saved := range changed.Saved() {
		details = append(details, "Saved: "+saved)
	}
	details = append(details, "New:   "+changed.Key.Type()+" "+changed.Fingerprint())
	return m.start(&form.Form{Title: "Replace the server's key", Details: details,
		OnSubmit: func([]string) (tea.Cmd, error) {
			if err := replaceHostKey(changed); err != nil {
				return nil, fmt.Errorf("could not replace the key: %w", err)
			}
			t.report("Server key replaced in known_hosts", nil)
			return retry(), nil
		}})
}
