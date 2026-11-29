package localfs

import "testing"

func TestEditorComesFromTheEnvironment(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "code -w")
	cmd := EditorCommand("/tmp/f")
	if len(cmd.Args) != 3 || cmd.Args[0] != "code" || cmd.Args[1] != "-w" || cmd.Args[2] != "/tmp/f" {
		t.Fatalf("args = %q", cmd.Args)
	}
}
