package tui

import (
	"cmp"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gabrzb/route22/internal/profile"
	"github.com/gabrzb/route22/internal/sftp"
	"github.com/gabrzb/route22/internal/tui/form"
)

// sortOrder is how a file pane orders its entries, folders always first.
type sortOrder int

const (
	byName sortOrder = iota
	bySize           // largest first
	byDate           // newest first
)

// listView is what a file pane shows of its folder: entries matching filter,
// in order, without the ones starting with a dot when hideDotfiles is set.
type listView struct {
	filter       string
	order        sortOrder
	hideDotfiles bool
}

// describe sums up the view for the pane's title, or "" for the plain listing.
func (v listView) describe() string {
	var parts []string
	switch v.order {
	case bySize:
		parts = append(parts, "by size")
	case byDate:
		parts = append(parts, "by date")
	}
	if v.hideDotfiles {
		parts = append(parts, "no dotfiles")
	}
	if v.filter != "" {
		parts = append(parts, "/"+v.filter)
	}
	if len(parts) == 0 {
		return ""
	}
	return " · " + strings.Join(parts, " · ")
}

// fileFacts are what arranging needs to know about an entry.
type fileFacts struct {
	name     string
	dir      bool
	size     int64
	modified time.Time
}

// arrange applies the view to all, keeping the order stable among equals.
func arrange[E any](v listView, all []E, facts func(E) fileFacts) []E {
	filter := profile.Fold(v.filter)
	known := make(map[int]fileFacts, len(all))
	var kept []int
	for i, e := range all {
		f := facts(e)
		if v.hideDotfiles && strings.HasPrefix(f.name, ".") || filter != "" && !strings.Contains(profile.Fold(f.name), filter) {
			continue
		}
		known[i] = f
		kept = append(kept, i)
	}
	slices.SortStableFunc(kept, func(a, b int) int {
		fa, fb := known[a], known[b]
		if fa.dir != fb.dir {
			if fa.dir {
				return -1
			}
			return 1
		}
		switch v.order {
		case bySize:
			return cmp.Compare(fb.size, fa.size)
		case byDate:
			return fb.modified.Compare(fa.modified)
		}
		return strings.Compare(fa.name, fb.name)
	})
	arranged := make([]E, len(kept))
	for i, index := range kept {
		arranged[i] = all[index]
	}
	return arranged
}

func remoteFacts(e sftp.Entry) fileFacts {
	return fileFacts{name: e.Name, dir: e.IsDir(), size: int64(e.Size), modified: e.Modified}
}

// localFacts reads the size and date only when the order needs them, since
// each costs a system call.
func localFacts(order sortOrder) func(os.DirEntry) fileFacts {
	return func(e os.DirEntry) fileFacts {
		f := fileFacts{name: e.Name(), dir: e.IsDir()}
		if order != byName {
			if info, err := e.Info(); err == nil {
				f.size, f.modified = info.Size(), info.ModTime()
			}
		}
		return f
	}
}

// viewKey changes the view of a pane: S cycles the order, . hides or shows
// dotfiles and / asks for a filter. It reports whether the key was one of them.
func (m *Model) viewKey(v *listView, key string, apply func()) (tea.Cmd, bool) {
	switch key {
	case "S":
		v.order = (v.order + 1) % 3
	case ".":
		v.hideDotfiles = !v.hideDotfiles
	case "/":
		return m.start(&form.Form{Title: "Filter the listing", SubmitLabel: "Filter",
			Details: []string{"Show the entries whose name has this text, ignoring case. Leave it empty to show all."},
			Fields:  []form.Field{form.Input("Name has", v.filter, false)},
			OnSubmit: func(values []string) (tea.Cmd, error) {
				v.filter = strings.TrimSpace(values[0])
				apply()
				return nil, nil
			}}), true
	default:
		return nil, false
	}
	apply()
	return nil, true
}
