package service_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	ledgertypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	peopletypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/public/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/public/types"
)

var (
	firstDay = time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC) // a Monday
	week1    = ledgertypes.WindowOf(firstDay)
	week2    = ledgertypes.WindowOf(firstDay.AddDate(0, 0, 7))
	week3    = ledgertypes.WindowOf(firstDay.AddDate(0, 0, 14)) // still open
)

type fleet struct {
	deployments []types.Deployment
	servers     []types.FleetServer
	err         error
}

func (f fleet) Deployments(context.Context) ([]types.Deployment, error) { return f.deployments, f.err }
func (f fleet) Servers(context.Context) ([]types.FleetServer, error)    { return f.servers, f.err }

func member(id, name, status string) peopletypes.Member {
	return peopletypes.Member{ID: id, Address: "0x" + id + "0000000000000000000000000000", DisplayName: name, Status: status}
}

func line(owner, usage, wei string) ledgertypes.Line {
	return ledgertypes.Line{OwnerID: owner, UsageUSD: usage, PaymentWei: wei, Paid: owner != "operator"}
}

// The pool as these tests see it: Alice and Bob active, Mallory banned; two
// weeks closed and a third open.
func pool() *service.Public {
	batches := map[time.Time]ledgertypes.Batch{
		week1.Start: {Lines: []ledgertypes.Line{line("member:a11ce0000001", "0.3", "300"), line("member:b0b000000002", "0.1", "100"),
			line("operator", "0.5", "500")}},
		week2.Start: {Lines: []ledgertypes.Line{line("member:b0b000000002", "0.4", "400"), line("member:3a11043e0003", "0.9", "900")}},
	}
	return &service.Public{
		Region: "us-east", RegionName: "US East", CountsFrom: firstDay,
		Settings: func(context.Context) (string, bool, error) { return "0.15", true, nil },
		Terms: func(context.Context) ([]peopletypes.Terms, error) {
			return []peopletypes.Terms{{Scope: peopletypes.Global, Version: 2}}, nil
		},
		Members: func(context.Context) ([]peopletypes.Member, error) {
			return []peopletypes.Member{member("a11ce0000001", "Alice", peopletypes.Active), member("b0b000000002", "Bob", peopletypes.Active),
				member("3a11043e0003", "Mallory", peopletypes.Banned)}, nil
		},
		Weeks: func(context.Context) ([]ledgertypes.WindowSummary, error) {
			return []ledgertypes.WindowSummary{{Window: week1, ClosedAt: week2.Start}, {Window: week2, ClosedAt: week3.Start}, {Window: week3}}, nil
		},
		Batch: func(_ context.Context, w ledgertypes.Window) (ledgertypes.Batch, error) {
			b, ok := batches[w.Start]
			if !ok {
				return ledgertypes.Batch{}, ledgertypes.ErrNotClosed
			}
			return b, nil
		},
	}
}

func TestTheFactsAreTheRegionsTermsOfPayout(t *testing.T) {
	facts, err := pool().Facts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := types.Facts{Region: "us-east", RegionName: "US East", Commission: "0.15", BatchesNeedApproval: true, CountsFrom: firstDay,
		Applying: true, Members: 2}
	if facts != want {
		t.Fatalf("got %+v, want %+v", facts, want)
	}
}

func TestNoOneAppliesWhereNoTermsArePublished(t *testing.T) {
	p := pool()
	p.Terms = func(context.Context) ([]peopletypes.Terms, error) { return []peopletypes.Terms{}, nil }
	facts, err := p.Facts(context.Background())
	if err != nil || facts.Applying {
		t.Fatalf("applying with no terms: %+v, %v", facts, err)
	}
}

func TestEachDeploymentCountsTheServersServingItInRotation(t *testing.T) {
	p := pool()
	in := func(d string) types.FleetInstance { return types.FleetInstance{DeploymentID: d, Rotation: "in"} }
	p.Fleet = fleet{
		deployments: []types.Deployment{{ID: "image", PriceUSD: "0.002", PriceUnit: "request"}, {ID: "chat", PriceUSD: "0.5", PriceUnit: "hour"}},
		servers: []types.FleetServer{
			{Instances: []types.FleetInstance{in("chat"), in("image")}},
			{Instances: []types.FleetInstance{in("chat"), {DeploymentID: "image", Rotation: "probation"}}},
			{Instances: []types.FleetInstance{{DeploymentID: "chat", Rotation: "out"}}},
			{Retiring: true, Instances: []types.FleetInstance{in("chat")}},
		},
	}
	got, err := p.Deployments(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []types.Deployment{{ID: "chat", PriceUSD: "0.5", PriceUnit: "hour", Servers: 2}, {ID: "image", PriceUSD: "0.002", PriceUnit: "request", Servers: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestDeploymentsFailWhenFleetControlDoesNot(t *testing.T) {
	p := pool()
	p.Fleet = fleet{err: errors.New("connection refused")}
	if _, err := p.Deployments(context.Background()); !errors.Is(err, service.ErrFleetUnavailable) {
		t.Fatalf("got %v, want ErrFleetUnavailable", err)
	}
}

func TestTheLeaderboardForAllTimeAddsUpEveryClosedWeek(t *testing.T) {
	board, err := pool().Leaderboard(context.Background(), types.AllTime)
	if err != nil {
		t.Fatal(err)
	}
	// Bob: 100 + 400 wei over two weeks; Alice: 300 in one. Mallory is banned
	// and the operator is no member, so neither is shown.
	want := types.Leaderboard{Period: types.AllTime, Leaders: []types.Leader{
		{DisplayName: "Bob", Address: "0xb0b0000000020000000000000000000000000000", EarnedWei: "500", UsageUSD: "0.5", Weeks: 2},
		{DisplayName: "Alice", Address: "0xa11ce00000010000000000000000000000000000", EarnedWei: "300", UsageUSD: "0.3", Weeks: 1},
	}}
	if !reflect.DeepEqual(board, want) {
		t.Fatalf("got %+v, want %+v", board, want)
	}
}

func TestTheLeaderboardForLastWeekIsTheLatestClosedWeek(t *testing.T) {
	board, err := pool().Leaderboard(context.Background(), types.LastWeek)
	if err != nil {
		t.Fatal(err)
	}
	want := types.Leaderboard{Period: types.LastWeek, WeekStart: week2.Start, Leaders: []types.Leader{
		{DisplayName: "Bob", Address: "0xb0b0000000020000000000000000000000000000", EarnedWei: "400", UsageUSD: "0.4", Weeks: 1},
	}}
	if !reflect.DeepEqual(board, want) {
		t.Fatalf("got %+v, want %+v", board, want)
	}
}

func TestTheLeaderboardIsEmptyBeforeAnyWeekCloses(t *testing.T) {
	p := pool()
	p.Weeks = func(context.Context) ([]ledgertypes.WindowSummary, error) {
		return []ledgertypes.WindowSummary{{Window: week1}}, nil
	}
	for _, period := range []string{types.LastWeek, types.AllTime} {
		board, err := p.Leaderboard(context.Background(), period)
		if err != nil || len(board.Leaders) != 0 || !board.WeekStart.IsZero() {
			t.Fatalf("%s: %+v, %v", period, board, err)
		}
	}
}

func TestTheLeaderboardRefusesAPeriodItDoesNotKnow(t *testing.T) {
	_, err := pool().Leaderboard(context.Background(), "yesterday")
	var refusal types.Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("got %v, want a refusal", err)
	}
}
