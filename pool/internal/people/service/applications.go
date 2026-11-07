package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/mail"
	signin "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/types"
)

// Fleet is fleet control, as approval uses it.
type Fleet interface {
	// Deployments answers the ids of the deployments fleet control has.
	Deployments(ctx context.Context) ([]string, error)
	// AddServer registers a server, owned by owner, with deployments
	// assigned. It answers types.ErrServerExists when fleet control has a
	// server with this id, and a types.Refusal when it will not take it.
	AddServer(ctx context.Context, id, owner string, deployments []string) error
	// ServerOwner answers who owns the server with this id.
	ServerOwner(ctx context.Context, id string) (string, error)
	// ReplaceCredential issues the server with this id a new credential,
	// which fleet control keeps only as its hash, and answers it with the
	// command that starts the fleet agent with it; the old one stops working
	// and a server connected with it is disconnected.
	ReplaceCredential(ctx context.Context, id string) (credential, command string, err error)
	// Instances answers the server's instances, and who holds each: a
	// types.NotFound when fleet control has no such server.
	Instances(ctx context.Context, id string) ([]types.Instance, error)
	// HoldOut holds the instance out of rotation, saying why.
	HoldOut(ctx context.Context, id, deployment, reason string) error
	// Release releases the instance's hold, so its tests move it again.
	Release(ctx context.Context, id, deployment string) error
	// Retire retires the server: it finishes its sessions, then fleet
	// control removes it. A types.NotFound when fleet control has no such
	// server.
	Retire(ctx context.Context, id string) error
	// AssignDeployments replaces the deployments the server runs. A
	// types.NotFound when fleet control has no such server.
	AssignDeployments(ctx context.Context, id string, deployments []string) error
	// CapInstance caps the sessions the server's instance of a deployment
	// takes; 0 gives it its deployment's capacity. A types.NotFound when
	// fleet control has no such instance.
	CapInstance(ctx context.Context, id, deployment string, capacity int) error
}

// Applications takes applications to join the pool in this region, and
// carries out the operator's decisions on them.
type Applications struct {
	Store         *store.Store
	Mail          mail.Mailer
	Fleet         Fleet
	Region        string // this region's id, which the signed text names
	RegionName    string // this region's name, for people to read
	AdminSite     string // the admin site's address, which mail to the operator links to
	OperatorEmail string
	Now           func() time.Time
	NewID         func() string // an application's or a member's id; RandomID unless a test gives one
	Log           *slog.Logger
}

// RandomID is 12 random hex digits: an application's or a member's id.
func RandomID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b) // never fails: crypto/rand panics rather than answer an error
	return hex.EncodeToString(b)
}

// canApply checks that address may apply now and answers the terms in
// force, which a new application signs.
func (a *Applications) canApply(ctx context.Context, address string) ([]types.Terms, error) {
	terms, err := a.Store.TermsInForce(ctx)
	if err != nil {
		return nil, err
	}
	if len(terms) == 0 || terms[0].Scope != types.Global {
		return nil, types.Conflict{Reason: "the pool has not published its terms yet, so it takes no applications"}
	}
	if member, ok, err := a.Store.MemberByAddress(ctx, address); err != nil || ok {
		switch {
		case err != nil:
			return nil, err
		case member.Status == types.Banned:
			return nil, types.Forbidden{Reason: "this wallet is banned from the pool"}
		}
		return nil, types.Conflict{Reason: "this wallet is a member here already"}
	}
	pending, err := a.Store.Applications(ctx, types.Pending, address)
	if err != nil {
		return nil, err
	}
	if len(pending) > 0 {
		return nil, types.Conflict{Reason: "this wallet has an application waiting for a decision already"}
	}
	return terms, nil
}

// Message answers the text address signs to apply with draft: a
// types.Refusal for a draft the pool cannot take, or a types.Conflict when
// the wallet cannot apply now.
func (a *Applications) Message(ctx context.Context, address string, d types.Draft) (string, error) {
	d, err := types.CheckDraft(d)
	if err != nil {
		return "", err
	}
	terms, err := a.canApply(ctx, address)
	if err != nil {
		return "", err
	}
	return types.ApplicationMessage(a.Region, address, d, terms), nil
}

