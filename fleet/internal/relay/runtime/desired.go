package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
)

// sendTimeout bounds handing an agent its state.
const sendTimeout = 10 * time.Second

// StateSender hands an agent its desired state over its tunnel, as a PUT of
// /fleet/desired-state, which the agent serves beside its apps.
type StateSender struct{}

// SendDesiredState hands server's agent state, and returns the agent's
// refusal, if it refuses it.
func (StateSender) SendDesiredState(ctx context.Context, link service.Link, server string, state desired.Signed) error {
	body, err := json.Marshal(contracts.DesiredState{ServerID: state.ServerID, IssuedAt: state.IssuedAt,
		Generation: state.Generation, Compose: state.Compose, Signature: state.Signature})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, "http://"+server+"/fleet/desired-state", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Transport: &http.Transport{
		DialContext:       func(ctx context.Context, _, _ string) (net.Conn, error) { return link.Open(ctx) },
		DisableKeepAlives: true,
	}}
	resp, err := client.Do(req)
	if err != nil {
		return unwrap(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return nil
	}
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var e contracts.Error
	if json.Unmarshal(answer, &e) == nil && e.Error != "" {
		return fmt.Errorf("the agent refused (%d): %s", resp.StatusCode, e.Error)
	}
	return fmt.Errorf("the agent answered %d", resp.StatusCode)
}
