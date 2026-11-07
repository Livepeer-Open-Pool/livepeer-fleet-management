package types

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits on what an applicant declares.
const (
	MaxName    = 40 // characters in a display name, a server's label or a GPU model
	MaxServers = 20 // servers in one application
	MaxModels  = 8  // GPU models in one server
	MaxGPUs    = 16 // GPUs of one model in one server
)

// GPU is some number of one GPU model in a server, as its owner declares it.
type GPU struct {
	Model string
	Count int
}

// ServerSpec is a server as its owner declares it.
type ServerSpec struct {
	Label string
	GPUs  []GPU
}

// Draft is what an applicant fills in: the name the pool shows for them and
// their servers.
type Draft struct {
	DisplayName string
	Servers     []ServerSpec
}

// name trims s and says whether it is a name the pool takes: 1 to MaxName
// characters, none of them a control character, so a name never adds a line
// to the text an applicant signs.
func name(s string) (string, bool) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	return s, n >= 1 && n <= MaxName && strings.IndexFunc(s, unicode.IsControl) < 0
}

// CheckDraft tidies a draft's names and says, as a Refusal, why the pool
// cannot take it.
func CheckDraft(d Draft) (Draft, error) {
	var ok bool
	if d.DisplayName, ok = name(d.DisplayName); !ok {
		return d, Refusal{fmt.Sprintf("a display name is 1 to %d characters on one line", MaxName)}
	}
	if len(d.Servers) == 0 || len(d.Servers) > MaxServers {
		return d, Refusal{fmt.Sprintf("an application lists 1 to %d servers", MaxServers)}
	}
	servers := make([]ServerSpec, len(d.Servers))
	labels := map[string]bool{}
	for i, s := range d.Servers {
		s, err := CheckServer(s)
		if err != nil {
			return d, err
		}
		if labels[s.Label] {
			return d, Refusal{fmt.Sprintf("two servers are both labelled %q", s.Label)}
		}
		labels[s.Label] = true
		servers[i] = s
	}
	d.Servers = servers
	return d, nil
}

// CheckServer tidies a declared server's names and says, as a Refusal, why
// the pool cannot take it.
func CheckServer(s ServerSpec) (ServerSpec, error) {
	var ok bool
	if s.Label, ok = name(s.Label); !ok {
		return s, Refusal{fmt.Sprintf("a server's label is 1 to %d characters on one line", MaxName)}
	}
	if len(s.GPUs) == 0 || len(s.GPUs) > MaxModels {
		return s, Refusal{fmt.Sprintf("server %q lists 1 to %d GPU models", s.Label, MaxModels)}
	}
	gpus := make([]GPU, len(s.GPUs))
	models := map[string]bool{}
	for j, g := range s.GPUs {
		if g.Model, ok = name(g.Model); !ok {
			return s, Refusal{fmt.Sprintf("server %q: a GPU model is 1 to %d characters on one line", s.Label, MaxName)}
		}
		if models[g.Model] {
			return s, Refusal{fmt.Sprintf("server %q lists %s twice; give its count once", s.Label, g.Model)}
		}
		models[g.Model] = true
		if g.Count < 1 || g.Count > MaxGPUs {
			return s, Refusal{fmt.Sprintf("server %q: a server has 1 to %d of a GPU model", s.Label, MaxGPUs)}
		}
		gpus[j] = g
	}
	return ServerSpec{Label: s.Label, GPUs: gpus}, nil
}

// ApplicationMessage is the text an applicant signs to apply in region with
// a checked draft while terms are in force: the global terms, then the
// region's if it has any. It names every server and its GPUs, and each terms
// version by its hash, so the signature accepts those terms for exactly
// those servers.
func ApplicationMessage(region, address string, d Draft, terms []Terms) string {
	var b strings.Builder
	b.WriteString("Open Pool application\n\n")
	fmt.Fprintf(&b, "Region: %s\n", region)
	fmt.Fprintf(&b, "Address: %s\n", address)
	fmt.Fprintf(&b, "Display name: %s\n", d.DisplayName)
	b.WriteString("Servers:\n")
	for _, s := range d.Servers {
		gpus := make([]string, len(s.GPUs))
		for i, g := range s.GPUs {
			gpus[i] = fmt.Sprintf("%d x %s", g.Count, g.Model)
		}
		fmt.Fprintf(&b, "- %s: %s\n", s.Label, strings.Join(gpus, ", "))
	}
	for _, scope := range []struct{ scope, title string }{{Global, "Global"}, {Regional, "Regional"}} {
		line := "none"
		for _, t := range terms {
			if t.Scope == scope.scope {
				line = fmt.Sprintf("version %d, sha256 %s", t.Version, t.Hash)
			}
		}
		fmt.Fprintf(&b, "%s terms: %s\n", scope.title, line)
	}
	b.WriteString("\nBy signing I accept these terms. Payouts go to the address above, which cannot be changed.")
	return b.String()
}

