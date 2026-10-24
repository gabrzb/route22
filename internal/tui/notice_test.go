package tui

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestFooterNoticeExpiresWithoutHidingANewerNotice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &tab{}
		m := &Model{width: 80, height: 24, tabs: []*tab{session}}

		session.report("First action", nil)
		_, firstTimer := m.Update(nil)
		if firstTimer == nil || !strings.Contains(ansi.Strip(m.View().Content), "First action") {
			t.Fatal("the first completed action should appear in the footer")
		}

		time.Sleep(2 * time.Second)
		session.report("New action", nil)
		start := time.Now()
		_, secondTimer := m.Update(nil)
		if secondTimer == nil {
			t.Fatal("a new alert should get its own timer")
		}

		m.Update(firstTimer())
		if !strings.Contains(ansi.Strip(m.View().Content), "New action") {
			t.Fatal("an earlier timer hid the new alert")
		}

		m.Update(secondTimer())
		if time.Since(start) != 3*time.Second || strings.Contains(ansi.Strip(m.View().Content), "New action") {
			t.Fatal("the new alert should disappear after three seconds")
		}
	})
}
