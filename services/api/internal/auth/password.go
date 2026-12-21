// Package auth holds passwords, login sessions, CSRF tokens and rate limits.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// Argon2id settings: the OWASP minimum (19 MiB, 2 passes, 1 lane). Memory stays small because many teams log in at the
// same moment when the round starts; Hasher also limits how many hashes run at once.
const (
	memoryKiB   = 19 * 1024
	iterations  = 2
	parallelism = 1
	keyLength   = 32
	saltLength  = 16
)

// Hasher hashes and checks passwords, with a cap on simultaneous work.
type Hasher struct {
	slots chan struct{}
}

// ErrBusy means every hashing slot stayed taken for several seconds, so the caller should try again later.
var ErrBusy = errors.New("auth: too many logins at once")

// acquire takes a hashing slot, waiting at most 5 seconds for one. Without a limit a flood of logins would queue every other
// login and registration behind it.
func (hasher *Hasher) acquire() bool {
	select {
	case hasher.slots <- struct{}{}:
		return true
	case <-time.After(5 * time.Second):
		return false
	}
}

// NewHasher allows at most concurrent hashes at the same time.
func NewHasher(concurrent int) *Hasher {
	return &Hasher{slots: make(chan struct{}, concurrent)}
}

// Hash returns a PHC formatted argon2id string.
func (hasher *Hasher) Hash(password string) (string, error) {
	if !hasher.acquire() {
		return "", ErrBusy
	}
	defer func() { <-hasher.slots }()

	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, iterations, memoryKiB, parallelism, keyLength)

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memoryKiB, iterations, parallelism,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// Check reports whether the password matches the stored hash, in constant time.
func (hasher *Hasher) Check(password string, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("auth: unsupported password hash")
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, err
	}

	if !hasher.acquire() {
		return false, ErrBusy
	}
	defer func() { <-hasher.slots }()
	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(len(want)))

	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// DummyCheck does the same work as a real check, so a login for an unknown email takes as long as one for a known email.
func (hasher *Hasher) DummyCheck(password string) {
	if !hasher.acquire() {
		return
	}
	defer func() { <-hasher.slots }()
	_ = argon2.IDKey([]byte(password), make([]byte, saltLength), iterations, memoryKiB, parallelism, keyLength)
}
