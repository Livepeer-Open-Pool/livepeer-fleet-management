// Package store keeps what a relay must remember across restarts.
package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// CredentialFile is the file, in the relay's state directory, holding the
// runner credential the node issued.
const CredentialFile = "runner-credential"

// Credential keeps the relay's runner credential in a file only the relay's
// user can read. A relay that restarts with it re-attaches to its registration
// at once, instead of waiting for the node to expire it.
type Credential struct{ dir string }

// NewCredential keeps the credential in dir.
func NewCredential(dir string) *Credential { return &Credential{dir: dir} }

func (c *Credential) path() string { return filepath.Join(c.dir, CredentialFile) }

// Load returns the saved credential, or "" if none is saved.
func (c *Credential) Load() (string, error) {
	data, err := os.ReadFile(c.path())
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(data)), err
}

// Save keeps secret, replacing the saved one in a single rename so a crash
// never leaves half a credential. An empty secret forgets the saved one.
func (c *Credential) Save(secret string) error {
	if secret == "" {
		if err := os.Remove(c.path()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return writeAtomically(c.dir, CredentialFile, []byte(secret))
}

// writeAtomically writes data to name in dir, readable by its owner only,
// replacing the file in a single rename so a crash never leaves half of it.
func writeAtomically(dir, name string, data []byte) error {
	tmp, err := os.CreateTemp(dir, name+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}
