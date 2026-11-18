package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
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

// AgentImageHeader is where an agent's answer says what image it runs.
const AgentImageHeader = "Fleet-Agent-Image"

// SendDesiredState hands server's agent state, and returns the image the
// agent says it runs, and the agent's refusal, if it refuses the state.
func (StateSender) SendDesiredState(ctx context.Context, link service.Link, server string, state desired.Signed) (string, error) {
	body, err := json.Marshal(contracts.DesiredState{ServerID: state.ServerID, IssuedAt: state.IssuedAt,
		Generation: state.Generation, Compose: state.Compose, Signature: state.Signature})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, "http://"+server+"/fleet/desired-state", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Transport: &http.Transport{
		DialContext:       func(ctx context.Context, _, _ string) (net.Conn, error) { return link.Open(ctx) },
		DisableKeepAlives: true,
	}}
	resp, err := client.Do(req)
	if err != nil {
		return "", unwrap(err)
	}
	defer resp.Body.Close()
	// Fleet control takes an image only as its contract has one: no spaces,
	// and no longer than a reference is.
	image := resp.Header.Get(AgentImageHeader)
	if len(image) > 500 || strings.ContainsAny(image, " \t") {
		image = ""
	}
	if resp.StatusCode == http.StatusNoContent {
		return image, nil
	}
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var e contracts.Error
	if json.Unmarshal(answer, &e) == nil && e.Error != "" {
		return image, fmt.Errorf("the agent refused (%d): %s", resp.StatusCode, e.Error)
	}
	return image, fmt.Errorf("the agent answered %d", resp.StatusCode)
}
