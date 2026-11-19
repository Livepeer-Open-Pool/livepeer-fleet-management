package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

const controlToken = "control-token"

// control is fleet control's Control API as the pool uses it to register
// members' servers: its deployments, and adding and reading servers.
type control struct {
	mu          sync.Mutex
	deployments []string
	servers     map[string]contracts.Server
	down        bool
	addsDown    bool // answers 503 to a new server, and everything else as usual
	added       int
	issued      int // credentials, replaced
	results     []contracts.TestResult
}

func (c *control) handler(t *testing.T) http.Handler {
	data, err := os.ReadFile("../../../../contracts/examples/valid/deployment.json")
	if err != nil {
		t.Fatal(err)
	}
	var example contracts.Deployment
	if err := json.Unmarshal(data, &example); err != nil {
		t.Fatal(err)
	}
	answer := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/deployments", func(w http.ResponseWriter, r *http.Request) {
		list := contracts.DeploymentList{Deployments: []contracts.Deployment{}}
		for _, id := range c.deployments {
			d := example
			d.ID = id
			list.Deployments = append(list.Deployments, d)
		}
		answer(w, http.StatusOK, list)
	})
	mux.HandleFunc("POST /v1/servers", func(w http.ResponseWriter, r *http.Request) {
		if c.addsDown {
			answer(w, http.StatusServiceUnavailable, contracts.Error{Error: "down"})
			return
		}
		var body contracts.NewServer
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			answer(w, http.StatusBadRequest, contracts.Error{Error: err.Error()})
			return
		}
		for _, d := range body.Deployments {
			if !strings.Contains(strings.Join(c.deployments, " "), d) {
				answer(w, http.StatusBadRequest, contracts.Error{Error: "no deployment has the id " + d})
				return
			}
		}
		if _, ok := c.servers[body.ID]; ok {
			answer(w, http.StatusConflict, contracts.Error{Error: "a server has the id " + body.ID + " already"})
			return
		}
		s := contracts.Server{ID: body.ID, OwnerID: body.OwnerID, Deployments: body.Deployments, Instances: []contracts.Instance{},
			CreatedAt: time.Now().UTC().Format(time.RFC3339)}
		for _, d := range body.Deployments {
			s.Instances = append(s.Instances, contracts.Instance{DeploymentID: d, Rotation: "probation"})
		}
		c.servers[body.ID] = s
		c.added++
		answer(w, http.StatusCreated, contracts.ServerCredential{Server: s, Credential: strings.Repeat("c", 64)})
	})
	mux.HandleFunc("POST /v1/servers/{id}/credential", func(w http.ResponseWriter, r *http.Request) {
		s, ok := c.servers[r.PathValue("id")]
		if !ok {
			answer(w, http.StatusNotFound, contracts.Error{Error: "no server has the id " + r.PathValue("id")})
			return
		}
		c.issued++
		credential := fmt.Sprintf("%064x", c.issued)
		answer(w, http.StatusOK, contracts.ServerCredential{Server: s, Credential: credential,
			AgentCommand: "docker run -e FLEET_CREDENTIAL=" + credential + " registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0"})
	})
	hold := func(w http.ResponseWriter, r *http.Request, change func(*contracts.Instance)) {
		s, ok := c.servers[r.PathValue("id")]
		for i := range s.Instances {
			if ok && s.Instances[i].DeploymentID == r.PathValue("deployment") {
				change(&s.Instances[i])
				answer(w, http.StatusOK, s.Instances[i])
				return
			}
		}
		answer(w, http.StatusNotFound, contracts.Error{Error: "no such instance"})
	}
	mux.HandleFunc("PUT /v1/servers/{id}/instances/{deployment}/hold", func(w http.ResponseWriter, r *http.Request) {
		var body contracts.InstanceHold
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			answer(w, http.StatusBadRequest, contracts.Error{Error: err.Error()})
			return
		}
		hold(w, r, func(in *contracts.Instance) { in.Hold, in.Rotation, in.Reason = true, body.Rotation, body.Reason })
	})
	mux.HandleFunc("DELETE /v1/servers/{id}/instances/{deployment}/hold", func(w http.ResponseWriter, r *http.Request) {
		hold(w, r, func(in *contracts.Instance) { in.Hold, in.Reason = false, "released by the operator" })
	})
	mux.HandleFunc("POST /v1/servers/{id}/retire", func(w http.ResponseWriter, r *http.Request) {
		s, ok := c.servers[r.PathValue("id")]
		if !ok {
			answer(w, http.StatusNotFound, contracts.Error{Error: "no server has the id " + r.PathValue("id")})
			return
		}
		s.Retiring = true
		c.servers[r.PathValue("id")] = s
		answer(w, http.StatusOK, s)
	})
	mux.HandleFunc("PUT /v1/servers/{id}/instances/{deployment}/capacity", func(w http.ResponseWriter, r *http.Request) {
		var body contracts.InstanceCapacity
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			answer(w, http.StatusBadRequest, contracts.Error{Error: err.Error()})
			return
		}
		s, ok := c.servers[r.PathValue("id")]
		for i := range s.Instances {
			if ok && s.Instances[i].DeploymentID == r.PathValue("deployment") {
				s.Instances[i].Capacity = body.Capacity
				answer(w, http.StatusOK, s.Instances[i])
				return
			}
		}
		answer(w, http.StatusNotFound, contracts.Error{Error: "this server is not assigned this deployment"})
	})
	mux.HandleFunc("PUT /v1/servers/{id}/deployments", func(w http.ResponseWriter, r *http.Request) {
		var body contracts.ServerDeployments
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			answer(w, http.StatusBadRequest, contracts.Error{Error: err.Error()})
			return
		}
		s, ok := c.servers[r.PathValue("id")]
		if !ok {
			answer(w, http.StatusNotFound, contracts.Error{Error: "no server has the id " + r.PathValue("id")})
			return
		}
		s.Deployments = body.Deployments
		// One instance for each deployment: those it keeps, and new ones on probation.
		instances := []contracts.Instance{}
		for _, d := range body.Deployments {
			in := contracts.Instance{DeploymentID: d, Rotation: "probation"}
			for _, kept := range s.Instances {
				if kept.DeploymentID == d {
					in = kept
				}
			}
			instances = append(instances, in)
		}
		s.Instances = instances
		c.servers[r.PathValue("id")] = s
		answer(w, http.StatusOK, s)
	})
	mux.HandleFunc("GET /v1/servers/{id}/test-results", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := c.servers[r.PathValue("id")]; !ok {
			answer(w, http.StatusNotFound, contracts.Error{Error: "no server has the id " + r.PathValue("id")})
			return
		}
		list := contracts.TestResultList{Results: []contracts.TestResult{}}
		for _, result := range c.results {
			if result.ServerID == r.PathValue("id") {
				list.Results = append(list.Results, result)
			}
		}
		answer(w, http.StatusOK, list)
	})
	mux.HandleFunc("GET /v1/servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		s, ok := c.servers[r.PathValue("id")]
		if !ok {
			answer(w, http.StatusNotFound, contracts.Error{Error: "no server has the id " + r.PathValue("id")})
			return
		}
		answer(w, http.StatusOK, s)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		switch {
		case c.down:
			answer(w, http.StatusServiceUnavailable, contracts.Error{Error: "down"})
		case r.Header.Get("Authorization") != "Bearer "+controlToken:
			answer(w, http.StatusUnauthorized, contracts.Error{Error: "the request carries no valid token"})
		default:
			mux.ServeHTTP(w, r)
		}
	})
}

