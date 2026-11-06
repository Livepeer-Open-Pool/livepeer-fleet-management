// Package types holds the relay's values: the deployments it registers with
// the node and serves.
package types

import (
	"fmt"
	"net/url"
	"regexp"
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
)

// Deployment is a capability the relay offers the node, served by an app.
// In this skeleton the app is reached directly; servers and tunnels come later.
type Deployment struct {
	ID         string `json:"id"`
	Capability string `json:"capability"` // the node's App: what the deployment does
	Mode       string `json:"mode"`
	Capacity   int    `json:"capacity"`
	PriceUSD   string `json:"price_usd"`  // a decimal string, never a float
	PriceUnit  string `json:"price_unit"` // hour or request
	AppURL     string `json:"app_url"`
	Metadata   string `json:"metadata"` // the live runner standard's envelope, passed through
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
	case !AbsoluteHTTP(d.AppURL):
		return fmt.Errorf("deployment %s has app_url %q; give an absolute http or https URL", d.ID, d.AppURL)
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
