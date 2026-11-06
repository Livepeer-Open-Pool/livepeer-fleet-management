// Package types is livepeer/node's language, as relays speak it: the runner
// heartbeat and the session events the node publishes on a runner's o2r
// channel. Field names follow the node's JSON exactly
// (docs/references/livepeer-node/http-api.md).
package types

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Kinds of session event.
const (
	Reserved = "reserved"
	Released = "released"
)

// SessionEvent is one event from a runner's o2r channel.
type SessionEvent struct {
	Kind    string
	AppID   string
	Session string
	Token   string // set on reserved events
	At      time.Time
}

type wireEvent struct {
	Event     string `json:"event"`
	AppID     string `json:"app_id"`
	Session   string `json:"session"`
	Token     string `json:"session_token"`
	Timestamp string `json:"timestamp"`
	Keep      string `json:"keep"`
}

// ParseSessionEvent reads one o2r segment. ok is false for the node's
// keepalive, which carries no event. Kinds other than reserved and released
// are returned as they are, so a newer node does not break a relay.
func ParseSessionEvent(data []byte) (event SessionEvent, ok bool, err error) {
	var w wireEvent
	if err := json.Unmarshal(data, &w); err != nil {
		return SessionEvent{}, false, fmt.Errorf("o2r segment is not a JSON object: %w", err)
	}
	if w.Keep != "" && w.Event == "" {
		return SessionEvent{}, false, nil
	}
	if w.AppID == "" || w.Session == "" {
		return SessionEvent{}, false, errors.New("o2r event lacks app_id or session")
	}
	at, err := time.Parse(time.RFC3339Nano, w.Timestamp)
	if err != nil {
		return SessionEvent{}, false, fmt.Errorf("o2r event has timestamp %q, not RFC 3339", w.Timestamp)
	}
	return SessionEvent{Kind: w.Event, AppID: w.AppID, Session: w.Session, Token: w.Token, At: at}, true, nil
}

// PriceInfo is a price as the node takes it: Price in Currency per Unit,
// where Unit is "hour" or "fixed" (per request).
type PriceInfo struct {
	Price    json.Number `json:"price"`
	Currency string      `json:"currency"`
	Unit     string      `json:"unit"`
}

// App is one app registration in a heartbeat.
type App struct {
	ID         string    `json:"id"`
	App        string    `json:"app"`
	Version    string    `json:"version"`
	RunnerURL  string    `json:"runner_url"`
	Mode       string    `json:"mode"`
	Capacity   int       `json:"capacity"`
	PriceInfo  PriceInfo `json:"price_info"`
	Status     string    `json:"status"`
	Metadata   string    `json:"metadata,omitempty"`
	SessionIDs []string  `json:"session_ids"`
}

// HeartbeatRequest registers or refreshes a runner and its full set of apps.
type HeartbeatRequest struct {
	RunnerID string `json:"runner_id"`
	Version  string `json:"version"`
	Apps     []App  `json:"apps"`
}

// Channel is a trickle channel the node hands a runner.
type Channel struct {
	Name        string `json:"name"`
	ChannelName string `json:"channel_name"`
	URL         string `json:"url"`
}

// AppStatus is the node's answer about one app registration.
type AppStatus struct {
	ID         string   `json:"id"`
	Status     string   `json:"status"`
	SessionIDs []string `json:"session_ids"`
}

// HeartbeatResponse is the node's answer to a heartbeat.
type HeartbeatResponse struct {
	RunnerID          string      `json:"runner_id"`
	HeartbeatInterval string      `json:"heartbeat_interval"`
	HeartbeatTTL      string      `json:"heartbeat_ttl"`
	HeartbeatSecret   string      `json:"heartbeat_secret"`
	Apps              []AppStatus `json:"apps"`
	O2R               *Channel    `json:"o2r"`
}

// Refusal is a non-success answer from the node, with its reason. A 401 means
// the credential is no longer the runner's: register again.
type Refusal struct {
	Status  int
	Message string
}

func (r *Refusal) Error() string { return fmt.Sprintf("node refused (%d): %s", r.Status, r.Message) }
