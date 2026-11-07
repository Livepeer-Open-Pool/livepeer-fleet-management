package runtime_test

import (
	"context"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/types"
)

func settled(b byte, wei int64) types.Redemption {
	return types.Redemption{Sig: "0x" + strings.Repeat(string("0123456789abcdef"[b%16])+"a", 65), FaceValueWei: big.NewInt(wei),
		Sender: "0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed", Recipient: "0xfB6916095ca1df60bB79Ce92cE3Ea74c37c5d359",
		TxHash: "0x" + strings.Repeat("cd", 32), SettledAt: time.Date(2026, 11, 7, 10, 0, int(b), 5, time.UTC)}
}

func TestDeliversRedemptionsToThePoolAsTheReader(t *testing.T) {
	var got contracts.RedemptionReport
	var auth, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, path = r.Header.Get("Authorization"), r.Method+" "+r.URL.Path
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("not a redemption report: %v: %s", err, body)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	p := runtime.Pool{API: srv.URL + "/", Token: "reader-token", NodeID: "us-east-1", HTTP: srv.Client()}
	if err := p.Deliver(context.Background(), []types.Redemption{settled(1, 400_000_000_000)}); err != nil {
		t.Fatal(err)
	}
	if path != "POST /v1/redemptions" || auth != "Bearer reader-token" || len(got.Redemptions) != 1 {
		t.Fatalf("got %s with %q: %+v", path, auth, got)
	}
	r := got.Redemptions[0]
	if r.TicketID != settled(1, 0).Sig || r.NodeID != "us-east-1" || r.FaceValueWei != "400000000000" ||
		r.TxHash != "0x"+strings.Repeat("cd", 32) || r.SettledAt != "2026-11-07T10:00:01.000000005Z" {
		t.Fatalf("got %+v", r)
	}
}

func TestSaysWhyThePoolRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"the reader token is missing or wrong"}`)
	}))
	defer srv.Close()
	p := runtime.Pool{API: srv.URL, Token: "wrong", NodeID: "us-east-1", HTTP: srv.Client()}
	if err := p.Deliver(context.Background(), []types.Redemption{settled(1, 1)}); err == nil ||
		!strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "reader token is missing") {
		t.Fatalf("got %v", err)
	}
}

func TestAsContractsSetsAsideWhatTheContractRefuses(t *testing.T) {
	short := settled(2, 1)
	short.Sig = "0x01ab" // not a 65-byte signature
	valid, refused := runtime.AsContracts("us-east-1", []types.Redemption{settled(1, 1), short, settled(3, 1)})
	if len(valid) != 2 || valid[0].TicketID != settled(1, 1).Sig || valid[1].TicketID != settled(3, 1).Sig {
		t.Fatalf("valid: %+v", valid)
	}
	if len(refused) != 1 || !strings.Contains(refused[0].Error(), "0x01ab") {
		t.Fatalf("refused: %v", refused)
	}
}
