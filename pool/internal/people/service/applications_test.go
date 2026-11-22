package service_test

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
)

var noon = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)

// wallet signs as a browser wallet does, with personal_sign.
type wallet struct {
	key     *ecdsa.PrivateKey
	address string
}

func newWallet(t *testing.T) wallet {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return wallet{key: key, address: crypto.PubkeyToAddress(key.PublicKey).Hex()}
}

func (w wallet) sign(t *testing.T, message string) string {
	t.Helper()
	sig, err := crypto.Sign(accounts.TextHash([]byte(message)), w.key)
	if err != nil {
		t.Fatal(err)
	}
	sig[crypto.RecoveryIDOffset] += 27
	return hexutil.Encode(sig)
}

type letter struct{ to, subject, text string }

type mailbox struct {
	mu   sync.Mutex
	sent []letter
	down error
}

func (m *mailbox) Send(_ context.Context, to, subject, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.down != nil {
		return m.down
	}
	m.sent = append(m.sent, letter{to, subject, text})
	return nil
}

func (m *mailbox) letters() []letter {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]letter(nil), m.sent...)
}

// fleet is fleet control as approval sees it: its deployments, and the
// servers registered with it.
type fleet struct {
	mu          sync.Mutex
	deployments []string
	servers     map[string]fleetServer
	down        bool   // answers nothing
	addsDown    bool   // answers for its deployments, and nothing about servers
	refuse      string // refuses every new server for this reason
}

type fleetServer struct {
	owner       string
	deployments []string
	credentials int               // issued since it was added, the first by adding it
	holds       map[string]string // each held instance's reason, by deployment; every hold here is out of rotation
	retiring    bool
	caps        map[string]int // the sessions each capped instance takes
}

var errDown = errors.New("fleet control did not answer")

func (f *fleet) Deployments(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return nil, errDown
	}
	return append([]string(nil), f.deployments...), nil
}

func (f *fleet) AddServer(_ context.Context, id, owner string, deployments []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case f.down || f.addsDown:
		return errDown
	case f.refuse != "":
		return types.Refusal{Reason: f.refuse}
	case f.servers[id].owner != "":
		return types.ErrServerExists
	}
	f.servers[id] = fleetServer{owner: owner, deployments: deployments, credentials: 1, holds: map[string]string{}}
	return nil
}

func (f *fleet) Instances(_ context.Context, id string) ([]types.Instance, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.servers[id]
	switch {
	case f.down || f.addsDown:
		return nil, errDown
	case !ok:
		return nil, types.NotFound{Reason: "fleet control has no server " + id}
	}
	out := []types.Instance{}
	for _, d := range s.deployments {
		reason, held := s.holds[d]
		out = append(out, types.Instance{Deployment: d, Held: held, Reason: reason})
	}
	return out, nil
}

func (f *fleet) HoldOut(_ context.Context, id, deployment, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down || f.addsDown {
		return errDown
	}
	f.servers[id].holds[deployment] = reason
	return nil
}

func (f *fleet) Release(_ context.Context, id, deployment string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down || f.addsDown {
		return errDown
	}
	delete(f.servers[id].holds, deployment)
	return nil
}

func (f *fleet) ReplaceCredential(_ context.Context, id string) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.servers[id]
	switch {
	case f.down || f.addsDown:
		return "", "", errDown
	case !ok:
		return "", "", types.NotFound{Reason: "fleet control has no server " + id}
	}
	s.credentials++
	f.servers[id] = s
	credential := fmt.Sprintf("%064x", s.credentials)
	return credential, "docker run -e FLEET_CREDENTIAL=" + credential + " fleet-agent", nil
}

func (f *fleet) ServerOwner(_ context.Context, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down || f.addsDown {
		return "", errDown
	}
	return f.servers[id].owner, nil
}

func (f *fleet) Retire(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.servers[id]
	switch {
	case f.down || f.addsDown:
		return errDown
	case !ok:
		return types.NotFound{Reason: "fleet control has no server " + id}
	}
	s.retiring = true
	f.servers[id] = s
	return nil
}

func (f *fleet) server(id string) fleetServer {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.servers[id]
}

