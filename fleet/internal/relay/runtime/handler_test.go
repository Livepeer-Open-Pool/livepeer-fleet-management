package runtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
)

// seen is what a server received.
type seen struct {
	Method, Path, Query, Body string
	Header                    http.Header
}

// broken is a tunnel on which no stream opens.
type broken struct{}

func (broken) Open(context.Context) (net.Conn, error) { return nil, errors.New("tunnel broken") }

func TestAnUnknownDeploymentIsNotFound(t *testing.T) {
	runner, _, _ := relayWithServers(t)
	resp, err := http.Get(runner + "/d/nope/x")
	if err != nil {
		t.Fatal(err)
	}
	assertError(t, resp, http.StatusNotFound)
}

func TestAServerWhoseTunnelFailsIsABadGateway(t *testing.T) {
	runner, _, fleet := relayWithServers(t)
	fleet.Connect("gpu-1", broken{})
	req, _ := http.NewRequest(http.MethodGet, runner+"/d/gpu/x", nil)
	req.Header.Set("Livepeer-Session-Id", "s1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	assertError(t, resp, http.StatusBadGateway)
}

func TestHealthz(t *testing.T) {
	runner, _, _ := relayWithServers(t)
	resp, err := http.Get(runner + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d", resp.StatusCode)
	}
}

func assertError(t *testing.T, resp *http.Response, status int) {
	t.Helper()
	defer resp.Body.Close()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.Error == "" {
		t.Errorf("want a JSON error body, got %v", err)
	}
	if resp.StatusCode != status {
		t.Fatalf("want %d, got %d", status, resp.StatusCode)
	}
}
func received(t *testing.T, got chan seen) seen {
	t.Helper()
	select {
	case s := <-got:
		return s
	case <-time.After(2 * time.Second):
		t.Fatal("the request never reached the app")
		return seen{}
	}
}
