package runtime

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

// bodyLimit bounds a request's body: a report of a thousand redemptions is
// well under it.
const bodyLimit = 4 << 20

// API is the pool's API (contracts/openapi/pool-api.yaml). So far the
// redemption reader delivers to it.
type API struct {
	Ledger            service.Ledger
	ReaderTokenSHA256 string    // the reader's token, kept only as its SHA-256
	CountsFrom        time.Time // the first day the pool counts
	Log               *slog.Logger
}

// Handler serves the pool's API.
func (a API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /v1/redemptions", a.redemptions)
	return mux
}

// redemptions books what the reader delivers, each once.
func (a API) redemptions(w http.ResponseWriter, r *http.Request) {
	if !a.reader(r) {
		fail(w, http.StatusUnauthorized, "the reader token is missing or wrong")
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, bodyLimit))
	var report contracts.RedemptionReport
	if err == nil {
		err = json.Unmarshal(data, &report)
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "the body does not hold: "+err.Error())
		return
	}
	rs := make([]types.Redemption, 0, len(report.Redemptions))
	for _, c := range report.Redemptions {
		settled, err := time.Parse(time.RFC3339Nano, c.SettledAt)
		if err != nil {
			fail(w, http.StatusBadRequest, "the body does not hold: settled_at: "+err.Error())
			return
		}
		rs = append(rs, types.Redemption{TicketID: c.TicketID, NodeID: c.NodeID, FaceValueWei: c.FaceValueWei, Sender: c.Sender,
			Recipient: c.Recipient, TxHash: c.TxHash, SettledAt: settled.UTC()})
	}
	added, ignored, err := service.TakeRedemptions(r.Context(), a.Ledger, rs, a.CountsFrom)
	if err != nil {
		a.Log.Error("could not book redemptions", "event", "request_failed", "error", err.Error())
		fail(w, http.StatusInternalServerError, "the pool could not book them; see its log")
		return
	}
	if added > 0 || ignored > 0 {
		a.Log.Info("redemptions booked", "event", "redemptions_booked", "redemptions", added, "before_counts_from", ignored)
	}
	w.WriteHeader(http.StatusNoContent)
}

// reader says whether r carries the reader's token.
func (a API) reader(r *http.Request) bool {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		return false
	}
	sum := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(a.ReaderTokenSHA256)) == 1
}

func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(contracts.Error{Error: message})
}
