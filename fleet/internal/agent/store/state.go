// Package store keeps what a fleet agent must remember across restarts: the
// last desired state it accepted.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// StateFile keeps the last desired state in the agent's state folder.
type StateFile struct{ path string }

// NewStateFile keeps the state in dir.
func NewStateFile(dir string) *StateFile {
	return &StateFile{path: filepath.Join(dir, "desired-state.json")}
}

// stored is the state as written: what fleet control signed, field for field.
type stored struct {
	ServerID   string `json:"server_id"`
	IssuedAt   int64  `json:"issued_at"`
	Generation string `json:"generation"`
	Compose    string `json:"compose"`
	Signature  string `json:"signature"`
}

// Save keeps s, replacing the last one in a single rename.
func (f *StateFile) Save(s desired.Signed) error {
	data, err := json.Marshal(stored(s))
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.path), "desired-state.*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), f.path)
}

// Load returns the last state kept, if there is one. The caller verifies it.
func (f *StateFile) Load() (desired.Signed, bool, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return desired.Signed{}, false, nil
	}
	if err != nil {
		return desired.Signed{}, false, err
	}
	var s stored
	if err := json.Unmarshal(data, &s); err != nil {
		return desired.Signed{}, false, err
	}
	return desired.Signed(s), true, nil
}
