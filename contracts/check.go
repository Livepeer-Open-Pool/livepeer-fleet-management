// Package contracts holds the shapes the Fleet Manager and Open Pool exchange,
// as Go types generated from contracts/schemas (see contracts.gen.go).
//
// Decode with json.Unmarshal, which requires every field and checks each one.
// Call Validate before encoding a value built in Go. Unknown fields are
// ignored, so a newer producer can add a field without breaking an older
// reader.
package contracts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"time"
)

// requireKeys fails when a JSON object lacks one of keys, or holds null for it.
func requireKeys(data []byte, typeName string, keys []string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return fmt.Errorf("%s: %w", typeName, err)
	}
	for _, key := range keys {
		raw, ok := fields[key]
		switch {
		case !ok:
			return fmt.Errorf("%s.%s: missing", typeName, key)
		case bytes.Equal(bytes.TrimSpace(raw), []byte("null")):
			return fmt.Errorf("%s.%s: must not be null", typeName, key)
		}
	}
	return nil
}

func checkPattern(name, value string, pattern *regexp.Regexp) error {
	if !pattern.MatchString(value) {
		return fmt.Errorf("%s: %q does not match %s", name, value, pattern)
	}
	return nil
}

// checkStrings checks a list of strings: present, and each matching pattern.
func checkStrings(name string, values []string, pattern *regexp.Regexp) error {
	if values == nil {
		return fmt.Errorf("%s: must be a list, not null", name)
	}
	for i, v := range values {
		if err := checkPattern(fmt.Sprintf("%s[%d]", name, i), v, pattern); err != nil {
			return err
		}
	}
	return nil
}

// checkStringsEnum checks a list of strings: present, and each allowed.
func checkStringsEnum(name string, values []string, allowed ...string) error {
	if values == nil {
		return fmt.Errorf("%s: must be a list, not null", name)
	}
	for i, v := range values {
		if err := checkEnum(fmt.Sprintf("%s[%d]", name, i), v, allowed...); err != nil {
			return err
		}
	}
	return nil
}

func checkEnum(name, value string, allowed ...string) error {
	for _, a := range allowed {
		if value == a {
			return nil
		}
	}
	return fmt.Errorf("%s: %q is not one of %q", name, value, allowed)
}

func checkDateTime(name, value string) error {
	if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
		return fmt.Errorf("%s: %q is not an RFC 3339 date-time", name, value)
	}
	return nil
}

func checkMin(name string, value, minimum int64) error {
	if value < minimum {
		return fmt.Errorf("%s: %d is less than %d", name, value, minimum)
	}
	return nil
}

func checkMax(name string, value, maximum int64) error {
	if value > maximum {
		return fmt.Errorf("%s: %d is more than %d", name, value, maximum)
	}
	return nil
}

func checkRange(name string, value, minimum, maximum int64) error {
	if err := checkMin(name, value, minimum); err != nil {
		return err
	}
	return checkMax(name, value, maximum)
}

func checkNested(name string, value interface{ Validate() error }) error {
	if err := value.Validate(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// checkList validates every element, and refuses nil, which encodes as null.
func checkList[T any, P interface {
	*T
	Validate() error
}](name string, list []T) error {
	if list == nil {
		return fmt.Errorf("%s: must be a list, not null", name)
	}
	for i := range list {
		if err := P(&list[i]).Validate(); err != nil {
			return fmt.Errorf("%s[%d]: %w", name, i, err)
		}
	}
	return nil
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
