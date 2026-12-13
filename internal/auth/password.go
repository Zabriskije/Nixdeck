// Package auth checks the password and keeps a browser signed in.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id as RFC 9106 recommends where 2 GiB a check is too much: 64 MiB, 3 passes, 4 lanes.
// The lanes run side by side where there are cores, and one after another where there are not:
// the hash is the same either way.
const (
	argonTime    = 3
	argonMemory  = 64 * 1024 // KiB
	argonThreads = 4
	saltLen      = 16
	keyLen       = 32
)

var b64 = base64.RawStdEncoding

// ErrBadHash is a password hash this package cannot read.
var ErrBadHash = errors.New("not an argon2id password hash")

// Hash returns password as an argon2id hash in the usual text form ($argon2id$v=19$m=...).
func Hash(password string) string {
	salt := make([]byte, saltLen)
	_, _ = rand.Read(salt) // never fails
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// Password is a hash ready to check passwords against.
type Password struct {
	encoded      string
	time, memory uint32
	threads      uint8
	salt, key    []byte
}

// ParsePassword reads a hash Hash made, or any argon2id hash in the same form.
func ParsePassword(encoded string) (*Password, error) {
	encoded = strings.TrimSpace(encoded)
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return nil, ErrBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return nil, ErrBadHash
	}
	p := &Password{encoded: encoded}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return nil, ErrBadHash
	}
	// Bounds, so a hash cannot make a check take the machine's memory or minutes.
	if p.memory < 8 || p.memory > 1<<20 || p.time < 1 || p.time > 16 || p.threads < 1 {
		return nil, ErrBadHash
	}
	var err error
	if p.salt, err = b64.DecodeString(parts[4]); err != nil || len(p.salt) < 8 {
		return nil, ErrBadHash
	}
	if p.key, err = b64.DecodeString(parts[5]); err != nil || len(p.key) < 16 || len(p.key) > 64 {
		return nil, ErrBadHash
	}
	return p, nil
}

// Check reports whether password is the one hashed.
func (p *Password) Check(password string) bool {
	key := argon2.IDKey([]byte(password), p.salt, p.time, p.memory, p.threads, uint32(len(p.key)))
	return subtle.ConstantTimeCompare(key, p.key) == 1
}