type fixture struct {
	ctx     context.Context
	store   *store.Store
	audit   *audit.Log
	terms   *service.Terms
	apps    *service.Applications
	members *service.Members
	mail    *mailbox
	fleet   *fleet
	ids     []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	log, err := audit.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{ctx: context.Background(), store: s, audit: log, mail: &mailbox{},
		fleet: &fleet{deployments: []string{"chat", "transcribe"}, servers: map[string]fleetServer{}}}
	clock := func() time.Time { return noon }
	f.terms = &service.Terms{Store: s, Now: clock}
	next := 0
	f.apps = &service.Applications{
		Store: s, Mail: f.mail, Fleet: f.fleet, Now: clock, Log: slog.New(slog.DiscardHandler),
		Region: "us-east", RegionName: "US East", AdminSite: "https://admin.open-pool.com", OperatorEmail: "ops@open-pool.com",
		NewID: func() string {
			next++
			id := fmt.Sprintf("%012d", next)
			f.ids = append(f.ids, id)
			return id
		},
	}
	f.members = &service.Members{Store: s, Mail: f.mail, Fleet: f.fleet, Now: clock, Log: f.apps.Log, Region: "us-east",
		RegionName: "US East", AdminSite: "https://admin.open-pool.com", OperatorEmail: "ops@open-pool.com", NewID: f.apps.NewID}
	return f
}

func (f *fixture) publish(t *testing.T, scope, body string) types.Terms {
	t.Helper()
	terms, err := f.terms.Publish(f.ctx, "ops@open-pool.com", scope, body)
	if err != nil {
		t.Fatal(err)
	}
	return terms
}

