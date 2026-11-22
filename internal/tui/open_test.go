package tui

import (
	"context"
	"testing"

	"github.com/gabrzb/route22/internal/settings"
)

func TestCommandLineDestinationReusesOrSavesASession(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	prod := settings.Profile{Host: "10.0.0.5", User: "deploy", Alias: "Prod"}
	if _, err := store.AddSession(prod); err != nil {
		t.Fatal(err)
	}
	open := func(dest settings.Profile) *Model {
		m, err := New(context.Background(), store, nil)
		if err != nil {
			t.Fatal(err)
		}
		m.OpenOnStart(dest)
		m.Init()
		return m
	}

	m := open(settings.Profile{Host: "prod"})
	if len(m.tabs) != 1 || !m.current().busy {
		t.Fatalf("the alias should reuse its session, tabs = %d", len(m.tabs))
	}
	m = open(settings.Profile{Host: "10.0.0.5", User: "deploy"})
	if len(m.tabs) != 1 || !m.current().busy {
		t.Fatal("the same destination should reuse its session")
	}
	m = open(settings.Profile{Host: "new.example", User: "root"})
	if len(m.tabs) != 2 || m.current().profile.Host != "new.example" || !m.current().busy {
		t.Fatal("a new destination should get a session")
	}
	if sessions, _ := store.Sessions(); len(sessions) != 2 {
		t.Fatalf("the new session should be saved, sessions = %d", len(sessions))
	}
}