// Submit records the application address signed. The signature must be the
// wallet's over the message for this draft and the terms in force now; then
// the operator is mailed.
func (a *Applications) Submit(ctx context.Context, address string, d types.Draft, signature string) (types.Application, error) {
	d, err := types.CheckDraft(d)
	if err != nil {
		return types.Application{}, err
	}
	terms, err := a.canApply(ctx, address)
	if err != nil {
		return types.Application{}, err
	}
	message := types.ApplicationMessage(a.Region, address, d, terms)
	signer, err := signin.RecoverSigner(message, signature)
	if err != nil {
		return types.Application{}, types.Refusal{Reason: "the signature is not one: " + err.Error()}
	}
	if !strings.EqualFold(signer, address) {
		// A draft or terms that changed after the message was fetched land
		// here too: the signature is then over other text.
		return types.Application{}, types.Conflict{Reason: "the signature does not match this application; fetch the message again and sign it"}
	}
	app := types.Application{ID: a.NewID(), Address: address, DisplayName: d.DisplayName, Servers: d.Servers,
		Message: message, Signature: signature, Status: types.Pending, CreatedAt: a.Now().UTC()}
	for _, t := range terms {
		app.Terms = append(app.Terms, types.Terms{Scope: t.Scope, Version: t.Version, Hash: t.Hash})
	}
	if err := a.Store.AddApplication(ctx, app); err != nil {
		return types.Application{}, err
	}
	a.Log.Info("application submitted", "event", "application_submitted", "application", app.ID, "address", address,
		"servers", len(app.Servers))
	a.tellOperator(ctx, app)
	return a.Store.Application(ctx, app.ID)
}

// tellOperator mails the operator a new application, linking to it on the
// admin site.
func (a *Applications) tellOperator(ctx context.Context, app types.Application) {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s) applied to join Open Pool in %s with %d server(s):\n", app.DisplayName, app.Address,
		a.RegionName, len(app.Servers))
	for _, s := range app.Servers {
		fmt.Fprintf(&b, "- %s\n", describe(s))
	}
	fmt.Fprintf(&b, "\nReview it: %s/applications/%s?region=%s\n", strings.TrimRight(a.AdminSite, "/"), app.ID, a.Region)
	subject := fmt.Sprintf("Open Pool %s: application from %s needs approval", a.RegionName, app.DisplayName)
	tellOperator(ctx, a.Mail, a.OperatorEmail, subject, b.String(), a.Log, "application", app.ID)
}

// describe is a declared server on one line: its label, then its GPUs.
func describe(s types.ServerSpec) string {
	gpus := make([]string, len(s.GPUs))
	for i, g := range s.GPUs {
		gpus[i] = fmt.Sprintf("%d x %s", g.Count, g.Model)
	}
	return s.Label + ": " + strings.Join(gpus, ", ")
}

// tellOperator mails the operator. What it is about stands whether or not
// the mail goes; a failure is logged with what, by kind and id.
func tellOperator(ctx context.Context, mailer mail.Mailer, to, subject, text string, log *slog.Logger, kind, id string) {
	if err := mailer.Send(ctx, to, subject, text); err != nil && !errors.Is(err, mail.ErrNotSetUp) {
		log.Warn("could not mail the operator", "event", kind+"_notice_not_sent", kind, id, "error", err.Error())
	}
}

// knownDeployments answers the deployments fleet control has, or a
// types.Unavailable when it does not answer.
func knownDeployments(ctx context.Context, fleet Fleet, log *slog.Logger) ([]string, error) {
	known, err := fleet.Deployments(ctx)
	if err != nil {
		log.Warn("fleet control did not answer an approval's check", "event", "approval_unchecked", "error", err.Error())
		return nil, types.Unavailable{Reason: "fleet control did not answer, so nothing was approved; try again"}
	}
	return known, nil
}

// checkAssigned refuses, as a types.Refusal, deployments for a server that
// fleet control does not have or that are named twice.
func checkAssigned(known []string, label string, deployments []string) error {
	for j, d := range deployments {
		if !slices.Contains(known, d) {
			return types.Refusal{Reason: fmt.Sprintf("fleet control has no deployment %s", d)}
		}
		if slices.Contains(deployments[:j], d) {
			return types.Refusal{Reason: fmt.Sprintf("server %q is given %s twice", label, d)}
		}
	}
	return nil
}

// Mine answers the applications address made, newest first.
func (a *Applications) Mine(ctx context.Context, address string) ([]types.Application, error) {
	return a.Store.Applications(ctx, "", address)
}

// List answers applications, newest first, of status, or of every status
// when it is empty.
func (a *Applications) List(ctx context.Context, status string) ([]types.Application, error) {
	switch status {
	case "", types.Pending, types.Approved, types.Rejected:
		return a.Store.Applications(ctx, status, "")
	}
	return nil, types.Refusal{Reason: fmt.Sprintf("an application is %s, %s or %s, not %s", types.Pending, types.Approved,
		types.Rejected, status)}
}

// Get answers one application.
func (a *Applications) Get(ctx context.Context, id string) (types.Application, error) {
	return a.Store.Application(ctx, id)
}

// Reject turns a pending application down for by, the operator, and
// writes the decision to the audit log with it; the applicant reads the
// reason and may apply again.
func (a *Applications) Reject(ctx context.Context, by, id, reason string) (types.Application, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > types.MaxReason {
		return types.Application{}, types.Refusal{Reason: fmt.Sprintf("a rejection needs a reason, of at most %d characters, which the applicant reads", types.MaxReason)}
	}
	at := a.Now()
	app, err := a.Store.Reject(ctx, id, reason, at, func(tx *sql.Tx) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: "application.reject", Subject: id, Detail: reason})
	})
	if err == nil {
		a.Log.Info("application rejected", "event", "application_rejected", "application", id)
	}
	return app, err
}

