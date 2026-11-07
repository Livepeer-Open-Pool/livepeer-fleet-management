package store_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

// withMember opens a store with Alice approved, her two servers registering.
func withMember(t *testing.T) (*store.Store, types.Member) {
	t.Helper()
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	a := application("aaaaaaaaaaaa", alice, noon)
	if err := s.AddApplication(ctx, a); err != nil {
		t.Fatal(err)
	}
	m, err := s.Approve(ctx, a.ID, member("111111111111", a), noon, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s, m
}

func request(id, memberID, label string, at time.Time) types.ServerRequest {
	return types.ServerRequest{ID: id, MemberID: memberID, Status: types.Pending, CreatedAt: at,
		Server: types.ServerSpec{Label: label, GPUs: []types.GPU{{Model: "NVIDIA RTX 4090", Count: 1}}}}
}

func TestAServerRequestIsKeptAndOneWaitsPerLabel(t *testing.T) {
	ctx := context.Background()
	s, m := withMember(t)
	third := request("cccccccccccc", m.ID, "third", noon.Add(time.Hour))
	if err := s.AddServerRequest(ctx, third); err != nil {
		t.Fatal(err)
	}
	if got, err := s.ServerRequest(ctx, third.ID); err != nil || !reflect.DeepEqual(got, third) {
		t.Fatalf("got  %+v, %v\nwant %+v", got, err, third)
	}
	if err := s.AddServerRequest(ctx, request("dddddddddddd", m.ID, "third", noon.Add(2*time.Hour))); !is[types.Conflict](err) {
		t.Fatalf("a second waiting request for one label: %v", err)
	}
	fourth := request("eeeeeeeeeeee", m.ID, "fourth", noon.Add(3*time.Hour))
	if err := s.AddServerRequest(ctx, fourth); err != nil {
		t.Fatal(err)
	}
	if all, err := s.ServerRequests(ctx, types.Pending, m.ID); err != nil || len(all) != 2 || all[0].ID != fourth.ID {
		t.Fatalf("newest first: %+v, %v", all, err)
	}
	if none, err := s.ServerRequests(ctx, "", "222222222222"); err != nil || len(none) != 0 {
		t.Fatalf("another member's: %+v, %v", none, err)
	}
	if _, err := s.ServerRequest(ctx, "ffffffffffff"); !is[types.NotFound](err) {
		t.Fatalf("an unknown id: %v", err)
	}
}

func TestApprovingARequestAddsTheMembersNextServer(t *testing.T) {
	ctx := context.Background()
	s, m := withMember(t)
	third := request("cccccccccccc", m.ID, "third", noon.Add(time.Hour))
	if err := s.AddServerRequest(ctx, third); err != nil {
		t.Fatal(err)
	}
	got, err := s.ApproveServerRequest(ctx, third.ID, []string{"chat"}, noon.Add(2*time.Hour), nil)
	want := types.MemberServer{ID: m.ID + "-3", MemberID: m.ID, Label: "third", GPUs: third.Server.GPUs, Deployments: []string{"chat"},
		Registration: types.Registering}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v, %v\nwant %+v", got, err, want)
	}
	decided, _ := s.ServerRequest(ctx, third.ID)
	if decided.Status != types.Approved || decided.ServerID != want.ID || !decided.DecidedAt.Equal(noon.Add(2*time.Hour)) {
		t.Fatalf("the request: %+v", decided)
	}
	if after, _ := s.Member(ctx, m.ID); len(after.Servers) != 3 || after.Servers[2].ID != want.ID {
		t.Fatalf("her servers: %+v", after.Servers)
	}
	if one, err := s.Server(ctx, want.ID); err != nil || !reflect.DeepEqual(one, want) {
		t.Fatalf("one server: %+v, %v", one, err)
	}
	if _, err := s.Server(ctx, "nobody-1"); !is[types.NotFound](err) {
		t.Fatalf("an unknown server: %v", err)
	}
	if _, err := s.ApproveServerRequest(ctx, third.ID, nil, noon, nil); !is[types.Conflict](err) {
		t.Fatalf("approved twice: %v", err)
	}
	if _, err := s.DeclineServerRequest(ctx, third.ID, "No.", noon, nil); !is[types.Conflict](err) {
		t.Fatalf("declined once approved: %v", err)
	}

	// A request for a label the member has since given a server is refused,
	// and changes nothing.
	again := request("dddddddddddd", m.ID, "big", noon.Add(3*time.Hour))
	if err := s.AddServerRequest(ctx, again); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApproveServerRequest(ctx, again.ID, nil, noon.Add(4*time.Hour), nil); !is[types.Conflict](err) {
		t.Fatalf("a second server labelled big: %v", err)
	}
	if still, _ := s.ServerRequest(ctx, again.ID); still.Status != types.Pending {
		t.Fatalf("%+v", still)
	}
}

func TestADeclinedRequestSaysWhy(t *testing.T) {
	ctx := context.Background()
	s, m := withMember(t)
	third := request("cccccccccccc", m.ID, "third", noon.Add(time.Hour))
	if err := s.AddServerRequest(ctx, third); err != nil {
		t.Fatal(err)
	}
	got, err := s.DeclineServerRequest(ctx, third.ID, "One 4090 is too few.", noon.Add(2*time.Hour), nil)
	if err != nil || got.Status != types.Declined || got.Reason != "One 4090 is too few." || got.ServerID != "" {
		t.Fatalf("%+v, %v", got, err)
	}
	// The label is free to ask for again.
	if err := s.AddServerRequest(ctx, request("dddddddddddd", m.ID, "third", noon.Add(3*time.Hour))); err != nil {
		t.Fatal(err)
	}
}
