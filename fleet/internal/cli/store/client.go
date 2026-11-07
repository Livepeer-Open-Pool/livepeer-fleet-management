// Package store is the fleet CLI's way to fleet control: the Control API,
// as contracts/openapi/control-api.yaml describes it, with the operator's
// token.
package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// Client calls the Control API.
type Client struct {
	base  string
	token string
	http  *http.Client
}

// APIError is fleet control's refusal: its status and its reason.
type APIError struct {
	Status int
	Reason string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("fleet control refused (%d): %s", e.Status, e.Reason)
}

// NewClient returns a client for the Control API at baseURL.
func NewClient(baseURL, token string, client *http.Client) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("the Control API's address %q must be an absolute http or https URL", baseURL)
	}
	if client == nil {
		client = &http.Client{Timeout: time.Minute}
	}
	return &Client{base: u.String(), token: token, http: client}, nil
}

// Do sends a request with body as JSON, if any, and decodes a successful
// answer into out, if any, with its contract. A refusal is an *APIError.
func (c *Client) Do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		var e contracts.Error
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			return &APIError{Status: resp.StatusCode, Reason: e.Error}
		}
		return &APIError{Status: resp.StatusCode, Reason: http.StatusText(resp.StatusCode)}
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("fleet control's answer breaks its contract: %w", err)
	}
	return nil
}
