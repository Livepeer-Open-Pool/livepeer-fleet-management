package runtime_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/types"
)

var noon = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)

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

func TestTheOperatorChangesTheSettingsAndReadsWhoDidWhat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	log, err := audit.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db.Write, db.Read, types.Settings{Commission: "0.15", BatchesNeedApproval: true}, noon)
	if err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return noon }
	tokens, _ := session.NewTokens([]byte(strings.Repeat("s", 40)), time.Hour, clock)
	sum := sha256.Sum256([]byte("api"))
	mux := http.NewServeMux()
	runtime.API{Settings: &service.Settings{Store: s, Now: clock}, Audit: log,
		Gate: session.Gate{Tokens: tokens, OperatorTokenSHA256: hex.EncodeToString(sum[:])}, Log: slog.New(slog.DiscardHandler)}.Register(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	operator, _ := tokens.Issue(session.Operator, "ops@open-pool.com")
	wallet, _ := tokens.Issue(session.Wallet, "0xAbC")

	var refusal contracts.Error
	for _, token := range []string{"", wallet} {
		for _, req := range [][2]string{{http.MethodGet, "/v1/settings"}, {http.MethodPut, "/v1/settings"}, {http.MethodGet, "/v1/audit"}} {
			if code := call(t, req[0], srv.URL+req[1], token, `{"commission":"0.5","batches_need_approval":true}`, &refusal); code !=
				http.StatusUnauthorized {
				t.Errorf("%s %s with %q: %d", req[0], req[1], token, code)
			}
		}
	}
	var got contracts.Settings
	if code := call(t, http.MethodGet, srv.URL+"/v1/settings", operator, "", &got); code != http.StatusOK ||
		got != (contracts.Settings{Commission: "0.15", BatchesNeedApproval: true}) {
		t.Fatalf("%d %+v", code, got)
	}
	if code := call(t, http.MethodPut, srv.URL+"/v1/settings", operator, `{"commission":"0.2","batches_need_approval":true}`, &got); code !=
		http.StatusOK || got.Commission != "0.2" {
		t.Fatalf("%d %+v", code, got)
	}
	if code := call(t, http.MethodPut, srv.URL+"/v1/settings", "api", `{"commission":"0.2","batches_need_approval":false}`, &got); code !=
		http.StatusOK || got.BatchesNeedApproval {
		t.Fatalf("by the API token: %d %+v", code, got)
	}
	if code := call(t, http.MethodPut, srv.URL+"/v1/settings", operator, `{"commission":"0.99999999999999999999","batches_need_approval":true}`,
		&refusal); code != http.StatusBadRequest {
		t.Fatalf("too many places: %d", code)
	}

	var page contracts.AuditPage
	if code := call(t, http.MethodGet, srv.URL+"/v1/audit?limit=1", operator, "", &page); code != http.StatusOK || len(page.Entries) != 1 ||
		page.Entries[0].Actor != "api token" || page.NextBefore != page.Entries[0].Seq {
		t.Fatalf("%d %+v", code, page)
	}
	if code := call(t, http.MethodGet, fmt.Sprintf("%s/v1/audit?before=%d", srv.URL, page.NextBefore), operator, "", &page); code !=
		http.StatusOK || len(page.Entries) != 1 || page.Entries[0].Actor != "ops@open-pool.com" ||
		page.Entries[0].Detail != "commission 0.15 to 0.2" || page.NextBefore != 0 {
		t.Fatalf("%d %+v", code, page)
	}
	for _, q := range []string{"?limit=0", "?limit=501", "?before=x", "?before=0"} {
		if code := call(t, http.MethodGet, srv.URL+"/v1/audit"+q, operator, "", &refusal); code != http.StatusBadRequest {
			t.Errorf("%s: %d", q, code)
		}
	}
}
