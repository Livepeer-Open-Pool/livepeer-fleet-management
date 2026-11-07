package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/types"
)

// Pool is the pool service's API, called with the reader's token.
type Pool struct {
	API    string // such as http://pool.internal:8090
	Token  string
	NodeID string // names the node whose database the reader reads
	HTTP   *http.Client
}

// Deliver sends redemptions to the pool's ledger: POST /v1/redemptions. The
// pool keeps one per ticket, so sending one again is harmless.
func (p Pool) Deliver(ctx context.Context, rs []types.Redemption) error {
	valid, _ := AsContracts(p.NodeID, rs)
	report := contracts.RedemptionReport{Redemptions: valid}
	body, err := json.Marshal(report)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(p.API, "/")+"/v1/redemptions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := p.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("the pool's ledger: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNoContent || res.StatusCode == http.StatusOK {
		return nil
	}
	answer, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	var refusal contracts.Error
	if json.Unmarshal(answer, &refusal) == nil {
		return fmt.Errorf("the pool's ledger: %d: %s", res.StatusCode, refusal.Error)
	}
	return fmt.Errorf("the pool's ledger: %d", res.StatusCode)
}

// Refuses says why the contract refuses r, or nil.
func (p Pool) Refuses(r types.Redemption) error {
	_, refused := AsContracts(p.NodeID, []types.Redemption{r})
	if len(refused) > 0 {
		return refused[0]
	}
	return nil
}

// AsContracts turns redemptions into their contract, read by node nodeID,
// setting aside, with the reason, each one the contract refuses.
func AsContracts(nodeID string, rs []types.Redemption) ([]contracts.Redemption, []error) {
	valid := make([]contracts.Redemption, 0, len(rs))
	var refused []error
	for _, r := range rs {
		c := contracts.Redemption{TicketID: r.Sig, NodeID: nodeID, FaceValueWei: r.FaceValueWei.String(), Sender: r.Sender,
			Recipient: r.Recipient, TxHash: r.TxHash, SettledAt: r.SettledAt.UTC().Format(time.RFC3339Nano)}
		if err := c.Validate(); err != nil {
			refused = append(refused, fmt.Errorf("ticket %s: %w", r.Sig, err))
			continue
		}
		valid = append(valid, c)
	}
	return valid, refused
}