func (c *control) set(change func(*control)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	change(c)
}

func startControl(t *testing.T) (*control, runtime.Fleet) {
	t.Helper()
	c := &control{deployments: []string{"chat", "transcribe"}, servers: map[string]contracts.Server{}}
	srv := httptest.NewServer(c.handler(t))
	t.Cleanup(srv.Close)
	return c, runtime.Fleet{API: srv.URL + "/", Token: controlToken, HTTP: srv.Client()}
}

func TestTheFleetClientRegistersServersThroughTheControlAPI(t *testing.T) {
	ctx := context.Background()
	c, fleet := startControl(t)

	if got, err := fleet.Deployments(ctx); err != nil || !reflect.DeepEqual(got, []string{"chat", "transcribe"}) {
		t.Fatalf("deployments: %v, %v", got, err)
	}
	if err := fleet.AddServer(ctx, "5b0e7d2a91c4-1", "member:5b0e7d2a91c4", []string{"chat"}); err != nil {
		t.Fatal(err)
	}
	if err := fleet.AddServer(ctx, "5b0e7d2a91c4-2", "member:5b0e7d2a91c4", nil); err != nil {
		t.Fatalf("with no deployments: %v", err)
	}
	if got := c.servers["5b0e7d2a91c4-1"]; got.OwnerID != "member:5b0e7d2a91c4" || !reflect.DeepEqual(got.Deployments, []string{"chat"}) {
		t.Fatalf("%+v", got)
	}
	if owner, err := fleet.ServerOwner(ctx, "5b0e7d2a91c4-1"); err != nil || owner != "member:5b0e7d2a91c4" {
		t.Fatalf("owner: %q, %v", owner, err)
	}

	// Fleet control's answers, as the service tells them apart.
	if err := fleet.AddServer(ctx, "5b0e7d2a91c4-1", "member:5b0e7d2a91c4", nil); !errors.Is(err, types.ErrServerExists) {
		t.Fatalf("again: %v", err)
	}
	err := fleet.AddServer(ctx, "5b0e7d2a91c4-3", "member:5b0e7d2a91c4", []string{"paint"})
	var refusal types.Refusal
	if !errors.As(err, &refusal) || refusal.Reason != "no deployment has the id paint" {
		t.Fatalf("an unknown deployment: %v", err)
	}
	c.set(func(c *control) { c.down = true })
	for name, err := range map[string]error{
		"deployments": func() error { _, err := fleet.Deployments(ctx); return err }(),
		"add":         fleet.AddServer(ctx, "5b0e7d2a91c4-3", "member:5b0e7d2a91c4", nil),
		"owner":       func() error { _, err := fleet.ServerOwner(ctx, "5b0e7d2a91c4-1"); return err }(),
	} {
		if err == nil || errors.As(err, &refusal) || errors.Is(err, types.ErrServerExists) {
			t.Errorf("%s while down: %v", name, err)
		}
	}
	bad := fleet
	bad.Token = "wrong"
	c.set(func(c *control) { c.down = false })
	if err := bad.AddServer(ctx, "5b0e7d2a91c4-3", "member:5b0e7d2a91c4", nil); err == nil || errors.As(err, &refusal) {
		t.Fatalf("a wrong token is not the member's problem: %v", err)
	}
}

