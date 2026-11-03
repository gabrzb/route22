package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// interactiveLogin runs a handshake against a server that accepts only
// keyboard-interactive and asks the given rounds, expecting the given answers.
func interactiveLogin(t *testing.T, o Options, rounds [][]string, echo [][]bool, want [][]string) (offered bool, err error) {
	t.Helper()
	serverSocket, clientSocket := socketPair(t)
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostKey, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{KeyboardInteractiveCallback: func(_ ssh.ConnMetadata, ask ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
		for i, questions := range rounds {
			answers, err := ask("", "Two-step sign-in", questions, echo[i])
			if err != nil {
				return nil, err
			}
			if !slices.Equal(answers, want[i]) {
				return nil, errors.New("wrong answers")
			}
		}
		return nil, nil
	}}
	config.AddHostKey(hostKey)
	go func() {
		if conn, _, _, err := ssh.NewServerConn(serverSocket, config); err == nil {
			_ = conn.Close()
		}
	}()
	l := &login{session: context.Background(), offered: &offered}
	methods, _, err := authentication(context.Background(), o, l)
	if err != nil {
		t.Fatal(err)
	}
	conn, _, _, err := ssh.NewClientConn(clientSocket, "server.test:22", &ssh.ClientConfig{
		User: "deploy", Auth: methods, HostKeyCallback: ssh.FixedHostKey(hostKey.PublicKey()),
	})
	if conn != nil {
		_ = conn.Close()
	}
	return offered, err
}

func TestKeyboardInteractiveAnswersThePassword(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	password := [][]string{{"Password: "}}
	hidden := [][]bool{{false}}
	if offered, err := interactiveLogin(t, Options{Secret: "s3cret"}, password, hidden, [][]string{{"s3cret"}}); err != nil || !offered {
		t.Fatalf("the password should answer a PAM password prompt: offered=%v err=%v", offered, err)
	}
	if _, err := interactiveLogin(t, Options{PromptForPassword: true}, password, hidden, [][]string{{"x"}}); !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("without a password the app should be asked for one, got %v", err)
	}
	if offered, err := interactiveLogin(t, Options{Secret: "wrong"}, password, hidden, [][]string{{"s3cret"}}); err == nil || !offered {
		t.Fatalf("a refused password should count as offered: offered=%v err=%v", offered, err)
	}
}

func TestKeyboardInteractiveAsksForMoreThanThePassword(t *testing.T) {
	t.Setenv("SSH_AUTH_SOCK", "")
	rounds := [][]string{{"Password: "}, {"Verification code: "}}
	echo := [][]bool{{false}, {true}}
	want := [][]string{{"s3cret"}, {"123456"}}
	var asked []Prompt
	prompt := func(ctx context.Context, p Prompt) ([]string, error) {
		asked = append(asked, p)
		return []string{"123456"}, nil
	}
	offered, err := interactiveLogin(t, Options{Secret: "s3cret", Prompt: prompt}, rounds, echo, want)
	if err != nil {
		t.Fatalf("a one-time code should go to the prompter: %v", err)
	}
	if len(asked) != 1 || asked[0].Questions[0] != "Verification code: " || !asked[0].Echo[0] || asked[0].Instruction != "Two-step sign-in" {
		t.Fatalf("prompts = %+v", asked)
	}
	if offered {
		t.Fatal("after a later round, a failure must not be blamed on the password")
	}

	_, err = interactiveLogin(t, Options{Secret: "s3cret"}, rounds, echo, want)
	if err == nil || !strings.Contains(err.Error(), "one-time code") {
		t.Fatalf("without a prompter the error should explain what is missing, got %v", err)
	}

	cancel := func(context.Context, Prompt) ([]string, error) { return nil, ErrLoginCancelled }
	if _, err := interactiveLogin(t, Options{Secret: "s3cret", Prompt: cancel}, rounds, echo, want); !errors.Is(err, ErrLoginCancelled) {
		t.Fatalf("cancelling the prompt should stop the login, got %v", err)
	}
}
