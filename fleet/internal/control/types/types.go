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
	Probation  = "probation" // a new instance, until it passes its test
	InRotation = "in"        // takes new sessions
	OutOfIt    = "out"       // takes none; passing tests brings it back unless it is held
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

// Instance is a server's assignment to a deployment, and whether it takes
// new sessions.
type Instance struct {
	DeploymentID string
	Rotation     string // Probation, InRotation or OutOfIt
	// Hold keeps Rotation where an operator put it: tests are still counted,
	// but move nothing.
	Hold   bool
	Reason string // why it is where it is, for people to read
	// Failures and Passes count the latest results in a row; one of them is 0.
	Failures, Passes int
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