func TestTheFleetClientReadsAServerAndReplacesItsCredential(t *testing.T) {
	ctx := context.Background()
	c, fleet := startControl(t)
	if err := fleet.AddServer(ctx, "5b0e7d2a91c4-1", "member:5b0e7d2a91c4", []string{"chat"}); err != nil {
		t.Fatal(err)
	}
	result := contracts.TestResult{ID: strings.Repeat("1", 32), ServerID: "5b0e7d2a91c4-1", DeploymentID: "chat",
		At: "2026-11-07T12:00:00Z", OK: true, LatencyMs: 120}
	c.set(func(c *control) { c.results = []contracts.TestResult{result} })

	s, err := fleet.Server(ctx, "5b0e7d2a91c4-1")
	if err != nil || s.OwnerID != "member:5b0e7d2a91c4" || len(s.Instances) != 1 || s.Instances[0].Rotation != "probation" {
		t.Fatalf("%+v, %v", s, err)
	}
	results, err := fleet.TestResults(ctx, "5b0e7d2a91c4-1")
	if err != nil || !reflect.DeepEqual(results.Results, []contracts.TestResult{result}) {
		t.Fatalf("%+v, %v", results, err)
	}
	credential, command, err := fleet.ReplaceCredential(ctx, "5b0e7d2a91c4-1")
	if err != nil || credential != fmt.Sprintf("%064x", 1) || command != "docker run -e FLEET_CREDENTIAL="+credential+" registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0" {
		t.Fatalf("%q, %q, %v", credential, command, err)
	}

	var missing types.NotFound
	for name, err := range map[string]error{
		"server":       func() error { _, err := fleet.Server(ctx, "nobody-1"); return err }(),
		"test results": func() error { _, err := fleet.TestResults(ctx, "nobody-1"); return err }(),
		"credential":   func() error { _, _, err := fleet.ReplaceCredential(ctx, "nobody-1"); return err }(),
	} {
		if !errors.As(err, &missing) {
			t.Errorf("%s of a server fleet control does not have: %v", name, err)
		}
	}
	c.set(func(c *control) { c.down = true })
	if _, _, err := fleet.ReplaceCredential(ctx, "5b0e7d2a91c4-1"); err == nil || errors.As(err, &missing) {
		t.Fatalf("down: %v", err)
	}
}

