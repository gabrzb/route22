package localfs

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// EditorCommand is the editor to open a file with: $VISUAL, then $EDITOR,
// which may hold arguments such as "code -w", then the system's.
func EditorCommand(file string) *exec.Cmd {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if fields := strings.Fields(os.Getenv(name)); len(fields) > 0 {
			return exec.Command(fields[0], append(fields[1:], file)...)
		}
	}
	if runtime.GOOS == "windows" {
		return exec.Command("notepad", file)
	}
	return exec.Command("vi", file)
}
