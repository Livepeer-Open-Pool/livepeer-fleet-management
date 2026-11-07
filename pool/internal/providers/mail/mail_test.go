package mail_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/mail"
)

type sent struct {
	path, auth string
	body       map[string]any
}

// resend is a Resend-compatible API that keeps what it was sent.
func resend(t *testing.T) (*httptest.Server, func() []sent) {
	t.Helper()
	var mu sync.Mutex
	var all []sent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(data, &body)
		mu.Lock()
		all = append(all, sent{r.URL.Path, r.Header.Get("Authorization"), body})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"email_1"}`)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []sent {
		mu.Lock()
		defer mu.Unlock()
		return append([]sent(nil), all...)
	}
}

func secretFile(t *testing.T, content string) string {
	t.Helper()
	path := t.TempDir() + "/key"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSendsThroughTheConfiguredAPI(t *testing.T) {
	srv, all := resend(t)
	key := secretFile(t, "re_test_key\n")
	// With and without a trailing slash, and under a path, as a
	// self-hosted Resend-compatible service might be.
	for _, api := range []string{srv.URL, srv.URL + "/", srv.URL + "/api"} {
		m, err := mail.New([]byte(`{"api":"`+api+`","api_key_file":"`+key+`","from":"Open Pool <pool@open-pool.com>"}`),
			os.ReadFile, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		if err := m.Send(context.Background(), "ops@open-pool.com", "An application needs approval", "Alice applied."); err != nil {
			t.Fatal(err)
		}
	}
	got := all()
	if len(got) != 3 || got[0].path != "/emails" || got[1].path != "/emails" || got[2].path != "/api/emails" {
		t.Fatalf("sent %+v", got)
	}
	want := map[string]any{"from": "Open Pool <pool@open-pool.com>", "to": []any{"ops@open-pool.com"},
		"subject": "An application needs approval", "text": "Alice applied."}
	if got[0].auth != "Bearer re_test_key" || !reflect.DeepEqual(got[0].body, want) {
		t.Fatalf("sent %+v", got[0])
	}
}

func TestReportsASendTheAPIRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = io.WriteString(w, `{"name":"validation_error","message":"invalid from address"}`)
	}))
	defer srv.Close()
	m, err := mail.New([]byte(`{"api":"`+srv.URL+`","api_key_file":"`+secretFile(t, "k")+`","from":"pool@open-pool.com"}`),
		os.ReadFile, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Send(context.Background(), "ops@open-pool.com", "s", "b"); err == nil || !strings.Contains(err.Error(), "invalid from address") {
		t.Fatalf("got %v", err)
	}
}

func TestNeedsAKeyAndAFromAddress(t *testing.T) {
	key := secretFile(t, "re_key")
	for name, section := range map[string]string{
		"no key file":   `{"from":"pool@open-pool.com"}`,
		"an empty key":  `{"api_key_file":"` + secretFile(t, " \n") + `","from":"pool@open-pool.com"}`,
		"no from":       `{"api_key_file":"` + key + `"}`,
		"not a URL":     `{"api":"not a url","api_key_file":"` + key + `","from":"pool@open-pool.com"}`,
		"a key inline":  `{"api_key":"re_key","from":"pool@open-pool.com"}`,
		"not an object": `[]`,
	} {
		if _, err := mail.New([]byte(section), os.ReadFile, slog.New(slog.DiscardHandler)); err == nil {
			t.Errorf("%s: took it", name)
		}
	}
	// No API means Resend's own.
	if _, err := mail.New([]byte(`{"api_key_file":"`+key+`","from":"pool@open-pool.com"}`), os.ReadFile,
		slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
}

// Without mail set up, nothing is sent and nothing of what would have been
// sent reaches the log: it may hold a sign-in code.
func TestWithoutMailNothingIsSentOrLogged(t *testing.T) {
	var logs bytes.Buffer
	m, err := mail.New(nil, os.ReadFile, slog.New(slog.NewJSONHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	err = m.Send(context.Background(), "ops@open-pool.com", "Your Open Pool sign-in code", "Your code is 482913.")
	if !errors.Is(err, mail.ErrNotSetUp) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(logs.String(), "mail_not_set_up") || strings.Contains(logs.String(), "482913") ||
		strings.Contains(logs.String(), "ops@open-pool.com") {
		t.Fatalf("logged %s", logs.String())
	}
}
