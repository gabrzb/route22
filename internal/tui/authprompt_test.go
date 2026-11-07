package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gabrzb/route22/internal/remote"
)

func TestSignInPromptReachesTheUserAndBack(t *testing.T) {
	session := &tab{name: "private-vps", generation: 3}
	m := &Model{width: 80, height: 24, tabs: []*tab{session}}
	ask := func(p remote.Prompt) (chan []string, chan error) {
		prompts := make(chan authPrompt)
		answers, errs := make(chan []string, 1), make(chan error, 1)
		go func() {
			got, err := promptThrough(3, prompts)(context.Background(), p)
			answers <- got
			errs <- err
			close(prompts)
		}()
		m.Update(waitAuthPrompt(prompts)())
		return answers, errs
	}
	wait := func(answers chan []string, errs chan error) ([]string, error) {
		select {
		case got := <-answers:
			return got, <-errs
		case <-time.After(5 * time.Second):
			t.Fatal("the sign-in never got an answer")
			return nil, nil
		}
	}

	answers, errs := ask(remote.Prompt{Instruction: "Two-step sign-in", Questions: []string{"Verification code: "}, Echo: []bool{false}})
	if m.form == nil || m.form.Title != "Sign in to private-vps" || len(m.form.Fields) != 1 || m.form.Fields[0].Label != "Verification code" {
		t.Fatal("the question should open a sign-in dialog with one field")
	}
	screen := ansi.Strip(m.View().Content)
	if !strings.Contains(screen, "Two-step sign-in") {
		t.Fatalf("the server's instruction should be shown:\n%s", screen)
	}
	m.form.Fields[0].SetValue("123456")
	if strings.Contains(ansi.Strip(m.View().Content), "123456") {
		t.Fatal("a hidden question should be typed like a password")
	}
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if got, err := wait(answers, errs); err != nil || !slices.Equal(got, []string{"123456"}) || m.form != nil {
		t.Fatalf("submitting should answer the login: %q, %v", got, err)
	}

	answers, errs = ask(remote.Prompt{Questions: []string{"Code: "}, Echo: []bool{true}})
	m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEscape}))
	if _, err := wait(answers, errs); !errors.Is(err, remote.ErrLoginCancelled) || m.form != nil {
		t.Fatalf("Esc should cancel the login, got %v", err)
	}
}
