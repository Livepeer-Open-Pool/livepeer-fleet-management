package runtime_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
)

const draft = `{"display_name":"Alice","servers":[
	{"label":"big","gpus":[{"model":"NVIDIA RTX 4090","count":2}]},
	{"label":"small","gpus":[{"model":"NVIDIA RTX 3060","count":1}]}]}`

// applicant is a wallet signed in to the pool.
type applicant struct {
	address, session string
	sign             func(message string) string
}

func newApplicant(t *testing.T, p pool) applicant {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	address := crypto.PubkeyToAddress(key.PublicKey).Hex()
	token, _ := p.tokens.Issue(session.Wallet, address)
	return applicant{address: address, session: token, sign: func(message string) string {
		sig, err := crypto.Sign(accounts.TextHash([]byte(message)), key)
		if err != nil {
			t.Fatal(err)
		}
		sig[crypto.RecoveryIDOffset] += 27
		return hexutil.Encode(sig)
	}}
}

// apply fetches the message for the draft, signs it and applies.
func apply(t *testing.T, p pool, a applicant) contracts.Application {
	t.Helper()
	var m contracts.ApplicationMessage
	if code := call(t, http.MethodPost, p.url+"/v1/applications/message", a.session, draft, &m); code != http.StatusOK {
		t.Fatalf("message: %d", code)
	}
	var d contracts.ApplicationDraft
	if err := json.Unmarshal([]byte(draft), &d); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(contracts.NewApplication{DisplayName: d.DisplayName, Servers: d.Servers, Signature: a.sign(m.Message)})
	var app contracts.Application
	if code := call(t, http.MethodPost, p.url+"/v1/applications", a.session, string(body), &app); code != http.StatusCreated {
		t.Fatalf("apply: %d %+v", code, app)
	}
	return app
}

func publishTerms(t *testing.T, p pool) {
	t.Helper()
	if code := call(t, http.MethodPost, p.url+"/v1/terms", p.operator, `{"scope":"global","body":"Be good."}`, nil); code != http.StatusOK {
		t.Fatalf("terms: %d", code)
	}
}

func TestAWalletAppliesWithTheTermsSigned(t *testing.T) {
	p := serve(t)
	alice := newApplicant(t, p)
	var refusal contracts.Error
	if code := call(t, http.MethodPost, p.url+"/v1/applications/message", alice.session, draft, &refusal); code != http.StatusConflict {
		t.Fatalf("before the terms: %d %+v", code, refusal)
	}
	publishTerms(t, p)

	app := apply(t, p, alice)
	if app.Address != alice.address || app.Status != "pending" || len(app.Servers) != 2 || len(app.Terms) != 1 ||
		app.Terms[0].Version != 1 || !strings.Contains(app.Message, "- big: 2 x NVIDIA RTX 4090\n") || app.DecidedAt != "" {
		t.Fatalf("%+v", app)
	}
	if len(p.mail.sent) != 1 || !strings.Contains(p.mail.sent[0], "/applications/"+app.ID+"?region=us-east") {
		t.Fatalf("mailed %q", p.mail.sent)
	}
	var mine contracts.ApplicationList
	if code := call(t, http.MethodGet, p.url+"/v1/me/applications", alice.session, "", &mine); code != http.StatusOK ||
		len(mine.Applications) != 1 || mine.Applications[0].ID != app.ID {
		t.Fatalf("hers: %d %+v", code, mine)
	}
	if code := call(t, http.MethodPost, p.url+"/v1/applications/message", alice.session, draft, &refusal); code != http.StatusConflict {
		t.Fatalf("while one waits: %d %+v", code, refusal)
	}

	// A signature over something else is refused, and so is a body that is
	// not an application.
	bob := newApplicant(t, p)
	body := strings.Replace(draft, `}]}]}`, `}]}],"signature":"`+bob.sign("hello")+`"}`, 1)
	if code := call(t, http.MethodPost, p.url+"/v1/applications", bob.session, body, &refusal); code != http.StatusConflict {
		t.Fatalf("a signature over other text: %d %+v", code, refusal)
	}
	if code := call(t, http.MethodPost, p.url+"/v1/applications/message", bob.session, strings.Replace(draft, `"big"`, `"big\nGlobal"`, 1),
		&refusal); code != http.StatusBadRequest {
		t.Fatalf("a label on two lines: %d %+v", code, refusal)
	}
	twice := strings.Replace(draft, `"small"`, `"big"`, 1)
	if code := call(t, http.MethodPost, p.url+"/v1/applications/message", bob.session, twice, &refusal); code != http.StatusBadRequest {
		t.Fatalf("one label twice: %d %+v", code, refusal)
	}

	// Only a signed-in wallet applies: not the operator, and not anyone.
	for _, token := range []string{"", p.operator} {
		for _, path := range []string{"/v1/applications/message", "/v1/applications"} {
			if code := call(t, http.MethodPost, p.url+path, token, draft, &refusal); code != http.StatusUnauthorized {
				t.Errorf("%s with %q: %d", path, token, code)
			}
		}
		if code := call(t, http.MethodGet, p.url+"/v1/me/applications", token, "", &refusal); code != http.StatusUnauthorized {
			t.Errorf("their applications with %q: %d", token, code)
		}
	}
}

