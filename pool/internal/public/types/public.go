// Package types holds what the pool tells anyone, without a sign-in: the
// region's terms of payout, the deployments its fleet serves with their
// prices, and its members ranked by what they earned.
package types

import "time"

// Facts are a region's terms of payout, and whether it takes applications.
type Facts struct {
	Region              string
	RegionName          string
	Commission          string // the operator's share of each week's pot, a fraction such as 0.15
	BatchesNeedApproval bool
	CountsFrom          time.Time // the first day the pool counts
	Applying            bool      // whether the whole pool's terms are published, which applying needs
	Members             int       // active members
}

// Deployment is one deployment fleet control serves, as anyone may read it:
// what it does and costs, and how many servers serve it in rotation.
type Deployment struct {
	ID         string
	Capability string
	Mode       string // single-shot or persistent
	GPUs       string
	PriceUSD   string
	PriceUnit  string
	Servers    int // servers whose instance of it is in rotation
}

// FleetServer is what the public view needs of a server in fleet control:
// whether it is leaving, and each instance's rotation.
type FleetServer struct {
	Retiring  bool
	Instances []FleetInstance
}

// FleetInstance is one deployment on a server, and its rotation.
type FleetInstance struct {
	DeploymentID string
	Rotation     string // in, probation or out
}

// The periods a leaderboard covers.
const (
	LastWeek = "last_week" // the latest week that has closed
	AllTime  = "all"       // every closed week since the pool began
)

// Leader is one member on the leaderboard.
type Leader struct {
	DisplayName string
	Address     string // where the member is paid, which payouts show on chain anyway
	EarnedWei   string // what the period's closed weeks' batches pay them
	UsageUSD    string // what their servers served in those weeks, at the operator's prices
	Weeks       int    // how many of those weeks they served in, or were paid for
}

// Leaderboard ranks members by what they earned in a period.
type Leaderboard struct {
	Period    string
	WeekStart time.Time // the week, for the last week; zero for all time, or when no week has closed
	Leaders   []Leader
}

// Refusal is a request the pool refuses, with a reason a person can act on.
type Refusal struct{ Reason string }

func (r Refusal) Error() string { return r.Reason }