// Approve makes a pending application's applicant a member, for by, the
// operator, writing the decision to the audit log with it, and registers
// their servers with fleet control, owned by the member, with deployments
// assigned: one list per server, in the application's order. The
// deployments are checked with fleet control first, so a refused approval
// changes nothing. A server fleet control cannot take now stays
// registering, for RegisterWaiting.
func (a *Applications) Approve(ctx context.Context, by, id string, deployments [][]string) (types.Member, error) {
	app, err := a.Store.Application(ctx, id)
	if err != nil {
		return types.Member{}, err
	}
	if app.Status != types.Pending {
		return types.Member{}, types.Conflict{Reason: fmt.Sprintf("application %s was %s already", id, app.Status)}
	}
	if len(deployments) != len(app.Servers) {
		return types.Member{}, types.Refusal{Reason: fmt.Sprintf("the application has %d server(s), and the approval gives deployments for %d",
			len(app.Servers), len(deployments))}
	}
	known, err := knownDeployments(ctx, a.Fleet, a.Log)
	if err != nil {
		return types.Member{}, err
	}
	for i, s := range app.Servers {
		if err := checkAssigned(known, s.Label, deployments[i]); err != nil {
			return types.Member{}, err
		}
	}
	m := types.Member{ID: a.NewID(), Address: app.Address, DisplayName: app.DisplayName, Status: types.Active}
	for i, s := range app.Servers {
		m.Servers = append(m.Servers, types.MemberServer{ID: types.ServerID(m.ID, i+1), MemberID: m.ID, Label: s.Label,
			GPUs: s.GPUs, Deployments: append([]string{}, deployments[i]...), Registration: types.Registering})
	}
	at := a.Now()
	m, err = a.Store.Approve(ctx, id, m, at, func(tx *sql.Tx) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: "application.approve", Subject: id, Detail: "member " + m.ID})
	})
	if err != nil {
		return types.Member{}, err
	}
	a.Log.Info("application approved", "event", "application_approved", "application", id, "member", m.ID)
	register(ctx, a.Store, a.Fleet, a.Log, m.Servers)
	return a.Store.Member(ctx, m.ID)
}

// RegisterWaiting registers with fleet control each member's server it has
// not taken yet, as when it did not answer at approval.
func (a *Applications) RegisterWaiting(ctx context.Context) {
	waiting, err := a.Store.ServersRegistering(ctx)
	if err != nil {
		a.Log.Error("could not read the servers waiting for fleet control", "event", "people_store_failed", "error", err.Error())
		return
	}
	register(ctx, a.Store, a.Fleet, a.Log, waiting)
}

// register registers each server with fleet control. A server it has
// already, owned by the member, is registered: an earlier attempt took it
// and its answer was lost. One it has for another owner, or will not take,
// is refused for good; any other failure is left for the next pass.
func register(ctx context.Context, store *store.Store, fleet Fleet, log *slog.Logger, servers []types.MemberServer) {
	for _, s := range servers {
		owner := types.Owner(s.MemberID)
		registration, problem := types.Registered, ""
		err := fleet.AddServer(ctx, s.ID, owner, s.Deployments)
		var refusal types.Refusal
		switch {
		case errors.Is(err, types.ErrServerExists):
			var has string
			if has, err = fleet.ServerOwner(ctx, s.ID); err == nil && has != owner {
				registration = types.Refused
				problem = fmt.Sprintf("fleet control has a server called %s already, and it is not this member's", s.ID)
			}
		case errors.As(err, &refusal):
			registration, problem, err = types.Refused, refusal.Reason, nil
		}
		if err == nil && registration == types.Registered {
			err = applyCaps(ctx, fleet, s) // a server capped while it waited
		}
		if err != nil {
			log.Warn("fleet control did not take a member's server; trying again later", "event", "member_server_waiting",
				"server", s.ID, "error", err.Error())
			continue
		}
		if err := store.SetRegistration(ctx, s.ID, registration, problem); err != nil {
			log.Error("could not record a server's registration", "event", "people_store_failed", "server", s.ID,
				"error", err.Error())
			continue
		}
		if registration == types.Refused {
			log.Error("fleet control refused a member's server", "event", "member_server_refused", "server", s.ID,
				"member", s.MemberID, "problem", problem)
			continue
		}
		log.Info("member's server registered", "event", "member_server_registered", "server", s.ID, "member", s.MemberID)
	}
}

// applyCaps has fleet control cap each of the server's instances the pool
// keeps a cap for.
func applyCaps(ctx context.Context, fleet Fleet, s types.MemberServer) error {
	for _, d := range s.Deployments {
		if capacity := s.Capacities[d]; capacity > 0 {
			if err := fleet.CapInstance(ctx, s.ID, d, capacity); err != nil {
				return err
			}
		}
	}
	return nil
}
