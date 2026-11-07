package config_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts/keystore"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/google/uuid"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/config"
)

func files(t *testing.T) (func(string) ([]byte, error), string) {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	id, _ := uuid.NewRandom()
	k := &keystore.Key{Id: id, Address: crypto.PubkeyToAddress(key.PublicKey), PrivateKey: key}
	data, err := keystore.EncryptKey(k, "correct horse", keystore.LightScryptN, keystore.LightScryptP)
	if err != nil {
		t.Fatal(err)
	}
	contents := map[string][]byte{"/etc/pool/payout.json": data, "/etc/pool/payout.password": []byte("correct horse\n"),
		"/etc/pool/wrong.password": []byte("battery staple")}
	return func(path string) ([]byte, error) {
		if c, ok := contents[path]; ok {
			return c, nil
		}
		return nil, errors.New("no such file")
	}, k.Address.Hex()
}

const base = `"rpc":"https://arb1.arbitrum.io/rpc","chain_id":42161,"keystore_file":"/etc/pool/payout.json",` +
	`"password_file":"/etc/pool/payout.password"`

func TestReadsThePayoutWallet(t *testing.T) {
	read, address := files(t)
	cfg, ok, err := config.Parse([]byte(`{`+base+`}`), read)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if cfg.RPC != "https://arb1.arbitrum.io/rpc" || cfg.ChainID != 42161 || crypto.PubkeyToAddress(cfg.Key.PublicKey).Hex() != address ||
		cfg.ReplaceAfter != 5*time.Minute {
		t.Fatalf("got %+v", cfg)
	}
	if cfg, _, err := config.Parse([]byte(`{`+base+`,"replace_after":"2m"}`), read); err != nil || cfg.ReplaceAfter != 2*time.Minute {
		t.Fatalf("got %+v, %v", cfg, err)
	}
	// No section, no wallet: payouts are approved and not sent.
	if _, ok, err := config.Parse(nil, read); err != nil || ok {
		t.Fatalf("no section: %v, %v", ok, err)
	}
}

func TestRefusesAPayoutWalletItCannotUse(t *testing.T) {
	read, _ := files(t)
	for name, section := range map[string]string{
		"no rpc":                `{"chain_id":42161,"keystore_file":"/etc/pool/payout.json","password_file":"/etc/pool/payout.password"}`,
		"an rpc with no scheme": `{"rpc":"arb1.arbitrum.io","chain_id":42161,"keystore_file":"/etc/pool/payout.json","password_file":"/etc/pool/payout.password"}`,
		"no chain":              `{"rpc":"https://arb1.arbitrum.io/rpc","keystore_file":"/etc/pool/payout.json","password_file":"/etc/pool/payout.password"}`,
		"no keystore":           `{"rpc":"https://arb1.arbitrum.io/rpc","chain_id":42161,"keystore_file":"/none","password_file":"/etc/pool/payout.password"}`,
		"the wrong password":    `{"rpc":"https://arb1.arbitrum.io/rpc","chain_id":42161,"keystore_file":"/etc/pool/payout.json","password_file":"/etc/pool/wrong.password"}`,
		"a password inline":     `{` + base + `,"password":"correct horse"}`,
		"no time to replace":    `{` + base + `,"replace_after":"0s"}`,
	} {
		if _, _, err := config.Parse([]byte(section), read); err == nil {
			t.Errorf("%s: took it", name)
		}
	}
}
