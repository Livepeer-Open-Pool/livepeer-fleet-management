// Package config reads the "payouts" section of the pool service's config:
// the payout wallet, a keystore file and its password file, and the chain it
// pays on, set apart from the chain members sign in on. The chain's RPC
// address comes from the config, or from a file when it holds its provider's
// key. Without the section the pool has no payout wallet: payouts are
// approved and not sent.
package config

import (
	"bytes"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/accounts/keystore"
)

// Config is the payout wallet.
type Config struct {
	RPC     string // the chain's JSON-RPC, such as https://arb1.arbitrum.io/rpc
	ChainID int64  // the chain it must answer for, such as 42161; nothing is sent on another
	Key     *ecdsa.PrivateKey
	// ReplaceAfter is how long a payment's transaction may wait unmined
	// before it is replaced, at its own nonce, with a higher fee: five
	// minutes by default.
	ReplaceAfter time.Duration
}

// Parse reads the section, the keystore and its password, using read, and
// says whether there is a wallet. Unknown fields are refused, so the
// password is never written into the config itself.
func Parse(section []byte, read func(string) ([]byte, error)) (Config, bool, error) {
	if len(bytes.TrimSpace(section)) == 0 {
		return Config{}, false, nil
	}
	var raw struct {
		RPC          string `json:"rpc"`
		RPCFile      string `json:"rpc_file"`
		ChainID      int64  `json:"chain_id"`
		KeystoreFile string `json:"keystore_file"`
		PasswordFile string `json:"password_file"`
		ReplaceAfter string `json:"replace_after"`
	}
	dec := json.NewDecoder(bytes.NewReader(section))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Config{}, false, fmt.Errorf("pool config: payouts: %w", err)
	}
	cfg := Config{RPC: raw.RPC, ChainID: raw.ChainID, ReplaceAfter: 5 * time.Minute}
	if raw.RPCFile != "" {
		if raw.RPC != "" {
			return Config{}, false, errors.New("pool config: payouts: give the chain's JSON-RPC address as rpc or in rpc_file, not both")
		}
		address, err := read(raw.RPCFile)
		if err != nil {
			return Config{}, false, fmt.Errorf("pool config: payouts: rpc_file: %w", err)
		}
		cfg.RPC = strings.TrimSpace(string(address))
	}
	// The address may hold a key, so what was given is never said back.
	u, err := url.Parse(cfg.RPC)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "wss" && u.Scheme != "ws") {
		return Config{}, false, errors.New("pool config: payouts: rpc, or the file rpc_file names, must hold the chain's JSON-RPC address, such as https://arb1.arbitrum.io/rpc")
	}
	if cfg.ChainID < 1 {
		return Config{}, false, errors.New("pool config: payouts: chain_id must be the chain payouts are made on, such as 42161")
	}
	keyJSON, err := read(raw.KeystoreFile)
	if err != nil {
		return Config{}, false, fmt.Errorf("pool config: payouts: keystore_file: %w", err)
	}
	password, err := read(raw.PasswordFile)
	if err != nil {
		return Config{}, false, fmt.Errorf("pool config: payouts: password_file: %w", err)
	}
	key, err := keystore.DecryptKey(keyJSON, strings.TrimRight(string(password), "\r\n"))
	if err != nil {
		return Config{}, false, fmt.Errorf("pool config: payouts: the keystore did not open with the password in password_file: %w", err)
	}
	cfg.Key = key.PrivateKey
	if raw.ReplaceAfter != "" {
		if cfg.ReplaceAfter, err = time.ParseDuration(raw.ReplaceAfter); err != nil || cfg.ReplaceAfter < time.Second {
			return Config{}, false, errors.New("pool config: payouts: replace_after must be a duration of a second or more, such as 5m")
		}
	}
	return cfg, true, nil
}
