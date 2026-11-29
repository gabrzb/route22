package filelist

import (
	"cmp"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/gabrzb/route22/internal/profile"
	"github.com/gabrzb/route22/internal/sftp"
)

// Order is how a file pane orders its entries, folders always first.
type Order int

const (
	ByName Order = iota
	BySize       // largest first
	ByDate       // newest first
)

// View is what a file pane shows of its folder: entries matching Filter,
// in Order, without the ones starting with a dot when HideDotfiles is set.
type View struct {
	Filter       string
	Order        Order
	HideDotfiles bool
}

// Describe sums up the view for the pane's title, or "" for the plain listing.
func (v View) Describe() string {
	var parts []string
	switch v.Order {
	case BySize:
		parts = append(parts, "by size")
	case ByDate:
		parts = append(parts, "by date")
	}
	if v.HideDotfiles {
		parts = append(parts, "no dotfiles")
	}
	if v.Filter != "" {
		parts = append(parts, "/"+v.Filter)
	}
	if len(parts) == 0 {
		return ""
	}
	return " · " + strings.Join(parts, " · ")
}

// Facts are what arranging needs to know about an entry.
type Facts struct {
	Name     string
	Dir      bool
	Size     int64
	Modified time.Time
}

// Arrange applies the view to all, keeping the order stable among equals.
func Arrange[E any](v View, all []E, facts func(E) Facts) []E {
	filter := profile.Fold(v.Filter)
	known := make(map[int]Facts, len(all))
	var kept []int
	for i, e := range all {
		f := facts(e)
		if v.HideDotfiles && strings.HasPrefix(f.Name, ".") || filter != "" && !strings.Contains(profile.Fold(f.Name), filter) {
			continue
		}
		known[i] = f
		kept = append(kept, i)
	}
	slices.SortStableFunc(kept, func(a, b int) int {
		fa, fb := known[a], known[b]
		if fa.Dir != fb.Dir {
			if fa.Dir {
				return -1
			}
			return 1
		}
		switch v.Order {
		case BySize:
			return cmp.Compare(fb.Size, fa.Size)
		case ByDate:
			return fb.Modified.Compare(fa.Modified)
		}
		return strings.Compare(fa.Name, fb.Name)
	})
	arranged := make([]E, len(kept))
	for i, index := range kept {
		arranged[i] = all[index]
	}
	return arranged
}

// RemoteFacts are the facts of a remote entry.
func RemoteFacts(e sftp.Entry) Facts {
	return Facts{Name: e.Name, Dir: e.IsDir(), Size: int64(e.Size), Modified: e.Modified}
}

// LocalFacts reads the size and date only when the order needs them, since
// each costs a system call.
func LocalFacts(order Order) func(os.DirEntry) Facts {
	return func(e os.DirEntry) Facts {
		f := Facts{Name: e.Name(), Dir: e.IsDir()}
		if order != ByName {
			if info, err := e.Info(); err == nil {
				f.Size, f.Modified = info.Size(), info.ModTime()
			}
		}
		return f
	}
}
