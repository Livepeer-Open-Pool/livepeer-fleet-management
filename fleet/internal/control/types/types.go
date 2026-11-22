// Package types holds fleet control's values: the deployments the operator
// offers, and the servers that serve them.
package types

import (
	"encoding/json"
	"fmt"
	"time"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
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
	Command               []string // arguments to the image's entrypoint
	Env                   []EnvVar
	Port, Capacity        int
	GPUs                  string // all, none, or a number
	ShmSize, CachePath    string // empty for Docker's default, and for no cache
	Mode                  string
	PriceUSD, PriceUnit   string // the price is a decimal string, never a float
	EventsPath            string // empty: the app gets no session events
	// Envelope is the live runner standard's envelope: compact JSON that
	// relays register with the node as the app's metadata, unchanged, so that
	// gateways find the deployment. Empty for none.
	Envelope string
}

// MaxEnvelope is the most bytes an envelope holds, the standard's limit:
// the node and every gateway carry it in each heartbeat and discovery answer.
const MaxEnvelope = 1024

// CheckEnvelope reports why an envelope cannot be registered: it is not a
// JSON object, or it is over MaxEnvelope bytes. Its keys are the standard's
// business, and gateways': fleet control reads none of them.
func CheckEnvelope(envelope string) error {
	if envelope == "" {
		return nil
	}
	if len(envelope) > MaxEnvelope {
		return fmt.Errorf("the envelope is %d bytes; the live runner standard takes at most 1,024", len(envelope))
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal([]byte(envelope), &object); err != nil {
		return fmt.Errorf("the envelope is not a JSON object: %v", err)
	}
	return nil
}

// EnvVar is one environment variable of a deployment's container.
type EnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Spec is how a deployment's container runs: its version. A rollout moves
// each instance to its deployment's current spec.
type Spec struct {
	Image     string   `json:"image"`
	Command   []string `json:"command"`
	Env       []EnvVar `json:"env"`
	Port      int      `json:"port"`
	GPUs      string   `json:"gpus"`
	ShmSize   string   `json:"shm_size"`
	CachePath string   `json:"cache_path"`
}

// Spec is the deployment's current spec.
func (d Deployment) Spec() Spec {
	return Spec{Image: d.Image, Command: append([]string{}, d.Command...), Env: append([]EnvVar{}, d.Env...), Port: d.Port,
		GPUs: d.GPUs, ShmSize: d.ShmSize, CachePath: d.CachePath}
}

// Key is the spec as text, the same for the same spec, as an instance keeps
// the one its server was given.
func (s Spec) Key() string {
	data, _ := json.Marshal(s) // a struct of strings and ints always marshals
	return string(data)
}

// ParseSpec reads a spec kept by Key.
func ParseSpec(key string) (Spec, error) {
	var s Spec
	err := json.Unmarshal([]byte(key), &s)
	return s, err
}

// Server is a GPU server in the fleet. Fleet control knows its credential
// only by its SHA-256.
type Server struct {
	ID          string
	OwnerID     string     // operator, or the pool's reference for a member
	Deployments []string   // in id order
	Instances   []Instance // its assignments, in deployment id order
	CreatedAt   time.Time
	// Retiring is set from the revision RetiringRevision, at RetiringAt, until
	// the server is removed.
	Retiring         bool
	RetiringRevision int64
	RetiringAt       time.Time
	Status           Status // as its relay last reported it; zero if none has
	// LastSeenAt is when a relay last reported it, whether or not one has
	// it now; zero if none ever did.
	LastSeenAt time.Time
}

// Status is a server as the relay holding its tunnel last reported it.
type Status struct {
	RelayID  string
	Sessions int
	Revision int64     // the revision the relay served
	SeenAt   time.Time // by fleet control's clock; zero when no relay reported it
	// Instances are the sessions on each of its instances, by deployment;
	// an instance with none may be missing.
	Instances map[string]int
	// AgentImage is the image its fleet agent says it runs; empty when it
	// does not say.
	AgentImage string
}

// ServerStatus is one server in a relay's report.
type ServerStatus struct {
	ServerID   string
	Sessions   int
	Instances  map[string]int // sessions by deployment
	AgentImage string         // what its agent says it runs; empty when it does not say
}

// Where a server's fleet agent is on the way to the image fleet control
// wants.
const (
	AgentNotConnected = "not_connected" // no relay has it
	AgentUnknown      = "unknown"       // connected, and it does not say what it runs
	AgentCurrent      = "current"       // it runs the image wanted, or none is wanted
	AgentBehind       = "behind"        // it runs another, and waits its turn
	AgentDraining     = "draining"      // out of rotation, finishing its sessions before it moves
	AgentUpgrading    = "upgrading"     // told the new image; not back with it yet
)

// AgentMove is fleet control moving a server's agent to an image.
type AgentMove struct {
	ServerID string
	Image    string    // the image the agent is to run
	Since    time.Time // when its server was held out; then when it was offered; then when it was released
	Revision int64     // the revision that held its instances out
	Offered  bool      // whether its signed desired state names the image
	Released bool      // whether its agent came back with the image, and its instances were let go to be tested
	GaveUpAt time.Time // when fleet control stopped waiting for it; zero while it moves
	Warned   bool      // whether it was said to be slow to empty, as it is once a hold
}

// Agent is a server's fleet agent, as fleet control knows it.
type Agent struct {
	ServerID string
	Image    string // what it last said it runs; empty when it has said none
	State    string // one of the Agent states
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
	// Deployed is the spec, as its Key, its server was last given; empty if
	// none was.
	Deployed string
	// UpgradingSince is when a rollout began moving it to a new spec, and
	// UpgradeRevision the revision that took it out of rotation for that;
	// zero when it is not moving.
	UpgradingSince  time.Time
	UpgradeRevision int64
	// DrainWarned says a rollout holding it said it was slow to empty, as it
	// does once a hold; RolloutGaveUpAt is when a rollout last put it back on
	// the spec it runs for not emptying in time, zero if none did.
	DrainWarned     bool
	RolloutGaveUpAt time.Time
	// LeavingSince is when the instance was taken off its server, and
	// LeavingRevision the revision that took it out of rotation for that;
	// zero while its server runs it. A leaving instance takes no new
	// session, and goes once its sessions finish.
	LeavingSince    time.Time
	LeavingRevision int64
	// Capacity is the most sessions it takes, as the operator capped it; 0
	// for its deployment's capacity.
	Capacity int
}

// Moving says a rollout is moving the instance.
func (in Instance) Moving() bool { return !in.UpgradingSince.IsZero() }

// Leaving says the instance was taken off its server and goes once its sessions finish.
func (in Instance) Leaving() bool { return in.LeavingRevision > 0 }

// Owner is the name of whoever holds the API token in fleet control's
// config: the one who adds and removes the other operators.
const Owner = "owner"

// OperatorAccount is someone who operates the fleet with a token of their
// own.
type OperatorAccount struct {
	Name      string
	CreatedAt time.Time
}

// Where a rollout has an instance of a deployment.
const (
	// RolloutWaiting: not given the deployment's spec yet; its turn has not come.
	RolloutWaiting = "waiting"
	// RolloutHeld: not given it, and held by the operator, so the rollout
	// leaves it alone until it is released.
	RolloutHeld = "held"
	// RolloutDraining: out of rotation, finishing its sessions before it moves.
	RolloutDraining = "draining"
	// RolloutTesting: given the spec; its test has not put it back in rotation.
	RolloutTesting = "testing"
	// RolloutNotInRotation: on the spec, and no rollout is moving it, but it
	// takes no sessions: its test fails, it is held out, or it is new.
	RolloutNotInRotation = "not_in_rotation"
	// RolloutDone: on the spec and in rotation.
	RolloutDone = "done"
)

// Rollout is how far a deployment's instances have got towards its spec.
type Rollout struct {
	DeploymentID string
	Instances    []RolloutInstance
}

// RolloutInstance is one instance in a rollout.
type RolloutInstance struct {
	ServerID string
	State    string // one of the Rollout states
	Rotation string
	// Sessions are those a relay last reported on it: what a draining
	// instance waits for.
	Sessions int
	// MovingFor is how long the rollout has been moving it; zero when it is
	// not.
	MovingFor time.Duration
}

// TestResult is one test of an instance, as a relay reports it.
type TestResult struct {
	ID                     string // the relay's; a result reported twice is counted once
	ServerID, DeploymentID string
	At                     time.Time // when the relay sent the test, by its clock
	OK                     bool
	LatencyMs              int64
	Detail                 string // what was wrong; empty when it passed
}

// RelayServer is a server as a relay knows it.
type RelayServer struct {
	ID               string
	OwnerID          string
	CredentialSHA256 string
	Deployments      []string
	InRotation       []string          // those of Deployments it takes new sessions for
	Deployed         map[string]string // the spec, as its Key, each instance was last given; empty if none was
	Capacities       map[string]int    // the most sessions each instance takes: its cap, or its deployment's capacity
	DesiredState     desired.Signed    // what it runs, signed for it
}

// DeploymentTest is a deployment's test.
type DeploymentTest struct {
	DeploymentID string
	Test         apptest.Test
}

// Operator owns every server the pool did not give an owner.
const Operator = "operator"

// UsageRecord is what one session, or one instance's single-shot requests in
// one minute, was worth, as a relay recorded it. Fleet control keeps it as it
// came, and readers get it back the same.
type UsageRecord struct {
	RecordID     string `json:"record_id"`
	Kind         string `json:"kind"`
	RelayID      string `json:"relay_id"`
	ServerID     string `json:"server_id"`
	DeploymentID string `json:"deployment_id"`
	OwnerID      string `json:"owner_id"`
	SessionID    string `json:"session_id"`
	StartedAt    string `json:"started_at"`
	EndedAt      string `json:"ended_at"`
	DurationMs   int64  `json:"duration_ms"`
	Requests     int64  `json:"requests"`
	PriceUSD     string `json:"price_usd"`
	PriceUnit    string `json:"price_unit"`
	ValueUSD     string `json:"value_usd"`
}

// UsageEntry is a usage record and its number in the log.
type UsageEntry struct {
	Seq    int64
	Record UsageRecord
}

// RelayView is what relays serve, as of one revision.
type RelayView struct {
	Revision    int64
	Deployments []Deployment
	Tests       []DeploymentTest // in deployment id order
	Servers     []RelayServer
}
