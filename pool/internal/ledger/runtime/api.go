package runtime

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

// bodyLimit bounds a request's body: a report of a thousand redemptions is
// well under it.
const bodyLimit = 4 << 20

// API is the pool's API (contracts/openapi/pool-api.yaml): the redemption
// reader delivers to it, and the operator reads windows and batches from it,
// each with a token of its own that opens nothing else.
type API struct {
	Ledger              service.Ledger
	ReaderTokenSHA256   string    // the reader's token, kept only as its SHA-256
	OperatorTokenSHA256 string    // the operator's
	CountsFrom          time.Time // the first day the pool counts
	Now                 func() time.Time
	Log                 *slog.Logger
}

// Handler serves the pool's API.
func (a API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /v1/redemptions", a.redemptions)
	mux.HandleFunc("GET /v1/windows", a.windows)
	mux.HandleFunc("GET /v1/windows/{start}/batch", a.batch)
	return mux
}

// windows answers every window with what is booked in it.
func (a API) windows(w http.ResponseWriter, r *http.Request) {
	if !holds(r, a.OperatorTokenSHA256) {
		fail(w, http.StatusUnauthorized, "the operator's token is missing or wrong")
		return
	}
	all, err := service.Windows(r.Context(), a.Ledger, a.CountsFrom, a.Now())
	if err != nil {
		a.failed(w, err)
		return
	}
	out := contracts.WindowList{Windows: make([]contracts.Window, 0, len(all))}
	for _, s := range all {
		cw := contracts.Window{Start: s.Window.Start.Format(time.RFC3339), End: s.Window.End.Format(time.RFC3339), State: "open",
			RedeemedWei: s.RedeemedWei, UsageUSD: s.UsageUSD, Owners: make([]contracts.OwnerUsage, 0, len(s.Owners))}
		if !s.ClosedAt.IsZero() {
			cw.State, cw.ClosedAt = "closed", s.ClosedAt.Format(time.RFC3339Nano)
		}
		for _, o := range s.Owners {
			cw.Owners = append(cw.Owners, contracts.OwnerUsage{OwnerID: o.OwnerID, UsageUSD: o.ValueUSD})
		}
		out.Windows = append(out.Windows, cw)
	}
	reply(w, out)
}

// batch answers what a closed window pays.
func (a API) batch(w http.ResponseWriter, r *http.Request) {
	if !holds(r, a.OperatorTokenSHA256) {
		fail(w, http.StatusUnauthorized, "the operator's token is missing or wrong")
		return
	}
	start, err := time.Parse("2006-01-02", r.PathValue("start"))
	if err != nil {
		fail(w, http.StatusBadRequest, "start must be a window's first day, a Monday, as 2026-11-02")
		return
	}
	b, closedAt, err := service.Batch(r.Context(), a.Ledger, start)
	switch {
	case errors.Is(err, service.ErrNotAWindow):
		fail(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, store.ErrNotClosed):
		fail(w, http.StatusNotFound, err.Error())
		return
	case err != nil:
		a.failed(w, err)
		return
	}
	out := contracts.Batch{WindowStart: start.Format(time.RFC3339), ClosedAt: closedAt.Format(time.RFC3339Nano), PotWei: b.PotWei,
		CarriedInWei: b.CarriedInWei, Commission: b.Commission, CommissionWei: b.CommissionWei, PayableWei: b.PayableWei,
		UsageUSD: b.UsageUSD, RemainderWei: b.RemainderWei, CarriedOutWei: b.CarriedOutWei, Lines: make([]contracts.BatchLine, 0, len(b.Lines))}
	for _, l := range b.Lines {
		out.Lines = append(out.Lines, contracts.BatchLine{OwnerID: l.OwnerID, UsageUSD: l.UsageUSD, PaymentWei: l.PaymentWei, Paid: l.Paid})
	}
	reply(w, out)
}

// failed answers an error the caller cannot act on, and logs it.
func (a API) failed(w http.ResponseWriter, err error) {
	a.Log.Error("a request failed", "event", "request_failed", "error", err.Error())
	fail(w, http.StatusInternalServerError, "the pool could not answer; see its log")
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// redemptions books what the reader delivers, each once.
func (a API) redemptions(w http.ResponseWriter, r *http.Request) {
	if !holds(r, a.ReaderTokenSHA256) {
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

// holds says whether r carries the token whose SHA-256 is want.
func holds(r *http.Request, want string) bool {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" || want == "" {
		return false
	}
	sum := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(want)) == 1
}

func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(contracts.Error{Error: message})
}
