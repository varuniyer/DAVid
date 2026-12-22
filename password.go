package main

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
)

// passwordHashName starts a password hash, which reads "pbkdf2-sha256$<iterations>$<salt>$<key>" with
// the salt and the key in base64. The key is PBKDF2's output under HMAC-SHA-256.
const passwordHashName = "pbkdf2-sha256"

// randomBytes returns a slice that rand.Read fills whole, since rand.Read ends the process when it fails.
func randomBytes(length int) []byte {
	filled := make([]byte, length)
	rand.Read(filled)
	return filled
}

func hashPassword(password string, iterations int, salt []byte) (string, error) {
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, sha256.Size)
	encode := base64.RawStdEncoding.EncodeToString
	return strings.Join([]string{passwordHashName, strconv.Itoa(iterations), encode(salt), encode(key)}, "$"), err
}

// A passwordCheck holds a password hash's fields, and the HMAC digest of the last password that verified, under
// a key made for this process, so a repeated password costs one HMAC in place of the key derivation.
type passwordCheck struct {
	iterations int
	salt, key  []byte
	hmacKey    []byte
	verified   atomic.Pointer[[]byte]
}

func readPasswordHash(hash string) (*passwordCheck, error) {
	fields := strings.Split(hash, "$")
	if len(fields) != 4 || fields[0] != passwordHashName {
		return nil, errors.New("The password hash file holds a line that \"david hash\" printed.")
	}
	iterations, err := strconv.Atoi(fields[1])
	if err != nil {
		return nil, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(fields[2])
	if err != nil {
		return nil, err
	}
	key, err := base64.RawStdEncoding.DecodeString(fields[3])
	if err != nil {
		return nil, err
	}
	return &passwordCheck{iterations: iterations, salt: salt, key: key, hmacKey: randomBytes(sha256.Size)}, nil
}

func (check *passwordCheck) accepts(password string) bool {
	passwordHasher := hmac.New(sha256.New, check.hmacKey)
	passwordHasher.Write([]byte(password))
	digest := passwordHasher.Sum(nil)
	if verified := check.verified.Load(); verified != nil && hmac.Equal(digest, *verified) {
		return true
	}
	key, err := pbkdf2.Key(sha256.New, password, check.salt, check.iterations, len(check.key))
	if err != nil || subtle.ConstantTimeCompare(key, check.key) != 1 {
		return false
	}
	check.verified.Store(&digest)
	return true
}