func TestTheOperatorRejectsOrApprovesApplications(t *testing.T) {
	p := serve(t)
	publishTerms(t, p)
	alice, bob := newApplicant(t, p), newApplicant(t, p)
	hers, his := apply(t, p, alice), apply(t, p, bob)

	var refusal contracts.Error
	for _, token := range []string{"", alice.session} {
		if code := call(t, http.MethodGet, p.url+"/v1/applications", token, "", &refusal); code != http.StatusUnauthorized {
			t.Errorf("list with %q: %d", token, code)
		}
		if code := call(t, http.MethodPost, p.url+"/v1/applications/"+hers.ID+"/approve", token, `{"servers":[]}`, &refusal); code !=
			http.StatusUnauthorized {
			t.Errorf("approve with %q: %d", token, code)
		}
	}
	var list contracts.ApplicationList
	if code := call(t, http.MethodGet, p.url+"/v1/applications?status=pending", p.operator, "", &list); code != http.StatusOK ||
		len(list.Applications) != 2 {
		t.Fatalf("pending: %d %+v", code, list)
	}
	if code := call(t, http.MethodGet, p.url+"/v1/applications?status=withdrawn", p.operator, "", &refusal); code != http.StatusBadRequest {
		t.Fatalf("an unknown status: %d", code)
	}
	var one contracts.Application
	if code := call(t, http.MethodGet, p.url+"/v1/applications/"+hers.ID, p.operator, "", &one); code != http.StatusOK || one.ID != hers.ID {
		t.Fatalf("one: %d %+v", code, one)
	}
	if code := call(t, http.MethodGet, p.url+"/v1/applications/000000000000", p.operator, "", &refusal); code != http.StatusNotFound {
		t.Fatalf("an unknown one: %d", code)
	}

	// Bob is turned down, and reads why.
	if code := call(t, http.MethodPost, p.url+"/v1/applications/"+his.ID+"/reject", p.operator, `{"reason":" "}`, &refusal); code !=
		http.StatusBadRequest {
		t.Fatalf("a blank reason: %d", code)
	}
	if code := call(t, http.MethodPost, p.url+"/v1/applications/"+his.ID+"/reject", p.operator, `{"reason":"Not yet."}`, &one); code !=
		http.StatusOK || one.Status != "rejected" || one.Reason != "Not yet." || one.DecidedAt == "" {
		t.Fatalf("rejected: %d %+v", code, one)
	}
	if code := call(t, http.MethodPost, p.url+"/v1/applications/"+his.ID+"/reject", p.operator, `{"reason":"Again."}`, &refusal); code !=
		http.StatusConflict {
		t.Fatalf("rejected twice: %d", code)
	}
	var his2 contracts.ApplicationList
	if call(t, http.MethodGet, p.url+"/v1/me/applications", bob.session, "", &his2); his2.Applications[0].Reason != "Not yet." {
		t.Fatalf("bob reads %+v", his2)
	}

	// Alice is approved once fleet control can check the deployments.
	approve := p.url + "/v1/applications/" + hers.ID + "/approve"
	for body, want := range map[string]int{
		`{"servers":[{"deployments":["chat"]}]}`:                            http.StatusBadRequest,
		`{"servers":[{"deployments":["paint"]},{"deployments":[]}]}`:        http.StatusBadRequest,
		`{"servers":[{"deployments":["Chat Bot"]},{"deployments":[]}]}`:     http.StatusBadRequest,
		`{"servers":[{"deployments":["chat"]},{"deployments":[]}]}` + "\n{": http.StatusBadRequest,
	} {
		if code := call(t, http.MethodPost, approve, p.operator, body, &refusal); code != want {
			t.Errorf("%s: %d %+v, want %d", body, code, refusal, want)
		}
	}
	p.control.set(func(c *control) { c.down = true })
	if code := call(t, http.MethodPost, approve, p.operator, `{"servers":[{"deployments":["chat"]},{"deployments":[]}]}`, &refusal); code !=
		http.StatusServiceUnavailable {
		t.Fatalf("fleet control down: %d %+v", code, refusal)
	}
	p.control.set(func(c *control) { c.down = false })
	var m contracts.Member
	if code := call(t, http.MethodPost, approve, p.operator, `{"servers":[{"deployments":["chat"]},{"deployments":[]}]}`, &m); code !=
		http.StatusOK {
		t.Fatalf("approve: %d %+v", code, m)
	}
	if m.Address != alice.address || m.Status != "active" || len(m.Servers) != 2 || m.Servers[0].ID != m.ID+"-1" ||
		m.Servers[0].Registration != "registered" || m.Servers[0].Deployments[0] != "chat" || m.Servers[1].Registration != "registered" {
		t.Fatalf("%+v", m)
	}
	// Fleet control has her servers as hers, the first on probation for chat.
	p.control.set(func(c *control) {
		s := c.servers[m.ID+"-1"]
		if s.OwnerID != "member:"+m.ID || len(s.Instances) != 1 || s.Instances[0].Rotation != "probation" {
			t.Errorf("in fleet control: %+v", s)
		}
	})
	if code := call(t, http.MethodPost, approve, p.operator, `{"servers":[{"deployments":[]},{"deployments":[]}]}`, &refusal); code !=
		http.StatusConflict {
		t.Fatalf("approved twice: %d", code)
	}
}
