// Package runtime connects the ledger to fleet control, through its Control
// API, and keeps it caught up.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

// pageSize is how many entries the ledger asks for at a time.
const pageSize = 500

// Control is fleet control's Control API, called with the operator's token.
type Control struct {
	API   string // such as https://fleet.example.com
	Token string
	HTTP  *http.Client
}

// Page reads the entries of the usage log after a number: GET /v1/usage,
// each answer decoded with its contract.
func (c Control) Page(ctx context.Context, after int64) ([]types.Usage, int64, error) {
	q := url.Values{"after": {strconv.FormatInt(after, 10)}, "limit": {strconv.Itoa(pageSize)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.API, "/")+"/v1/usage?"+q.Encode(), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("fleet control's usage log: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return nil, 0, fmt.Errorf("fleet control's usage log: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		var refusal contracts.Error
		if json.Unmarshal(body, &refusal) == nil {
			return nil, 0, fmt.Errorf("fleet control's usage log: %d: %s", res.StatusCode, refusal.Error)
		}
		return nil, 0, fmt.Errorf("fleet control's usage log: %d", res.StatusCode)
	}
	var page contracts.UsageFeedPage
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, 0, fmt.Errorf("fleet control's usage log: %w", err)
	}
	out := make([]types.Usage, 0, len(page.Entries))
	for _, e := range page.Entries {
		u, err := fromContract(e)
		if err != nil {
			return nil, 0, fmt.Errorf("fleet control's usage log, entry %d: %w", e.Seq, err)
		}
		out = append(out, u)
	}
	return out, page.NextAfter, nil
}

func fromContract(e contracts.UsageFeedEntry) (types.Usage, error) {
	r := e.Record
	started, err := time.Parse(time.RFC3339Nano, r.StartedAt)
	if err != nil {
		return types.Usage{}, err
	}
	ended, err := time.Parse(time.RFC3339Nano, r.EndedAt)
	if err != nil {
		return types.Usage{}, err
	}
	return types.Usage{Seq: e.Seq, RecordID: r.RecordID, Kind: r.Kind, RelayID: r.RelayID, ServerID: r.ServerID,
		DeploymentID: r.DeploymentID, OwnerID: r.OwnerID, SessionID: r.SessionID, StartedAt: started.UTC(), EndedAt: ended.UTC(),
		DurationMs: r.DurationMs, Requests: r.Requests, PriceUSD: r.PriceUSD, PriceUnit: r.PriceUnit, ValueUSD: r.ValueUSD}, nil
}