// Application statuses.
const (
	Pending  = "pending"  // waiting for the operator
	Approved = "approved" // the applicant is a member
	Rejected = "rejected" // turned down, with a reason; the applicant may apply again
)

// MaxReason is the longest reason the operator gives, in characters.
const MaxReason = 500

// Application is a request to join the pool in this region, signed by the
// applicant's wallet, and the operator's decision on it.
type Application struct {
	ID          string
	Address     string // the wallet that applied: who the member signs in as, and where they are paid
	DisplayName string
	Servers     []ServerSpec
	Terms       []Terms // the versions signed, by scope, version and hash; no body
	Message     string  // the text signed
	Signature   string
	Status      string
	Reason      string // why it was rejected
	CreatedAt   time.Time
	DecidedAt   time.Time // zero while pending
}

// Member statuses.
const (
	Active = "active"
	Banned = "banned"
)

// Registrations of a member's server with fleet control.
const (
	Registering = "registering" // the pool keeps trying until fleet control takes it
	Registered  = "registered"  // fleet control has it, owned by the member
	Refused     = "refused"     // fleet control will not take it; Problem says why
	Retired     = "retired"     // retired through the pool: it finishes its sessions, then leaves the fleet
)

// Member is an approved applicant.
type Member struct {
	ID          string // fleet control knows their servers' owner as Owner(ID)
	Address     string
	DisplayName string
	Status      string
	Reason      string // why the operator banned them; empty while active
	// StandingApplied says whether fleet control has applied the member's
	// status: for a ban, every instance held out and every credential
	// replaced; for an unban, the ban's holds released.
	StandingApplied bool
	CreatedAt       time.Time
	Servers         []MemberServer // in the order they were added
}

// MemberServer is a member's server: what they declared, the deployments
// assigned on approval, and whether fleet control has it yet.
type MemberServer struct {
	ID          string // the server's id in fleet control
	MemberID    string
	Label       string
	GPUs        []GPU
	Deployments []string
	// Capacities is the most sessions each capped instance takes; one not
	// in it takes its deployment's capacity.
	Capacities   map[string]int
	Registration string
	Problem      string
}

// Owner is how fleet control, its usage records and so the ledger's batch
// lines know the member with this id.
func Owner(memberID string) string { return "member:" + memberID }

// ServerID is the id in fleet control of the nth (from 1) server of the
// member with this id, so all of a member's servers sit together.
func ServerID(memberID string, n int) string { return fmt.Sprintf("%s-%d", memberID, n) }

// Conflict is a request the pool's state refuses, such as a second pending
// application; the reason says what to do instead.
type Conflict struct{ Reason string }

func (c Conflict) Error() string { return c.Reason }

// NotFound is a request for something the pool does not have.
type NotFound struct{ Reason string }

func (n NotFound) Error() string { return n.Reason }

// Unavailable is a request the pool cannot serve until something it depends
// on, such as fleet control, answers again; nothing was changed.
type Unavailable struct{ Reason string }

func (u Unavailable) Error() string { return u.Reason }

// ErrServerExists is fleet control answering that it has a server with the
// id given already.
var ErrServerExists = errors.New("fleet control has a server with this id already")

// Declined is a member's request for a server the operator turned down.
const Declined = "declined"

// ServerRequest is a member asking to add a server, and the operator's
// decision on it.
type ServerRequest struct {
	ID        string
	MemberID  string
	Server    ServerSpec
	Status    string // Pending, Approved or Declined
	Reason    string // why it was declined
	ServerID  string // the server's id in fleet control, once approved
	CreatedAt time.Time
	DecidedAt time.Time // zero while pending
}

// Forbidden is a request from someone the pool does not let make it, such
// as a wallet that is not a member asking for a member's page.
type Forbidden struct{ Reason string }

func (f Forbidden) Error() string { return f.Reason }

// Instance is one of a server's deployments in fleet control, and whether
// it is held, and why.
type Instance struct {
	Deployment string
	Held       bool
	Reason     string
}
