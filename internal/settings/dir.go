package settings

import (
	"errors"
	"os"
	"path/filepath"
)

// Dir returns the settings folder inside the user's configuration folder. The
// first time, it moves the folder that versions before Route22's rename used.
// If the move fails, for example while another copy of the app has the
// database open, the old folder stays in use.
func Dir(config string) string {
	dir := filepath.Join(config, "route22")
	legacy := filepath.Join(config, "ssh-client")
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		return dir
	}
	if _, err := os.Stat(filepath.Join(legacy, "settings.sqlite")); err != nil {
		return dir
	}
	if err := os.Rename(legacy, dir); err != nil {
		return legacy
	}
	return dir
}
