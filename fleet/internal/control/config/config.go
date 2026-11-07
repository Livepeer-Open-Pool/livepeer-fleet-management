// Package config reads fleet control's settings.
package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Config is fleet control's settings.
type Config struct {
	Listen         string `json:"listen"`         // where the Control API is served
	Database       string `json:"database"`       // the SQLite file, an absolute path
	APITokenFile   string `json:"api_token_file"` // holds the operator's API token
	APITokenSHA256 string `json:"-"`              // the token is kept only as its SHA-256
}

// Parse reads fleet control's JSON config, and the operator's API token from
// the file it names, using read. Unknown fields are refused.
func Parse(data []byte, read func(string) ([]byte, error)) (Config, error) {
	var cfg Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("fleet control config: %w", err)
	}
	switch {
	case cfg.Listen == "":
		return Config{}, errors.New("fleet control config: listen is empty; give an address such as :8080")
	case !filepath.IsAbs(cfg.Database):
		return Config{}, fmt.Errorf("fleet control config: database %q must be an absolute path", cfg.Database)
	}
	token, err := read(cfg.APITokenFile)
	if err != nil {
		return Config{}, fmt.Errorf("fleet control config: read api_token_file %s: %w", cfg.APITokenFile, err)
	}
	trimmed := strings.TrimSpace(string(token))
	if trimmed == "" {
		return Config{}, fmt.Errorf("fleet control config: the token file %s is empty", cfg.APITokenFile)
	}
	sum := sha256.Sum256([]byte(trimmed))
	cfg.APITokenSHA256 = hex.EncodeToString(sum[:])
	return cfg, nil
}
