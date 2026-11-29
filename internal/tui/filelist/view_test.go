package filelist

import (
	"strings"
	"testing"
	"time"

	"github.com/gabrzb/route22/internal/sftp"
)

func TestArrangeFiltersSortsAndHidesDotfiles(t *testing.T) {
	now := time.Now()
	all := []sftp.Entry{
		{Name: "small.txt", Mode: 0o100644, Size: 10, Modified: now.Add(-time.Hour)},
		{Name: ".env", Mode: 0o100600, Size: 5, Modified: now.Add(-2 * time.Hour)},
		{Name: "Big.LOG", Mode: 0o100644, Size: 900, Modified: now.Add(-3 * time.Hour)},
		{Name: "logs", Mode: 0o040755, Modified: now},
	}
	names := func(v View) string {
		var n []string
		for _, e := range Arrange(v, all, RemoteFacts) {
			n = append(n, e.Name)
		}
		return strings.Join(n, " ")
	}
	for _, tt := range []struct {
		view View
		want string
	}{
		{View{}, "logs .env Big.LOG small.txt"},
		{View{Order: BySize}, "logs Big.LOG small.txt .env"},
		{View{Order: ByDate}, "logs small.txt .env Big.LOG"},
		{View{Order: ByDate, HideDotfiles: true}, "logs small.txt Big.LOG"},
		{View{Order: ByDate, HideDotfiles: true, Filter: "log"}, "logs Big.LOG"},
	} {
		if got := names(tt.view); got != tt.want {
			t.Errorf("Arrange(%+v) = %q, want %q", tt.view, got, tt.want)
		}
	}
	if got := (View{Order: ByDate, HideDotfiles: true, Filter: "log"}).Describe(); got != " · by date · no dotfiles · /log" {
		t.Fatalf("Describe = %q", got)
	}
	if got := (View{}).Describe(); got != "" {
		t.Fatalf("Describe of the plain listing = %q", got)
	}
}