// apply applies as w with draft, signing the message the pool gives.
func (f *fixture) apply(t *testing.T, w wallet, draft types.Draft) types.Application {
	t.Helper()
	message, err := f.apps.Message(f.ctx, w.address, draft)
	if err != nil {
		t.Fatal(err)
	}
	a, err := f.apps.Submit(f.ctx, w.address, draft, w.sign(t, message))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func twoServers() types.Draft {
	return types.Draft{DisplayName: " Alice ", Servers: []types.ServerSpec{
		{Label: "big", GPUs: []types.GPU{{Model: "NVIDIA RTX 4090", Count: 2}}},
		{Label: "small", GPUs: []types.GPU{{Model: "NVIDIA RTX 3060", Count: 1}}},
	}}
}

func is[T error](err error) bool {
	var target T
	return errors.As(err, &target)
}

func TestApplyingSignsTheTermsInForce(t *testing.T) {
	f := newFixture(t)
	alice := newWallet(t)

	// No terms, no applications.
	if _, err := f.apps.Message(f.ctx, alice.address, twoServers()); !is[types.Conflict](err) {
		t.Fatalf("before any terms: %v", err)
	}
	global := f.publish(t, types.Global, "Be good.")
	regional := f.publish(t, types.Regional, "Be good in US East.")

	message, err := f.apps.Message(f.ctx, alice.address, twoServers())
	if err != nil {
		t.Fatal(err)
	}
	tidy, _ := types.CheckDraft(twoServers())
	if want := types.ApplicationMessage("us-east", alice.address, tidy, []types.Terms{global, regional}); message != want {
		t.Fatalf("got\n%s\nwant\n%s", message, want)
	}
	signature := alice.sign(t, message)
	a, err := f.apps.Submit(f.ctx, alice.address, twoServers(), signature)
	if err != nil {
		t.Fatal(err)
	}
	want := types.Application{ID: f.ids[0], Address: alice.address, DisplayName: "Alice", Servers: tidy.Servers,
		Terms:   []types.Terms{{Scope: types.Global, Version: 1, Hash: global.Hash}, {Scope: types.Regional, Version: 1, Hash: regional.Hash}},
		Message: message, Signature: signature, Status: types.Pending, CreatedAt: noon}
	if !reflect.DeepEqual(a, want) {
		t.Fatalf("got  %+v\nwant %+v", a, want)
	}

	// The operator is told, with a link to the application on the admin site.
	letters := f.mail.letters()
	if len(letters) != 1 || letters[0].to != "ops@open-pool.com" ||
		letters[0].subject != "Open Pool US East: application from Alice needs approval" ||
		!strings.Contains(letters[0].text, alice.address) || !strings.Contains(letters[0].text, "- big: 2 x NVIDIA RTX 4090") ||
		!strings.Contains(letters[0].text, "https://admin.open-pool.com/applications/"+a.ID+"?region=us-east") {
		t.Fatalf("mailed %+v", letters)
	}

	// One application at a time.
	if _, err := f.apps.Message(f.ctx, alice.address, twoServers()); !is[types.Conflict](err) {
		t.Fatalf("while one waits: %v", err)
	}
	if mine, err := f.apps.Mine(f.ctx, alice.address); err != nil || len(mine) != 1 || mine[0].ID != a.ID {
		t.Fatalf("hers: %+v, %v", mine, err)
	}
}

func TestTheSignatureMustBeTheApplicantsOverThisApplication(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice, mallory := newWallet(t), newWallet(t)
	message, err := f.apps.Message(f.ctx, alice.address, twoServers())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.apps.Submit(f.ctx, alice.address, twoServers(), mallory.sign(t, message)); !is[types.Conflict](err) {
		t.Fatalf("someone else's signature: %v", err)
	}
	if _, err := f.apps.Submit(f.ctx, alice.address, twoServers(), "0x1234"); !is[types.Refusal](err) {
		t.Fatalf("not a signature: %v", err)
	}
	// A server changed after the message was signed.
	changed := twoServers()
	changed.Servers[1].GPUs[0].Count = 2
	if _, err := f.apps.Submit(f.ctx, alice.address, changed, alice.sign(t, message)); !is[types.Conflict](err) {
		t.Fatalf("another draft: %v", err)
	}
	// The terms changed after the message was signed: the signature does not
	// accept the new ones.
	signature := alice.sign(t, message)
	f.publish(t, types.Global, "Be very good.")
	_, err = f.apps.Submit(f.ctx, alice.address, twoServers(), signature)
	if !is[types.Conflict](err) || err.Error() != "the signature does not match this application; fetch the message again and sign it" {
		t.Fatalf("new terms: %v", err)
	}

	if all, _ := f.apps.List(f.ctx, ""); len(all) != 0 {
		t.Fatalf("kept %+v", all)
	}
	if letters := f.mail.letters(); len(letters) != 0 {
		t.Fatalf("mailed %+v", letters)
	}
}

func TestAnApplicationStandsWhenTheOperatorCannotBeMailed(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	f.mail.down = errors.New("the mail API is down")
	a := f.apply(t, newWallet(t), twoServers())
	if got, err := f.apps.Get(f.ctx, a.ID); err != nil || got.Status != types.Pending {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestARejectedApplicantSeesWhyAndMayApplyAgain(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice := newWallet(t)
	a := f.apply(t, alice, twoServers())

	if _, err := f.apps.Reject(f.ctx, "ops@open-pool.com", a.ID, " "); !is[types.Refusal](err) {
		t.Fatalf("no reason: %v", err)
	}
	rejected, err := f.apps.Reject(f.ctx, "ops@open-pool.com", a.ID, " We have enough 4090s for now. ")
	if err != nil || rejected.Status != types.Rejected || rejected.Reason != "We have enough 4090s for now." {
		t.Fatalf("%+v, %v", rejected, err)
	}
	if _, err := f.apps.Approve(f.ctx, "ops@open-pool.com", a.ID, [][]string{{}, {}}); !is[types.Conflict](err) {
		t.Fatalf("approved once rejected: %v", err)
	}
	again := f.apply(t, alice, twoServers())
	if pending, err := f.apps.List(f.ctx, types.Pending); err != nil || len(pending) != 1 || pending[0].ID != again.ID {
		t.Fatalf("pending: %+v, %v", pending, err)
	}
	if _, err := f.apps.List(f.ctx, "withdrawn"); !is[types.Refusal](err) {
		t.Fatalf("an unknown status: %v", err)
	}
}

func TestApprovalRegistersTheMembersServersWithFleetControl(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice := newWallet(t)
	a := f.apply(t, alice, twoServers())

	// The approval is checked, with fleet control, before anything is written.
	for name, servers := range map[string][][]string{
		"too few servers":     {{"chat"}},
		"an unknown one":      {{"chat"}, {"paint"}},
		"the same one twice:": {{"chat", "chat"}, {}},
	} {
		if _, err := f.apps.Approve(f.ctx, "ops@open-pool.com", a.ID, servers); !is[types.Refusal](err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	f.fleet.down = true
	if _, err := f.apps.Approve(f.ctx, "ops@open-pool.com", a.ID, [][]string{{"chat"}, {}}); !is[types.Unavailable](err) {
		t.Fatalf("fleet control down: %v", err)
	}
	f.fleet.down = false
	if _, ok, _ := f.store.MemberByAddress(f.ctx, alice.address); ok {
		t.Fatal("a refused approval made a member")
	}

	m, err := f.apps.Approve(f.ctx, "ops@open-pool.com", a.ID, [][]string{{"chat", "transcribe"}, {}})
	if err != nil {
		t.Fatal(err)
	}
	id := f.ids[len(f.ids)-1]
	if m.ID != id || m.Address != alice.address || m.DisplayName != "Alice" || m.Status != types.Active || len(m.Servers) != 2 {
		t.Fatalf("%+v", m)
	}
	for i, sv := range m.Servers {
		if sv.ID != id+fmt.Sprintf("-%d", i+1) || sv.Registration != types.Registered {
			t.Fatalf("server %d: %+v", i, sv)
		}
	}
	// Fleet control has them, owned by the member, with their deployments;
	// it puts each new instance on probation.
	if got := f.fleet.server(id + "-1"); got.owner != "member:"+id || !reflect.DeepEqual(got.deployments, []string{"chat", "transcribe"}) {
		t.Fatalf("big: %+v", got)
	}
	if got := f.fleet.server(id + "-2"); got.owner != "member:"+id || len(got.deployments) != 0 {
		t.Fatalf("small: %+v", got)
	}
	if decided, _ := f.apps.Get(f.ctx, a.ID); decided.Status != types.Approved {
		t.Fatalf("%+v", decided)
	}

	// A decision is final, and a member does not apply again.
	if _, err := f.apps.Approve(f.ctx, "ops@open-pool.com", a.ID, [][]string{{}, {}}); !is[types.Conflict](err) {
		t.Fatalf("approved twice: %v", err)
	}
	if _, err := f.apps.Reject(f.ctx, "ops@open-pool.com", a.ID, "Changed my mind."); !is[types.Conflict](err) {
		t.Fatalf("rejected once approved: %v", err)
	}
	if _, err := f.apps.Message(f.ctx, alice.address, twoServers()); !is[types.Conflict](err) {
		t.Fatalf("a member applies: %v", err)
	}
}

func (f *fleet) set(change func(*fleet)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

func TestServersFleetControlCouldNotTakeAreRegisteredLater(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	a := f.apply(t, newWallet(t), twoServers())

	// Fleet control answers the approval's check, then nothing more.
	f.fleet.set(func(f *fleet) { f.addsDown = true })
	m, err := f.apps.Approve(f.ctx, "ops@open-pool.com", a.ID, [][]string{{"chat"}, {}})
	if err != nil {
		t.Fatal(err)
	}
	for _, sv := range m.Servers {
		if sv.Registration != types.Registering {
			t.Fatalf("%+v", sv)
		}
	}
	// The next pass while it is down changes nothing; once it answers, both
	// are registered.
	f.apps.RegisterWaiting(f.ctx)
	if got, _ := f.store.Member(f.ctx, m.ID); got.Servers[0].Registration != types.Registering {
		t.Fatalf("%+v", got.Servers)
	}
	f.fleet.set(func(f *fleet) { f.addsDown = false })
	f.apps.RegisterWaiting(f.ctx)
	got, _ := f.store.Member(f.ctx, m.ID)
	for _, sv := range got.Servers {
		if sv.Registration != types.Registered || f.fleet.server(sv.ID).owner != types.Owner(m.ID) {
			t.Fatalf("%+v", got.Servers)
		}
	}
}

func TestAServerFleetControlHasAlreadyIsTheMembersOrRefused(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	a := f.apply(t, newWallet(t), twoServers())
	f.fleet.set(func(f *fleet) { f.addsDown = true })
	m, err := f.apps.Approve(f.ctx, "ops@open-pool.com", a.ID, [][]string{{"chat"}, {}})
	if err != nil {
		t.Fatal(err)
	}
	// The first was registered by a pass whose answer was lost; the second's
	// id is the operator's own server.
	f.fleet.set(func(f *fleet) {
		f.addsDown = false
		f.servers[m.Servers[0].ID] = fleetServer{owner: types.Owner(m.ID), deployments: []string{"chat"}, holds: map[string]string{}}
		f.servers[m.Servers[1].ID] = fleetServer{owner: "operator", holds: map[string]string{}}
	})
	f.apps.RegisterWaiting(f.ctx)
	got, _ := f.store.Member(f.ctx, m.ID)
	if got.Servers[0].Registration != types.Registered {
		t.Fatalf("the member's: %+v", got.Servers[0])
	}
	if got.Servers[1].Registration != types.Refused ||
		got.Servers[1].Problem != "fleet control has a server called "+m.Servers[1].ID+" already, and it is not this member's" {
		t.Fatalf("the operator's: %+v", got.Servers[1])
	}

	// What fleet control refuses stays refused, saying why.
	b := f.apply(t, newWallet(t), twoServers())
	f.fleet.set(func(f *fleet) { f.refuse = "no deployment has the id chat" })
	m, err = f.apps.Approve(f.ctx, "ops@open-pool.com", b.ID, [][]string{{"chat"}, {}})
	if err != nil {
		t.Fatal(err)
	}
	if m.Servers[0].Registration != types.Refused || m.Servers[0].Problem != "no deployment has the id chat" {
		t.Fatalf("%+v", m.Servers[0])
	}
	f.fleet.set(func(f *fleet) { f.refuse = "" })
	f.apps.RegisterWaiting(f.ctx)
	if got, _ := f.store.Member(f.ctx, m.ID); got.Servers[0].Registration != types.Refused {
		t.Fatalf("a refused server was tried again: %+v", got.Servers[0])
	}
}
