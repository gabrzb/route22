// Package lockpass hashes and checks the password that locks the app.
package lockpass

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters: the second recommended option of RFC 9106.
const (
	lockTime    = 3
	lockMemory  = 64 * 1024 // KiB
	lockThreads = 4
	lockKeyLen  = 32
)

// Hash returns a salted Argon2id hash of the password, safe to save.
func Hash(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	key := argon2.IDKey([]byte(password), salt, lockTime, lockMemory, lockThreads, lockKeyLen)
	return "argon2id-t3$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key)
}

// Check reports whether the password is the one stored was hashed from.
// A stored value in any other form never matches.
func Check(stored, password string) bool {
	parts := strings.Split(stored, "$")
	// Up to 0.4.0 hashes used one pass; they stay valid until the password changes.
	passes := map[string]uint32{"argon2id": 1, "argon2id-t3": lockTime}[parts[0]]
	if len(parts) != 3 || passes == 0 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[1])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[2])
	if err1 != nil || err2 != nil || len(want) == 0 { // an empty key would match any password
		return false
	}
	got := argon2.IDKey([]byte(password), salt, passes, lockMemory, lockThreads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}
