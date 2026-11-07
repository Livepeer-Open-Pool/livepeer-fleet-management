// Package types holds fleet control's values: the deployments the operator
// offers, and the servers that serve them.
package types

import (
	"time"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
)

// Modes, price units and rotation, as the Control API names them.
const (
	SingleShot = "single-shot"
	Persistent = "persistent"
	PerHour    = "hour"
	PerRequest = "request"
	InRotation = "in"
	OutOfIt    = "out"
)

// Deployment is a capability the operator offers, at the operator's price.
type Deployment struct {
	ID, Capability, Image string
	Port, Capacity        int
	Mode                  string
	PriceUSD, PriceUnit   string // the price is a decimal string, never a float
	EventsPath            string // empty: the app gets no session events
}

// Server is a GPU server in the fleet. Fleet control knows its credential
// only by its SHA-256.
type Server struct {
	ID          string
	Deployments []string // in id order
	Rotation    string
	CreatedAt   time.Time
}

// RelayServer is a server as a relay knows it.
type RelayServer struct {
	ID               string
	CredentialSHA256 string
	Deployments      []string
}

// DeploymentTest is a deployment's test.
type DeploymentTest struct {
	DeploymentID string
	Test         apptest.Test
}

// RelayView is what relays serve, as of one revision.
type RelayView struct {
	Revision    int64
	Deployments []Deployment
	Tests       []DeploymentTest // in deployment id order
	Servers     []RelayServer
}