func TestTheFleetClientHoldsAnInstanceOutAndReleasesIt(t *testing.T) {
	ctx := context.Background()
	c, fleet := startControl(t)
	if err := fleet.AddServer(ctx, "5b0e7d2a91c4-1", "member:5b0e7d2a91c4", []string{"chat"}); err != nil {
		t.Fatal(err)
	}
	if err := fleet.HoldOut(ctx, "5b0e7d2a91c4-1", "chat", "member banned: Returned garbage."); err != nil {
		t.Fatal(err)
	}
	c.set(func(c *control) {
		if in := c.servers["5b0e7d2a91c4-1"].Instances[0]; !in.Hold || in.Rotation != "out" || in.Reason != "member banned: Returned garbage." {
			t.Errorf("held: %+v", in)
		}
	})
	got, err := fleet.Instances(ctx, "5b0e7d2a91c4-1")
	if err != nil || !reflect.DeepEqual(got, []types.Instance{{Deployment: "chat", Held: true, Reason: "member banned: Returned garbage."}}) {
		t.Fatalf("%+v, %v", got, err)
	}
	if err := fleet.Release(ctx, "5b0e7d2a91c4-1", "chat"); err != nil {
		t.Fatal(err)
	}
	if got, _ := fleet.Instances(ctx, "5b0e7d2a91c4-1"); got[0].Held {
		t.Fatalf("still held: %+v", got)
	}
	var missing types.NotFound
	if err := fleet.HoldOut(ctx, "nobody-1", "chat", "x"); !errors.As(err, &missing) {
		t.Fatalf("an unknown server: %v", err)
	}
	if _, err := fleet.Instances(ctx, "nobody-1"); !errors.As(err, &missing) {
		t.Fatalf("an unknown server's instances: %v", err)
	}
}

func TestTheFleetClientRetiresAServer(t *testing.T) {
	ctx := context.Background()
	c, fleet := startControl(t)
	if err := fleet.AddServer(ctx, "5b0e7d2a91c4-1", "member:5b0e7d2a91c4", []string{"chat"}); err != nil {
		t.Fatal(err)
	}
	if err := fleet.Retire(ctx, "5b0e7d2a91c4-1"); err != nil {
		t.Fatal(err)
	}
	c.set(func(c *control) {
		if !c.servers["5b0e7d2a91c4-1"].Retiring {
			t.Error("fleet control was not told to retire it")
		}
	})
	var missing types.NotFound
	if err := fleet.Retire(ctx, "nobody-1"); !errors.As(err, &missing) {
		t.Fatalf("an unknown server: %v", err)
	}
}
