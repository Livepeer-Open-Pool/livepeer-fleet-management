// Package store is how a relay reaches livepeer/node: the runner heartbeat,
// unregistering, and the o2r channel of session events.
package store

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
)

// ErrChannelGone means the node no longer has the o2r channel; heartbeat again
// for a new one.
var ErrChannelGone = errors.New("node: the o2r channel is gone")

// statusSegmentMissing is trickle's answer for a segment the channel no
// longer holds. Its Lp-Trickle-Latest header is the number of the segment
// yet to be written, one past the newest.
const statusSegmentMissing = 470

// segmentsHeld is how many published segments the node's channel holds: of
// the five it retains, one is the segment being written.
const segmentsHeld = 4

// callTimeout bounds every call except the long poll for the next event.
const callTimeout = 10 * time.Second

// Client talks to one node.
type Client struct {
	base *url.URL
	http *http.Client
}

// New returns a client for the node at baseURL.
// idleToNode is how many idle connections to the node a relay keeps: at
// least as many as it calls the node at once, so a burst of calls reuses
// connections rather than closing each one, which holds a port for minutes.
const idleToNode = 64

// HTTPClient is the client a relay calls the node with. It trusts rootCAs
// too, for the node's public address, which names the o2r channel.
func HTTPClient(rootCAs *x509.CertPool) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: rootCAs}
	transport.MaxIdleConnsPerHost = idleToNode
	return &http.Client{Transport: transport}
}

func New(baseURL string, httpClient *http.Client) (*Client, error) {
	base, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, fmt.Errorf("node URL %q must be an absolute http or https URL", baseURL)
	}
	return &Client{base: base, http: httpClient}, nil
}

// Heartbeat registers or refreshes the runner and its apps. The credential is
// the bootstrap secret for a first registration, and the runner's own secret
// after that.
func (c *Client) Heartbeat(ctx context.Context, credential string, req types.HeartbeatRequest) (types.HeartbeatResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return types.HeartbeatResponse{}, err
	}
	var resp types.HeartbeatResponse
	err = c.call(ctx, http.MethodPost, "/runners/heartbeat", authorized(credential), body, &resp)
	return resp, err
}

// Unregister removes the runner and its apps from the node.
func (c *Client) Unregister(ctx context.Context, runnerID, credential string) error {
	return c.call(ctx, http.MethodPost, "/runners/"+url.PathEscape(runnerID)+"/unregister", authorized(credential), nil, nil)
}

// StopSession releases a session on the node, as its runner, with the
// session's own token: the node revokes it and the customer stops paying.
func (c *Client) StopSession(ctx context.Context, appID, sessionID, token string) error {
	path := "/runner/" + url.PathEscape(appID) + "/session/" + url.PathEscape(sessionID) + "/stop"
	return c.call(ctx, http.MethodPost, path, http.Header{"Livepeer-Session-Token": {token}}, nil, nil)
}

func authorized(credential string) http.Header { return http.Header{"Authorization": {credential}} }

func (c *Client) call(ctx context.Context, method, path string, header http.Header, body []byte, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.base.String()+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	for name, values := range header {
		req.Header[name] = values
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return refusal(resp.StatusCode, data)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("node answered %s %s with something other than its JSON: %w", method, path, err)
	}
	return nil
}

func refusal(status int, body []byte) *types.Refusal {
	var answer struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &answer) != nil || answer.Error == "" {
		answer.Error = strings.TrimSpace(string(body))
	}
	return &types.Refusal{Status: status, Message: answer.Error}
}

// Subscribe reads the o2r channel at channelURL and calls handle with each
// session event, in order, until ctx ends or the channel is gone. A segment
// that is not a valid event is skipped. After falling behind, it resumes at
// the oldest segment the node still holds, so it loses only the events the
// node has dropped.
func (c *Client) Subscribe(ctx context.Context, channelURL string, handle func(types.SessionEvent)) error {
	seq, err := c.next(ctx, channelURL)
	if err != nil {
		return err
	}
	for {
		data, status, latest, err := c.segment(ctx, channelURL, seq)
		switch {
		case err != nil:
			return err
		case status == http.StatusOK:
			if event, ok, err := types.ParseSessionEvent(data); err == nil && ok {
				handle(event)
			}
			seq++
		case status == statusSegmentMissing && latest >= 0:
			seq = resume(seq, latest)
		case status == statusSegmentMissing:
			if seq, err = c.next(ctx, channelURL); err != nil {
				return err
			}
		case status == http.StatusNotFound:
			return ErrChannelGone
		default:
			return refusal(status, data)
		}
	}
}

// resume is the segment to read after the channel answered that it no longer
// holds seq, with latest the segment yet to be written: the oldest it may
// still hold, or the one after seq when that was no longer held either.
func resume(seq, latest int) int {
	return min(max(seq+1, latest-segmentsHeld), latest)
}

// next asks the channel for the number of the next segment to be published.
func (c *Client) next(ctx context.Context, channelURL string) (int, error) {
	data, status, _, err := c.segment(ctx, channelURL, -2) // -2 stands for /next here
	if err != nil {
		return 0, err
	}
	switch status {
	case http.StatusOK:
		seq, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil {
			return 0, fmt.Errorf("o2r channel answered /next with %q, not a number", data)
		}
		return seq, nil
	case http.StatusNotFound:
		return 0, ErrChannelGone
	default:
		return 0, refusal(status, data)
	}
}

// segment fetches one segment, waiting until it is published. It returns the
// body, the status and, when given, the Lp-Trickle-Latest header (else -1).
func (c *Client) segment(ctx context.Context, channelURL string, seq int) ([]byte, int, int, error) {
	target := channelURL + "/next"
	if seq != -2 {
		target = channelURL + "/" + strconv.Itoa(seq)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, 0, -1, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, -1, ctx.Err()
		}
		return nil, 0, -1, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, 0, -1, err
	}
	latest := -1
	if v, err := strconv.Atoi(resp.Header.Get("Lp-Trickle-Latest")); err == nil {
		latest = v
	}
	return data, resp.StatusCode, latest, nil
}
