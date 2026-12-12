package components

import (
	"image"
	"testing"
)

func TestDangerActionsSitApartOnlyWhenEverythingFits(t *testing.T) {
	actions := []ActionItem{{Label: "Reconnect"}, {Label: "Edit"}, {Label: "Delete", Danger: true}}
	tall := image.Rect(0, 0, 40, SessionActionRow+1+4)
	first := tall.Min.Y + SessionActionRow
	for row, want := range []int{0, 1, -1, 2} {
		if got := SessionActionAt(tall, actions, 0, first+row); got != want {
			t.Fatalf("row %d = action %d, want %d", row, got, want)
		}
	}
	// Without room for the gap, the actions scroll as before.
	short := image.Rect(0, 0, 40, SessionActionRow+1+2)
	if got := SessionActionAt(short, actions, 2, first+1); got != 2 {
		t.Fatalf("the selected last action should show in the last row, got %d", got)
	}
}
