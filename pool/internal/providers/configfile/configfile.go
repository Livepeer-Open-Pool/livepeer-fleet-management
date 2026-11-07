// Package configfile splits the pool service's one JSON config into the
// sections its parts read: each named section goes to the part that owns
// it, and the rest to the ledger, so every part parses strictly only what
// is its own.
package configfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// Split answers each named section that data holds, and data without them.
func Split(data []byte, names ...string) (map[string][]byte, []byte, error) {
	var fields map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&fields); err != nil {
		return nil, nil, fmt.Errorf("pool config: %w", err)
	}
	if fields == nil || dec.More() {
		return nil, nil, errors.New("pool config: must be one JSON object")
	}
	sections := map[string][]byte{}
	for _, name := range names {
		if section, ok := fields[name]; ok {
			sections[name] = section
			delete(fields, name)
		}
	}
	rest, err := json.Marshal(fields)
	return sections, rest, err
}
