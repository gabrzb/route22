package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"testing"
	"time"

	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/sys/windows"
)

// agentPipe creates a named pipe server and returns its name and a channel that
// delivers the server end once a client connects.
func agentPipe(t *testing.T) (string, <-chan *os.File) {
	t.Helper()
	var suffix [8]byte
	rand.Read(suffix[:])
	name := `\\.\pipe\route22-test-` + hex.EncodeToString(suffix[:])
	utf16, err := windows.UTF16PtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateNamedPipe(utf16, windows.PIPE_ACCESS_DUPLEX,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT, 1, 4096, 4096, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := os.NewFile(uintptr(handle), name)
	t.Cleanup(func() { _ = server.Close() })
	connected := make(chan *os.File, 1)
	go func() {
		if err := windows.ConnectNamedPipe(handle, nil); err == nil || errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
			connected <- server
		}
	}()
	return name, connected
}

func TestAgentPipeStopsWaitingForASilentAgent(t *testing.T) {
	name, connected := agentPipe(t)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	pipe, err := dialAgentPipe(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	<-connected

	done := make(chan error, 1)
	go func() {
		_, err := agent.NewClient(pipe).List()
		done <- err
	}()
	select {
	case err := <-done:
		// The agent client flattens the error, so only its failure is checked.
		if err == nil {
			t.Fatal("a silent agent should fail the request")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("agent request did not respect the deadline")
	}
}

func TestAgentPipeListsKeys(t *testing.T) {
	name, connected := agentPipe(t)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keyring := agent.NewKeyring()
	if err := keyring.Add(agent.AddedKey{PrivateKey: key}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pipe, err := dialAgentPipe(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	go func() { _ = agent.ServeAgent(keyring, <-connected) }()

	keys, err := agent.NewClient(pipe).List()
	if err != nil || len(keys) != 1 {
		t.Fatalf("keys = %d, err = %v", len(keys), err)
	}
}

func TestAgentPipeMissingMeansNoAgent(t *testing.T) {
	_, err := dialAgentPipe(context.Background(), `\\.\pipe\route22-test-missing`)
	if !errors.Is(err, errNoAgent) {
		t.Fatalf("err = %v, want errNoAgent", err)
	}
}
