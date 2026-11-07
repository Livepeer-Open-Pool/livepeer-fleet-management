package store

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

// LoadOrCreateKey reads the key fleet control signs servers' desired state
// with, from the file at path, creating the file with a new key when there
// is none. Agents trust the key they were installed with, so losing this
// file means installing every agent again. Ported from the go-livepeer pool.
func LoadOrCreateKey(path string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, fmt.Errorf("creating the signing key: %w", err)
		}
		if _, err := file.WriteString(base64.StdEncoding.EncodeToString(key.Seed()) + "\n"); err != nil {
			file.Close()
			return nil, fmt.Errorf("writing the signing key: %w", err)
		}
		return key, file.Close()
	}
	if err != nil {
		return nil, fmt.Errorf("reading the signing key: %w", err)
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("%s does not hold a signing key", path)
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
