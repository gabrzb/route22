package tui

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/lockpass"
	"github.com/gabrzb/route22/internal/settings"
)

func typeText(m *Model, text string) {
	for _, r := range text {
		m.Update(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
	}
}

func TestLockPasswordHidesTheAppUntilTyped(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.AddSession(settings.Profile{Host: "secret.example"}); err != nil {
		t.Fatal(err)
	}

	// Set it in the preferences.
	m, err := New(context.Background(), store, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'o', Text: "o"}))
	m.form.Fields[4].SetValue("abc")
	m.submit(m.form)
	if m.form == nil || m.form.Err == nil {
		t.Fatal("a lock password shorter than 4 characters should be refused")
	}
	m.form.Fields[4].SetValue("hunter22")
	m.submit(m.form)
	if m.form != nil || m.lockHash == "" {
		t.Fatal("the lock password should be saved")
	}

	// A new start asks for it before showing anything.
	m, err = New(context.Background(), store, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.Init()
	if !m.locked || strings.Contains(ansi.Strip(m.View().Content), "secret.example") {
		t.Fatal("the app should start locked, hiding the sessions")
	}
	typeText(m, "wrong")
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if !m.locked || m.lockErr == "" {
		t.Fatal("a wrong password should keep the app locked")
	}
	typeText(m, "hunter22")
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if m.locked {
		t.Fatal("the right password should unlock")
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: 'l', Mod: tea.ModCtrl}))
	if !m.locked {
		t.Fatal("Ctrl+L should lock again")
	}
	if stored, _ := store.Setting(lockSetting); strings.Contains(stored, "hunter22") || !lockpass.Check(stored, "hunter22") {
		t.Fatal("only a hash of the password should be saved")
	}
}

func TestSavedServersAreGrouped(t *testing.T) {
	m := &Model{profiles: []settings.Profile{
		{Host: "a.example"}, {Host: "b.example", Group: "Staging"}, {Host: "c.example", Group: "prod"},
	}}
	var hosts []string
	for _, p := range m.visibleProfiles() {
		hosts = append(hosts, p.Host)
	}
	if strings.Join(hosts, " ") != "c.example b.example a.example" {
		t.Fatalf("order = %q", hosts)
	}
	m.profileSearch.SetValue("staging")
	if got := m.visibleProfiles(); len(got) != 1 || got[0].Host != "b.example" {
		t.Fatalf("the search should match the group: %+v", got)
	}
}

func TestIdleAppLocksItself(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := &Model{width: 96, height: 24, lockHash: lockpass.Hash("hunter22"), prefs: preferences{autoLock: 2 * time.Minute}}
		if m.Update(nil); !m.idleWaiting {
			t.Fatal("the idle timer should run")
		}
		time.Sleep(90 * time.Second)
		m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
		time.Sleep(time.Minute)
		if m.Update(idleElapsed{}); m.locked || !m.idleWaiting {
			t.Fatal("a key should start the wait again")
		}
		time.Sleep(time.Minute)
		if m.Update(idleElapsed{}); !m.locked || m.idleWaiting {
			t.Fatal("two idle minutes should lock the app and stop the timer")
		}
	})
}

func TestIdleLockNeedsAPassword(t *testing.T) {
	m := &Model{width: 96, height: 24, prefs: defaultPreferences}
	m.preferencesForm()
	m.form.Fields[6].SetValue("5")
	if m.submit(m.form); m.form == nil || m.form.Err == nil {
		t.Fatal("locking when idle without a password should be refused")
	}
	m.form.Fields[4].SetValue("hunter22")
	if m.submit(m.form); m.form != nil || m.prefs.autoLock != 5*time.Minute {
		t.Fatalf("auto lock = %v", m.prefs.autoLock)
	}
}

func TestTheAppLocksFromATerminal(t *testing.T) {
	m, _, _ := shellModel(t)
	m.lockHash = lockpass.Hash("hunter22")
	press(m, tea.Key{Code: 'l', Mod: tea.ModCtrl})
	if m.locked {
		t.Fatal("Ctrl+L alone belongs to the remote program")
	}
	press(m, tea.Key{Code: ']', Mod: tea.ModCtrl})
	press(m, tea.Key{Code: 'l', Mod: tea.ModCtrl})
	if !m.locked {
		t.Fatal("Ctrl+] Ctrl+L should lock the app")
	}
}
