package remote

import (
	"context"
	"errors"
	"net"
	"time"

	"golang.org/x/crypto/ssh"
)

// handshakeTimeout bounds connecting and authenticating, except while a
// Prompter waits for the user.
const handshakeTimeout = 15 * time.Second

// Prompt is a round of a keyboard-interactive login that asks for more than
// the password, such as a one-time code.
type Prompt struct {
	Name, Instruction string
	Questions         []string
	Echo              []bool // whether each answer may be shown as it is typed
}

// Prompter answers a Prompt, or returns an error such as ErrLoginCancelled.
// It may take as long as the user needs: the connection does not time out
// while it waits, but it stops waiting when ctx ends.
type Prompter func(ctx context.Context, p Prompt) ([]string, error)

var ErrLoginCancelled = errors.New("sign-in cancelled")

// login is the state one connection attempt shares with its auth methods.
type login struct {
	session context.Context // bounds how long a prompt may wait
	socket  net.Conn        // set once dialed, so a prompt can lift its deadline
	offered *bool           // the saved or typed secret reached the server
	keys    []string        // identity files to offer when the user named no key
	certs   []string        // CertificateFile certificates for them
	rounds  int
}

// keyboardInteractive answers the first round, when it is a single hidden
// question, with the password, the way servers using PAM ask for it. Other
// rounds go to the Prompter.
func keyboardInteractive(o Options, l *login) ssh.AuthMethod {
	return ssh.KeyboardInteractive(func(name, instruction string, questions []string, echo []bool) ([]string, error) {
		if len(questions) == 0 {
			return nil, nil
		}
		l.rounds++
		password := l.rounds == 1 && len(questions) == 1 && !echo[0] && o.KeyPath == ""
		switch {
		case password && o.Secret != "":
			*l.offered = true
			return []string{o.Secret}, nil
		case password && o.PromptForPassword:
			return nil, ErrPasswordRequired
		case o.Prompt == nil:
			return nil, errors.New("the server asks for more than a password, such as a one-time code")
		}
		// A failure after this round may come from these answers, not from the
		// password, so it must not make the caller forget a saved password.
		*l.offered = false
		if l.socket != nil {
			_ = l.socket.SetDeadline(time.Time{})
		}
		answers, err := o.Prompt(l.session, Prompt{Name: name, Instruction: instruction, Questions: questions, Echo: echo})
		if l.socket != nil {
			_ = l.socket.SetDeadline(time.Now().Add(handshakeTimeout))
		}
		if err != nil {
			return nil, err
		}
		if len(answers) != len(questions) {
			return nil, errors.New("the sign-in prompt was not fully answered")
		}
		return answers, nil
	})
}
