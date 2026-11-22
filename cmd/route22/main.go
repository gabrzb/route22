package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"github.com/gabrzb/route22/internal/keychain"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui"
)

func run() error {
	handled, dest, err := command(os.Args[1:], os.Stdout)
	if handled {
		return err
	}
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return fmt.Errorf("run it in an interactive terminal")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	store, err := settings.Open(settings.Dir(config))
	if err != nil {
		return fmt.Errorf("open settings: %w", err)
	}
	defer store.Close()
	model, err := tui.New(ctx, store, keychain.System{})
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	if dest != nil {
		model.OpenOnStart(*dest)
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
