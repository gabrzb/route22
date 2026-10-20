package filelist

import (
	"testing"
	"time"
)

func TestDateLabelAndColumns(t *testing.T) {
	now := time.Date(2026, 11, 27, 15, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		t    time.Time
		want string
	}{
		{time.Date(2026, 11, 27, 9, 5, 0, 0, time.UTC), "27 nov 09:05"},
		{time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), " 1 jun 00:00"},
		{time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), " 1 mai  2026"},
		{time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC), " 3 jan  2027"},
		{time.Time{}, "—"},
	} {
		if got := DateLabel(tt.t, now); got != tt.want {
			t.Errorf("DateLabel(%v) = %q, want %q", tt.t, got, tt.want)
		}
	}
	for _, tt := range []struct {
		width            int
		date, permission bool
	}{{24, false, false}, {30, false, true}, {37, true, false}, {41, true, false}, {42, true, true}} {
		if date, permission := VisibleColumns(tt.width); date != tt.date || permission != tt.permission {
			t.Errorf("VisibleColumns(%d) = %v, %v", tt.width, date, permission)
		}
	}
}

func TestSizeAndColumnsKeepFixedWidths(t *testing.T) {
	for size, want := range map[uint64]string{0: "0 B", 1023: "1023 B", 1536: "1,5 KiB", 5 << 30: "5,0 GiB"} {
		if got := Size(size); got != want {
			t.Errorf("Size(%d) = %q, want %q", size, got, want)
		}
	}
	l := Labels{"1,5 KiB", "27 nov 09:05", "0644"}
	if got := l.Columns(false, false); got != "1,5 KiB" {
		t.Errorf("size column = %q", got)
	}
	if got := l.Columns(true, true); got != "1,5 KiB 27 nov 09:05 0644" {
		t.Errorf("all columns = %q", got)
	}
	if got := Header.Columns(true, true); len(got) != len(l.Columns(true, true)) {
		t.Errorf("header %q is not as wide as the rows", got)
	}
}
