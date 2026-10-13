package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"

	"ssh-client/internal/keychain"
	"ssh-client/internal/settings"
	"ssh-client/internal/tui"
)

func run() error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return fmt.Errorf("execute em um terminal interativo")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	// Keep the existing configuration path so saved sessions remain available.
	store, err := settings.Open(filepath.Join(config, "ssh-client"))
	if err != nil {
		return fmt.Errorf("abrir configurações: %w", err)
	}
	defer store.Close()
	model, err := tui.New(ctx, store, keychain.System{})
	if err != nil {
		return fmt.Errorf("carregar configurações: %w", err)
	}
	_, err = tea.NewProgram(model, tea.WithContext(ctx)).Run()
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, tui.AppName+":", err)
		os.Exit(1)
	}
}
