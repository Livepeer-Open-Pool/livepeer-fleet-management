package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// MeterCheckpointFile is where in its state directory a relay keeps its
// meter's last checkpoint.
const MeterCheckpointFile = "meter-checkpoint.json"

// MeterCheckpoints keeps the meter's last checkpoint, so that a relay that
// stops books the usage it held when it starts again.
type MeterCheckpoints struct{ dir string }

// NewMeterCheckpoints keeps the checkpoint in dir.
func NewMeterCheckpoints(dir string) *MeterCheckpoints { return &MeterCheckpoints{dir: dir} }

// Save replaces the kept checkpoint with c.
func (k *MeterCheckpoints) Save(c types.MeterCheckpoint) error {
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return writeAtomically(k.dir, MeterCheckpointFile, data)
}

// Load answers the kept checkpoint, and whether there is one.
func (k *MeterCheckpoints) Load() (types.MeterCheckpoint, bool, error) {
	var c types.MeterCheckpoint
	data, err := os.ReadFile(filepath.Join(k.dir, MeterCheckpointFile))
	if errors.Is(err, os.ErrNotExist) {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	return c, true, json.Unmarshal(data, &c)
}

// Clear forgets the kept checkpoint, once what it held is booked.
func (k *MeterCheckpoints) Clear() error {
	if err := os.Remove(filepath.Join(k.dir, MeterCheckpointFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
