package config_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/config"
)

func files(contents map[string]string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		if c, ok := contents[path]; ok {
			return []byte(c), nil
		}
		return nil, errors.New("no such file")
	}
}

var secret = strings.Repeat("s", 40)

func TestReadsTheSignInSection(t *testing.T) {
	read := files(map[string]string{"/etc/pool/session_secret": secret + "\n"})
	cfg, err := config.Parse([]byte(`{"session_secret_file":"/etc/pool/session_secret","domains":["app.open-pool.com"],
		"operator_email":"Ops@Open-Pool.com"}`), read)
	if err != nil {
		t.Fatal(err)
	}
	want := config.Config{SessionSecret: []byte(secret), SessionTTL: 12 * time.Hour, Domains: []string{"app.open-pool.com"},
		ChainID: 42161, OperatorEmail: "Ops@Open-Pool.com"}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got  %+v\nwant %+v", cfg, want)
	}

	cfg, err = config.Parse([]byte(`{"session_secret_file":"/etc/pool/session_secret","domains":["app.open-pool.com",
		"localhost:5173"],"operator_email":"ops@open-pool.com","session_ttl":"2h","chain_id":421614}`), read)
	if err != nil || cfg.SessionTTL != 2*time.Hour || cfg.ChainID != 421614 || len(cfg.Domains) != 2 {
		t.Fatalf("got %+v, %v", cfg, err)
	}
}

func TestRefusesASignInSectionItCannotUse(t *testing.T) {
	read := files(map[string]string{"/s": secret, "/short": "too short"})
	for name, section := range map[string]string{
		"no section":           ``,
		"no secret file":       `{"domains":["a.example"],"operator_email":"ops@a.example"}`,
		"a missing file":       `{"session_secret_file":"/none","domains":["a.example"],"operator_email":"ops@a.example"}`,
		"a short secret":       `{"session_secret_file":"/short","domains":["a.example"],"operator_email":"ops@a.example"}`,
		"a secret inline":      `{"session_secret":"` + secret + `","domains":["a.example"],"operator_email":"ops@a.example"}`,
		"no domains":           `{"session_secret_file":"/s","operator_email":"ops@a.example"}`,
		"a URL for a domain":   `{"session_secret_file":"/s","domains":["https://a.example"],"operator_email":"ops@a.example"}`,
		"no operator":          `{"session_secret_file":"/s","domains":["a.example"]}`,
		"not an email":         `{"session_secret_file":"/s","domains":["a.example"],"operator_email":"ops"}`,
		"a session of no time": `{"session_secret_file":"/s","domains":["a.example"],"operator_email":"ops@a.example","session_ttl":"0s"}`,
		"no chain":             `{"session_secret_file":"/s","domains":["a.example"],"operator_email":"ops@a.example","chain_id":-1}`,
	} {
		if _, err := config.Parse([]byte(section), read); err == nil {
			t.Errorf("%s: took it", name)
		}
	}
}
