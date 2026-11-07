package store

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// Outbox keeps the usage records the relay has not yet delivered, one JSON
// record a line, in a file in its state directory. Records leave it only once
// fleet control has taken them, so a relay that restarts delivers what it had
// not; fleet control keeps a record delivered twice once.
type Outbox struct {
	path string
	mu   sync.Mutex
}

// NewOutbox keeps the outbox in dir.
func NewOutbox(dir string) *Outbox {
	return &Outbox{path: filepath.Join(dir, "usage-outbox.jsonl")}
}

// Append adds records to the outbox, on disk before it returns.
func (o *Outbox) Append(records []types.UsageRecord) error {
	if len(records) == 0 {
		return nil
	}
	var buf bytes.Buffer
	for _, r := range records {
		line, err := json.Marshal(r)
		if err != nil {
			return err
		}
		buf.Write(append(line, '\n'))
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	f, err := os.OpenFile(o.path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Pending returns at most max records, oldest first.
func (o *Outbox) Pending(max int) ([]types.UsageRecord, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	all, err := o.read()
	if len(all) > max {
		all = all[:max]
	}
	return all, err
}

// Remove drops the records fleet control took, rewriting the file in a
// single rename.
func (o *Outbox) Remove(ids []string) error {
	taken := make(map[string]bool, len(ids))
	for _, id := range ids {
		taken[id] = true
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	all, err := o.read()
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	for _, r := range all {
		if taken[r.RecordID] {
			continue
		}
		line, err := json.Marshal(r)
		if err != nil {
			return err
		}
		buf.Write(append(line, '\n'))
	}
	tmp, err := os.CreateTemp(filepath.Dir(o.path), "usage-outbox.*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	if _, err := tmp.Write(buf.Bytes()); err != nil {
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
	return os.Rename(tmp.Name(), o.path)
}

// read returns every record in the file. A last line cut short by a crash
// is skipped: it was never acknowledged.
func (o *Outbox) read() ([]types.UsageRecord, error) {
	f, err := os.Open(o.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []types.UsageRecord
	lines := bufio.NewScanner(f)
	lines.Buffer(make([]byte, 64<<10), 1<<20)
	for lines.Scan() {
		var r types.UsageRecord
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
			continue
		}
		out = append(out, r)
	}
	if err := lines.Err(); err != nil {
		return out, fmt.Errorf("reading the usage outbox: %w", err)
	}
	return out, nil
}
