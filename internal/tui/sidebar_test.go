package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/tui/components"
)

func TestNewSessionFollowsTheLastVisibleSession(t *testing.T) {
	for _, count := range []int{2, 40} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			m := &Model{width: 80, height: 24}
			for i := range count {
				m.tabs = append(m.tabs, &tab{name: fmt.Sprintf("servidor-%02d", i)})
			}
			m.active = count - 1
			lines := strings.Split(ansi.Strip(m.View().Content), "\n")
			last := fmt.Sprintf("servidor-%02d", count-1)
			row := -1
			for y, line := range lines {
				if strings.Contains(line, last) {
					row = y
				}
			}
			if row < 0 || !strings.Contains(lines[row+1], components.NewSessionLabel) {
				t.Fatalf("%q should be right below %s:\n%s", components.NewSessionLabel, last, strings.Join(lines, "\n"))
			}
			x := strings.Index(lines[row+1], components.NewSessionLabel)
			m.Update(tea.MouseClickMsg(tea.Mouse{X: ansi.StringWidth(lines[row+1][:x]), Y: row + 1, Button: tea.MouseLeft}))
			if m.form == nil {
				t.Fatalf("clicking %q should open the connection form", components.NewSessionLabel)
			}
		})
	}
}
