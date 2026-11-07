package runtime_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	ledgertypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	peopletypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/public/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/public/service"
)

const controlToken = "the-pools-control-token"

// fleetControl answers the deployments and servers in the contract
// examples, to the pool's token only, or nothing at all when it is down.
func fleetControl(t *testing.T, down bool) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+controlToken {
			http.Error(w, "who are you", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/deployments":
			_, _ = io.WriteString(w, `{"deployments":[`+example(t, "deployment")+`]}`)
		case "/v1/servers":
			_, _ = io.WriteString(w, example(t, "server-list"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func example(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("../../../../contracts/examples/valid/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func api(t *testing.T, fleetDown bool) http.Handler {
	t.Helper()
	monday := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	week := ledgertypes.WindowOf(monday)
	public := &service.Public{
		Region: "us-east", RegionName: "US East", CountsFrom: monday,
		Settings: func(context.Context) (string, bool, error) { return "0.15", true, nil },
		Terms: func(context.Context) ([]peopletypes.Terms, error) {
			return []peopletypes.Terms{{Scope: peopletypes.Global, Version: 1}}, nil
		},
		Members: func(context.Context) ([]peopletypes.Member, error) {
			return []peopletypes.Member{{ID: "5b0e7d2a91c4", Address: "0x8ba1f109551bD432803012645Ac136ddd64DBA72", DisplayName: "Alice",
				Status: peopletypes.Active}}, nil
		},
		Weeks: func(context.Context) ([]ledgertypes.WindowSummary, error) {
			return []ledgertypes.WindowSummary{{Window: week, ClosedAt: week.End}}, nil
		},
		Batch: func(context.Context, ledgertypes.Window) (ledgertypes.Batch, error) {
			return ledgertypes.Batch{Lines: []ledgertypes.Line{{OwnerID: "member:5b0e7d2a91c4", UsageUSD: "2", PaymentWei: "42500000000000000", Paid: true}}}, nil
		},
		Fleet: runtime.Fleet{API: fleetControl(t, fleetDown), Token: controlToken, HTTP: http.DefaultClient},
	}
	mux := http.NewServeMux()
	runtime.API{Public: public, Log: slog.New(slog.DiscardHandler)}.Register(mux)
	return mux
}

// get asks without any session, as anyone would, and decodes the answer
// with its contract when it is 200.
func get(t *testing.T, h http.Handler, path string, out any) int {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code == http.StatusOK && out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s: %v: %s", path, err, rec.Body.String())
		}
	}
	return rec.Code
}

func TestAnyoneReadsTheRegionsTermsOfPayout(t *testing.T) {
	var pool contracts.PublicPool
	if code := get(t, api(t, false), "/v1/public/pool", &pool); code != http.StatusOK {
		t.Fatalf("got %d", code)
	}
	want := contracts.PublicPool{Region: "us-east", RegionName: "US East", Commission: "0.15", BatchesNeedApproval: true, CountsFrom: "2026-11-02",
		Applying: true, Members: 1}
	if pool != want {
		t.Fatalf("got %+v, want %+v", pool, want)
	}
}

func TestAnyoneReadsTheDeploymentsWithTheirPricesButNotTheirImages(t *testing.T) {
	rec := httptest.NewRecorder()
	api(t, false).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/public/deployments", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "ghcr.io") || strings.Contains(rec.Body.String(), "image") {
		t.Fatalf("the answer shows an image: %s", rec.Body.String())
	}
	var list contracts.PublicDeploymentList
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	// The example server runs chat-qwen in rotation.
	want := []contracts.PublicDeployment{{ID: "chat-qwen", Capability: "chat", Mode: "single-shot", GPUs: "1", PriceUSD: "0.002", PriceUnit: "request",
		Servers: 1}}
	if !reflect.DeepEqual(list.Deployments, want) {
		t.Fatalf("got %+v, want %+v", list.Deployments, want)
	}
}

func TestTheDeploymentsAnswer503WhenFleetControlDoesNot(t *testing.T) {
	if code := get(t, api(t, true), "/v1/public/deployments", nil); code != http.StatusServiceUnavailable {
		t.Fatalf("got %d, want 503", code)
	}
}

func TestAnyoneReadsTheLeaderboardForLastWeekOrAllTime(t *testing.T) {
	h := api(t, false)
	alice := contracts.Leader{DisplayName: "Alice", Address: "0x8ba1f109551bD432803012645Ac136ddd64DBA72", EarnedWei: "42500000000000000",
		UsageUSD: "2", Weeks: 1}
	var board contracts.Leaderboard
	if code := get(t, h, "/v1/public/leaderboard", &board); code != http.StatusOK {
		t.Fatalf("got %d", code)
	}
	if want := (contracts.Leaderboard{Period: "last_week", WeekStart: "2026-11-02", Leaders: []contracts.Leader{alice}}); !reflect.DeepEqual(board, want) {
		t.Fatalf("got %+v, want %+v", board, want)
	}
	if code := get(t, h, "/v1/public/leaderboard?period=all", &board); code != http.StatusOK {
		t.Fatalf("got %d", code)
	}
	if want := (contracts.Leaderboard{Period: "all", WeekStart: "", Leaders: []contracts.Leader{alice}}); !reflect.DeepEqual(board, want) {
		t.Fatalf("got %+v, want %+v", board, want)
	}
	if code := get(t, h, "/v1/public/leaderboard?period=yesterday", nil); code != http.StatusBadRequest {
		t.Fatalf("an unknown period: got %d, want 400", code)
	}
}
