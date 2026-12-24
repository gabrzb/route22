package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestNoticesStackOldestOnTopAndExpireInTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := &tab{}
		m := &Model{width: 80, height: 24, tabs: []*tab{session}}

		session.report("First action", nil)
		_, firstTimer := m.Update(nil)
		if firstTimer == nil || !strings.Contains(ansi.Strip(m.View().Content), "First action") {
			t.Fatal("the first completed action should appear")
		}

		time.Sleep(2 * time.Second)
		session.report("New action", nil)
		start := time.Now()
		time.Sleep(time.Millisecond)
		m.settingsNotice = newNotice("App notice", nil)
		m.Update(nil)
		screen := ansi.Strip(m.View().Content)
		first, second, third := strings.Index(screen, "First action"), strings.Index(screen, "New action"), strings.Index(screen, "App notice")
		if first < 0 || second < 0 || third < 0 || !(first < second && second < third) {
			t.Fatalf("the notices should stack, the newest at the bottom:\n%s", screen)
		}

		_, secondTimer := m.Update(firstTimer())
		screen = ansi.Strip(m.View().Content)
		if strings.Contains(screen, "First action") || !strings.Contains(screen, "New action") {
			t.Fatal("the first timer should hide only the first notice")
		}
		if secondTimer == nil {
			t.Fatal("the newer notices should get their own timer")
		}

		m.Update(secondTimer())
		if time.Since(start) != 3*time.Second || strings.Contains(ansi.Strip(m.View().Content), "New action") {
			t.Fatal("the new notice should disappear after three seconds")
		}
	})
}

func TestNoticesThatOutgrowThePaneDropTheOldest(t *testing.T) {
	m := &Model{width: 80, height: 24, tabs: []*tab{{}}}
	now := time.Now()
	for i := range 8 {
		m.toasts = append(m.toasts, notice{text: fmt.Sprintf("notice %d", i), expires: now.Add(time.Minute),
			shown: now.Add(time.Duration(i) * time.Millisecond)})
	}
	stack := ansi.Strip(m.toastLayer(m.layout(), now).GetContent())
	if strings.Contains(stack, "notice 0") || !strings.Contains(stack, "notice 7") ||
		strings.Index(stack, "notice 6") > strings.Index(stack, "notice 7") {
		t.Fatalf("the newest should stay at the bottom and the oldest give way:\n%s", stack)
	}
}

func TestErrorNoticesStayLonger(t *testing.T) {
	now := time.Now()
	if n := newNotice("Done", nil); n.visible(now.Add(5 * time.Second)) {
		t.Fatal("a plain notice should be gone after three seconds")
	}
	if n := newNotice("", errors.New("broken")); !n.visible(now.Add(5*time.Second)) || n.visible(now.Add(9*time.Second)) {
		t.Fatal("an error should stay for eight seconds")
	}
}
