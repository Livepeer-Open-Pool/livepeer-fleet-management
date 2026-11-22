//go:build contract

package contracttest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	ledgerruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/runtime"
	ledgerservice "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/service"
	ledgerstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
)

const (
	operatorToken = "operator-token"
	relayToken    = "relay-token"
)

// fleetControl builds fleet control from this checkout and starts it with an
// empty database, the operator's token and the relays' token, as an operator
// would. It answers fleet control's address, and stops it when the test ends.
func fleetControl(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	binary := filepath.Join(dir, "fleet-control")
	build := exec.Command("go", "build", "-o", binary, "./cmd/fleet-control")
	build.Dir = "../../fleet"
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building fleet control: %v\n%s", err, out)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	file := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	config, err := json.Marshal(map[string]any{
		"listen":           addr,
		"database":         filepath.Join(dir, "fleet.sqlite"),
		"api_token_file":   file("api_token", operatorToken),
		"relay_token_file": file("relay_token", relayToken),
		"signing_key_file": filepath.Join(dir, "signing.key"),
		"agent":            map[string]string{"image": "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0", "relay_url": "wss://relay.example/tunnel"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	control := exec.Command(binary, "-config", file("control.json", string(config)))
	control.Stdout, control.Stderr = &logs, &logs
	if err := control.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = control.Process.Signal(syscall.SIGTERM)
		_ = control.Wait()
		if t.Failed() {
			t.Logf("fleet control's log:\n%s", logs.String())
		}
	})
	url := "http://" + addr
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if res, err := http.Get(url + "/healthz"); err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return url
			}
		}
	}
	t.Fatal("fleet control did not start")
	return ""
}

// deliver posts records to fleet control's usage log as a relay does: a
// hundred at a time, with the relays' token.
func deliver(t *testing.T, control string, records []contracts.UsageRecord) {
	t.Helper()
	for i := 0; i < len(records); i += 100 {
		body, err := json.Marshal(contracts.UsageReport{Records: records[i:min(i+100, len(records))]})
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest(http.MethodPost, control+"/v1/relay/usage", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+relayToken)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusNoContent {
			t.Fatalf("fleet control refused the usage: %d", res.StatusCode)
		}
	}
}

var errStopped = errors.New("the pool stopped")

// stopsAfter reads the usage log through a feed for so many pages, then
// fails, as a pool stopped between pages does.
type stopsAfter struct {
	feed  ledgerservice.Feed
	pages int
}

func (s *stopsAfter) Page(ctx context.Context, after int64) ([]types.Usage, int64, error) {
	if s.pages == 0 {
		return nil, 0, errStopped
	}
	s.pages--
	return s.feed.Page(ctx, after)
}

