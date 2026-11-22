package runtime_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
)

var noon = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)

type pool struct {
	url              string
	operator, wallet string // sessions
	tokens           *session.Tokens
	control          *control
	mail             *mailbox
	apps             *service.Applications
}

type mailbox struct {
	mu   sync.Mutex
	sent []string
}

func (m *mailbox) Send(_ context.Context, to, subject, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, to+": "+subject+"\n"+text)
	return nil
}

func serve(t *testing.T) pool {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// The audit log's table, which the store writes its entries into.
	if _, err := audit.Open(db.Write, db.Read); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return noon }
	tokens, err := session.NewTokens([]byte(strings.Repeat("s", 40)), time.Hour, clock)
	if err != nil {
		t.Fatal(err)
	}
	control, fleet := startControl(t)
	box := &mailbox{}
	apps := &service.Applications{Store: s, Mail: box, Fleet: fleet, Region: "us-east", RegionName: "US East",
		AdminSite: "https://admin.open-pool.com", OperatorEmail: "ops@open-pool.com", Now: clock, NewID: service.RandomID,
		Log: slog.New(slog.DiscardHandler)}
	members := &service.Members{Store: s, Mail: box, Fleet: fleet, Region: "us-east", RegionName: "US East",
		AdminSite: "https://admin.open-pool.com", OperatorEmail: "ops@open-pool.com", Now: clock, NewID: service.RandomID,
		Log: slog.New(slog.DiscardHandler)}
	mux := http.NewServeMux()
	runtime.API{
		Terms:        &service.Terms{Store: s, Now: clock},
		Applications: apps,
		Members:      members,
		Fleet:        fleet,
		Gate:         session.Gate{Tokens: tokens},
		Log:          slog.New(slog.DiscardHandler),
	}.Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	operator, _ := tokens.Issue(session.Operator, "ops@open-pool.com")
	wallet, _ := tokens.Issue(session.Wallet, "0xAbC")
	return pool{url: srv.URL, operator: operator, wallet: wallet, tokens: tokens, control: control, mail: box, apps: apps}
}

// call sends body with the session and decodes the answer into out.
func call(t *testing.T, method, url, token, body string, out any) int {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s %s answered %d %s: %v", method, url, res.StatusCode, data, err)
		}
	}
	return res.StatusCode
}

func TestTheOperatorPublishesTermsAndAnyoneReadsThem(t *testing.T) {
	p := serve(t)
	var inForce contracts.TermsInForce
	if code := call(t, http.MethodGet, p.url+"/v1/terms", "", "", &inForce); code != http.StatusOK || len(inForce.Terms) != 0 {
		t.Fatalf("before any: %d %+v", code, inForce)
	}
	var refusal contracts.Error
	for _, token := range []string{"", p.wallet} {
		if code := call(t, http.MethodPost, p.url+"/v1/terms", token, `{"scope":"global","body":"Be good."}`, &refusal); code !=
			http.StatusUnauthorized {
			t.Fatalf("published without the operator: %d %+v", code, refusal)
		}
	}
	var published contracts.Terms
	if code := call(t, http.MethodPost, p.url+"/v1/terms", p.operator, `{"scope":"global","body":"Be good."}`, &published); code !=
		http.StatusOK {
		t.Fatalf("%d", code)
	}
	want := contracts.Terms{Scope: "global", Version: 1, Body: "Be good.", Hash: types.Hash("Be good."),
		PublishedAt: "2026-11-07T12:00:00Z"}
	if published != want {
		t.Fatalf("got  %+v\nwant %+v", published, want)
	}
	if code := call(t, http.MethodGet, p.url+"/v1/terms", "", "", &inForce); code != http.StatusOK || len(inForce.Terms) != 1 ||
		inForce.Terms[0] != want {
		t.Fatalf("in force: %d %+v", code, inForce)
	}
	for name, body := range map[string]string{
		"blank terms":        `{"scope":"global","body":"   "}`,
		"an unknown scope":   `{"scope":"local","body":"Be good."}`,
		"terms over 256 KiB": `{"scope":"global","body":"` + strings.Repeat("a", types.MaxTermsBody+1) + `"}`,
	} {
		if code := call(t, http.MethodPost, p.url+"/v1/terms", p.operator, body, &refusal); code != http.StatusBadRequest {
			t.Errorf("%s: %d %+v", name, code, refusal)
		}
	}
}
