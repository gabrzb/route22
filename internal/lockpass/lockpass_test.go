package lockpass

import (
	"strings"
	"testing"
)

func TestHashChecksOnlyTheSamePassword(t *testing.T) {
	stored := Hash("hunter22")
	if strings.Contains(stored, "hunter22") || !strings.HasPrefix(stored, "argon2id-t3$") {
		t.Fatalf("Hash = %q", stored)
	}
	if !Check(stored, "hunter22") || Check(stored, "hunter2") {
		t.Fatal("only the hashed password should match")
	}
	if Hash("hunter22") == stored {
		t.Fatal("each hash should have its own salt")
	}
	for _, bad := range []string{"", "hunter22", "argon2id$x", "bcrypt$a$b", "argon2id$!$!", "argon2id$$", "argon2id-t3$$", "argon2id$c2FsdA$"} {
		if Check(bad, "hunter22") {
			t.Errorf("Check(%q) should not match", bad)
		}
	}
}

func TestCheckAcceptsHashesOfOlderVersions(t *testing.T) {
	// Saved by 0.4.0, which used one pass and did not record it.
	const stored = "argon2id$Y8ASovdDYE734ru6AHoyqg$GwZfKkiGir7+uhPu8uhM58cCSY0S+ORGjrtbamOdix0"
	if !Check(stored, "hunter22") || Check(stored, "hunter2") {
		t.Fatal("only the hashed password should match")
	}
}
