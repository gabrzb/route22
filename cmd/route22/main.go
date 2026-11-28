package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"github.com/gabrzb/route22/internal/keychain"
	"github.com/gabrzb/route22/internal/settings"
	"github.com/gabrzb/route22/internal/tui"
)

// openStore opens the settings in the user's configuration folder.
func openStore() (*settings.Store, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	store, err := settings.Open(settings.Dir(config))
	if err != nil {
		return nil, fmt.Errorf("open settings: %w", err)
	}
	return store, nil
}

// profileCommand runs route22 export, or route22 import with a file or - for
// the standard input.
func profileCommand(args []string, in io.Reader, out io.Writer) error {
	store, err := openStore()
	if err != nil {
		return err
	}
	defer store.Close()
	if args[0] == "export" {
		if len(args) != 1 {
			return errors.New("route22 export takes no arguments; redirect its output to a file")
		}
		return exportProfiles(store, out)
	}
	if len(args) != 2 {
		return errors.New("give the file to import, or - to read it from the standard input")
	}
	if args[1] != "-" {
		file, err := os.Open(args[1])
		if err != nil {
			return err
		}
		defer file.Close()
		in = file
	}
	n, err := importProfiles(store, in)
	if err == nil {
		fmt.Fprintf(out, "Imported %d servers\n", n)
	}
	return err
}

func run() error {
	if args := os.Args[1:]; len(args) > 0 && (args[0] == "export" || args[0] == "import") {
		return profileCommand(args, os.Stdin, os.Stdout)
	}
	handled, dest, err := command(os.Args[1:], os.Stdout)
	if handled {
		return err
	}
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return fmt.Errorf("run it in an interactive terminal")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	store, err := openStore()
	if err != nil {
		return err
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
