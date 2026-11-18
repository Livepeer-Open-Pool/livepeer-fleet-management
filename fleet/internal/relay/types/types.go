// Package types holds the relay's values: the deployments it registers with
// the node and serves.
package types

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"time"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// Modes a deployment runs in, as the node names them.
const (
	SingleShot = "single-shot"
	Persistent = "persistent"
)

// Units a price is charged per.
const (
	PerHour    = "hour"
	PerRequest = "request"
)

var (
	routeID    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	decimalUSD = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]{1,18})?$`)
	sha256Hex  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	appPath    = regexp.MustCompile(`^(/[A-Za-z0-9_-][A-Za-z0-9._-]*)+$`) // no "..", query or scheme
)

// Deployment is a capability the relay offers the node, served by the servers
// connected to the relay, over their tunnels.
type Deployment struct {
	ID         string `json:"id"`
	Capability string `json:"capability"` // the node's App: what the deployment does
	Mode       string `json:"mode"`
	Capacity   int    `json:"capacity"`
	PriceUSD   string `json:"price_usd"`   // a decimal string, never a float
	PriceUnit  string `json:"price_unit"`  // hour or request
	Metadata   string `json:"metadata"`    // the live runner standard's envelope, passed through
	EventsPath string `json:"events_path"` // where on its app the session events go; empty sends none
	// Test is what the relay sends each server of the deployment to see
	// that it serves it; a test that is not Defined asks nothing.
	Test apptest.Test `json:"-"`
}

// Validate reports the first way d cannot be registered.
func (d Deployment) Validate() error {
	switch {
	case !routeID.MatchString(d.ID):
		return fmt.Errorf("deployment id %q must be lower-case letters, digits, '-' or '_'", d.ID)
	case d.Capability == "":
		return fmt.Errorf("deployment %s has no capability", d.ID)
	case d.Mode != SingleShot && d.Mode != Persistent:
		return fmt.Errorf("deployment %s has mode %q; use single-shot or persistent", d.ID, d.Mode)
	case d.Capacity < 1 || d.Capacity > 10000:
		return fmt.Errorf("deployment %s has capacity %d; the node takes 1 to 10000", d.ID, d.Capacity)
	case !decimalUSD.MatchString(d.PriceUSD):
		return fmt.Errorf("deployment %s has price_usd %q; write a decimal such as 0.50", d.ID, d.PriceUSD)
	case d.PriceUnit != PerHour && d.PriceUnit != PerRequest:
		return fmt.Errorf("deployment %s has price_unit %q; use hour or request", d.ID, d.PriceUnit)
	case d.EventsPath != "" && !appPath.MatchString(d.EventsPath):
		return fmt.Errorf("deployment %s has events_path %q; give a path on its app, such as /v1/live/events", d.ID, d.EventsPath)
	}
	return nil
}

// AbsoluteHTTP reports whether raw is an absolute http or https URL.
func AbsoluteHTTP(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// AppID is the deployment's registration id on the node: unique across relays,
// and the same after every restart, so discovery URLs stay put.
func (d Deployment) AppID(relayID string) string { return relayID + "-" + d.ID }

// Server is a GPU server allowed to open a tunnel to this relay.
type Server struct {
	ID               string   `json:"id"`
	OwnerID          string   `json:"owner_id"`          // whose server it is; usage records carry it
	CredentialSHA256 string   `json:"credential_sha256"` // hex; the credential itself is never stored
	Deployments      []string `json:"deployments"`       // the deployments it serves
	InRotation       []string `json:"in_rotation"`       // those it takes new sessions for
	// Capacities is the most sessions each of its instances takes: its cap
	// in fleet control, or its deployment's capacity. An instance missing
	// from it takes its deployment's.
	Capacities map[string]int `json:"capacities"`
	// DesiredState is what it runs, as fleet control signed it for it; the
	// relay hands it to the server's agent, which verifies it.
	DesiredState desired.Signed `json:"-"`
}

// Validate reports the first way s cannot serve.
func (s Server) Validate() error {
	switch {
	case !routeID.MatchString(s.ID):
		return fmt.Errorf("server id %q must be lower-case letters, digits, '-' or '_'", s.ID)
	case !sha256Hex.MatchString(s.CredentialSHA256):
		return fmt.Errorf("server %s has credential_sha256 %q; give the credential's SHA-256 as 64 lower-case hex digits", s.ID, s.CredentialSHA256)
	}
	for _, d := range s.InRotation {
		if !slices.Contains(s.Deployments, d) {
			return fmt.Errorf("server %s is in rotation for %s, which it is not assigned", s.ID, d)
		}
	}
	return nil
}

// Owner is whose server it is: OwnerID, or the operator when fleet control
// named no one.
func (s Server) Owner() string {
	if s.OwnerID == "" {
		return "operator"
	}
	return s.OwnerID
}

// Accepts reports whether credential is this server's, in constant time.
func (s Server) Accepts(credential string) bool {
	return credential != "" && subtle.ConstantTimeCompare([]byte(HashCredential(credential)), []byte(s.CredentialSHA256)) == 1
}

// HashCredential is how a server's credential is known: its SHA-256, in hex.
func HashCredential(credential string) string {
	sum := sha256.Sum256([]byte(credential))
	return hex.EncodeToString(sum[:])
}

// TestResult is what the relay found when it sent a deployment's test to a
// server, as it reports it to fleet control.
type TestResult struct {
	ID                     string // chosen by the relay, so fleet control counts a result once
	ServerID, DeploymentID string
	At                     time.Time // when the test was sent
	OK                     bool
	LatencyMs              int64
	Detail                 string // what was wrong; empty when it passed
}

// ServerStatus is a server connected to the relay, as it reports it to
// fleet control.
type ServerStatus struct {
	ServerID  string
	Sessions  int            // bound to it here
	Instances map[string]int // the same, by deployment
	// AgentImage is the image its fleet agent said it runs; empty until it
	// says, and for an agent that never does.
	AgentImage string
}

// Catalog is what a relay serves, as of a revision of fleet control's state.
type Catalog struct {
	Revision    int64
	Deployments []Deployment
	Servers     []Server
}

// MeterCheckpoint is what a relay's meter held at a moment, which it keeps so
// that a relay that stops books it when it starts again: the sessions open
// then, the records finished and not yet kept, and the requests counted in
// minutes not yet booked.
type MeterCheckpoint struct {
	At       time.Time      `json:"at"`
	Open     []OpenSession  `json:"open"`
	Done     []UsageRecord  `json:"done"`
	Requests []RequestCount `json:"requests"`
}

// OpenSession is a session reserved and not yet released, at what it was
// agreed at, with the token that stops it on the node: a credential, kept
// only in the relay's state directory.
type OpenSession struct {
	Session    string     `json:"session"`
	Token      string     `json:"token"`
	Server     string     `json:"server"`
	Owner      string     `json:"owner"`
	Deployment Deployment `json:"deployment"`
	Start      time.Time  `json:"start"`
}

// RequestCount is one instance's single-shot requests in one minute, at one
// price.
type RequestCount struct {
	Server     string    `json:"server"`
	Owner      string    `json:"owner"`
	Deployment string    `json:"deployment"`
	Minute     time.Time `json:"minute"`
	Price      string    `json:"price"`
	Requests   int64     `json:"requests"`
}