// TestThePoolReadsFleetControlsUsageLog: usage delivered to a fleet control
// built from this checkout, as a relay delivers it, twice; read by the pool's
// ledger a page at a time, with the pool restarted between pages; booked
// once, each record in the window it ended in.
func TestThePoolReadsFleetControlsUsageLog(t *testing.T) {
	ctx := context.Background()
	control := fleetControl(t)
	monday := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC) // the pool's first day
	nextMonday := monday.AddDate(0, 0, 7)

	requests := func(id, owner string, ended time.Time, n int64, value string) contracts.UsageRecord {
		return contracts.UsageRecord{RecordID: id, Kind: "requests", RelayID: "relay-1", ServerID: "gpu-1", DeploymentID: "echo",
			OwnerID: owner, SessionID: "", StartedAt: ended.Add(-time.Minute).Format(time.RFC3339Nano),
			EndedAt: ended.Format(time.RFC3339Nano), DurationMs: 0, Requests: n, PriceUSD: "0.0005", PriceUnit: "request",
			ValueUSD: value}
	}
	// One record that ended the minute before the pool's first day; then 600
	// minutes of requests that week, every other one on Alice's server (4
	// requests, $0.002) and on the operator's own (2 requests, $0.001); then
	// an hour's session on Bob's server that ended as the next week began.
	usage := []contracts.UsageRecord{requests("gpu-1:echo:early", "member:alice", monday.Add(-time.Minute), 10_000, "5")}
	for i := range 600 {
		ended := monday.Add(time.Hour + time.Duration(i)*time.Minute)
		if i%2 == 0 {
			usage = append(usage, requests(fmt.Sprintf("gpu-1:echo:%03d", i), "member:alice", ended, 4, "0.002"))
		} else {
			usage = append(usage, requests(fmt.Sprintf("gpu-1:echo:%03d", i), "operator", ended, 2, "0.001"))
		}
	}
	usage = append(usage, contracts.UsageRecord{RecordID: "relay-1:s-1", Kind: "session", RelayID: "relay-1", ServerID: "gpu-2",
		DeploymentID: "live", OwnerID: "member:bob", SessionID: "s-1", StartedAt: nextMonday.Add(-time.Hour).Format(time.RFC3339Nano),
		EndedAt: nextMonday.Format(time.RFC3339Nano), DurationMs: 3_600_000, Requests: 0, PriceUSD: "1.5", PriceUnit: "hour",
		ValueUSD: "1.5"})
	deliver(t, control, usage)

	// The log holds 602 entries; the pool reads 500 at a time. It reads the
	// first page, then stops.
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	feed := ledgerruntime.Control{API: control, Token: operatorToken, HTTP: &http.Client{Timeout: 10 * time.Second}}
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := ledgerstore.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	added, ignored, err := ledgerservice.CatchUp(ctx, ledger, &stopsAfter{feed: feed, pages: 1}, monday)
	if !errors.Is(err, errStopped) || added != 499 || ignored != 1 {
		t.Fatalf("the first page: %d booked, %d before the first day, %v", added, ignored, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	// The relay, unsure fleet control has the records, delivers them all
	// again. The pool starts again and reads the rest.
	deliver(t, control, usage)
	if db, err = database.Open(path); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if ledger, err = ledgerstore.Open(db.Write, db.Read); err != nil {
		t.Fatal(err)
	}
	added, ignored, err = ledgerservice.CatchUp(ctx, ledger, feed, monday)
	if err != nil || added != 102 || ignored != 0 {
		t.Fatalf("after the restart: %d booked, %d before the first day, %v", added, ignored, err)
	}
	if added, ignored, err = ledgerservice.CatchUp(ctx, ledger, feed, monday); err != nil || added+ignored != 0 {
		t.Fatalf("read again: %d booked, %d before the first day, %v", added, ignored, err)
	}

	booked := func(start time.Time) []types.Usage {
		t.Helper()
		got, err := ledger.Booked(ctx, types.WindowOf(start))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if before := booked(monday.Add(-time.Minute)); len(before) != 0 {
		t.Fatalf("booked usage from before the first day: %+v", before)
	}
	week := booked(monday)
	ids := map[string]bool{}
	for _, u := range week {
		ids[u.RecordID] = true
	}
	if len(week) != 600 || len(ids) != 600 {
		t.Fatalf("the first week holds %d records, %d of them different; want 600", len(week), len(ids))
	}
	// Each field as fleet control numbered and served it: the early record
	// is entry 1, so the first of the week is entry 2 and Bob's is 602.
	first := types.Usage{Seq: 2, RecordID: "gpu-1:echo:000", Kind: "requests", RelayID: "relay-1", ServerID: "gpu-1",
		DeploymentID: "echo", OwnerID: "member:alice", StartedAt: monday.Add(59 * time.Minute), EndedAt: monday.Add(time.Hour),
		Requests: 4, PriceUSD: "0.0005", PriceUnit: "request", ValueUSD: "0.002"}
	if !reflect.DeepEqual(week[0], first) {
		t.Fatalf("the first record of the week:\n got %+v\nwant %+v", week[0], first)
	}
	bob := types.Usage{Seq: 602, RecordID: "relay-1:s-1", Kind: "session", RelayID: "relay-1", ServerID: "gpu-2",
		DeploymentID: "live", OwnerID: "member:bob", SessionID: "s-1", StartedAt: nextMonday.Add(-time.Hour), EndedAt: nextMonday,
		DurationMs: 3_600_000, PriceUSD: "1.5", PriceUnit: "hour", ValueUSD: "1.5"}
	if next := booked(nextMonday); len(next) != 1 || !reflect.DeepEqual(next[0], bob) {
		t.Fatalf("the next week:\n got %+v\nwant [%+v]", next, bob)
	}

	// What the operator reads for each week: 300 × $0.002 for Alice and
	// 300 × $0.001 for the operator's own server, then Bob's $1.50.
	windows, err := ledgerservice.Windows(ctx, ledger, monday, nextMonday.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	want := []types.WindowSummary{
		{Window: types.WindowOf(monday), RedeemedWei: "0", UsageUSD: "0.9",
			Owners: []types.OwnerUsage{{OwnerID: "member:alice", ValueUSD: "0.6"}, {OwnerID: "operator", ValueUSD: "0.3"}}},
		{Window: types.WindowOf(nextMonday), RedeemedWei: "0", UsageUSD: "1.5",
			Owners: []types.OwnerUsage{{OwnerID: "member:bob", ValueUSD: "1.5"}}},
	}
	if !reflect.DeepEqual(windows, want) {
		t.Fatalf("the windows:\n got %+v\nwant %+v", windows, want)
	}
}
