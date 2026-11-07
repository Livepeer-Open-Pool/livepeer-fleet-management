package store_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

func redemption(id string, settled time.Time) types.Redemption {
	return types.Redemption{TicketID: "0x" + strings.Repeat(id, 130/len(id)), NodeID: "us-east-1", FaceValueWei: "400000000000",
		Sender: "0x1111111111111111111111111111111111111111", Recipient: "0x2222222222222222222222222222222222222222",
		TxHash: "0x" + strings.Repeat("cd", 32), SettledAt: settled}
}

func TestKeepsOneCopyOfEachRedemptionInTheWindowItSettledIn(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	rs := []types.Redemption{redemption("a", monday.Add(time.Hour)), redemption("b", monday.Add(-time.Second))}
	if added, err := s.BookRedemptions(ctx, rs); err != nil || added != 2 {
		t.Fatalf("got %d, %v", added, err)
	}
	if added, err := s.BookRedemptions(ctx, rs); err != nil || added != 0 {
		t.Fatalf("the same redemptions again: got %d, %v", added, err)
	}
	if got, err := s.Redemptions(ctx, types.WindowOf(monday)); err != nil || len(got) != 1 || got[0] != rs[0] {
		t.Fatalf("this week: got %+v, %v", got, err)
	}
	if got, _ := s.Redemptions(ctx, types.WindowOf(monday.Add(-time.Second))); len(got) != 1 || got[0] != rs[1] {
		t.Fatalf("the week before: got %+v", got)
	}
}

func TestBooksALateRedemptionInTheWindowStillOpen(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	week := types.WindowOf(monday)
	if err := closeWindow(ctx, s, week, week.End.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	late := redemption("c", monday.Add(time.Hour))
	if _, err := s.BookRedemptions(ctx, []types.Redemption{late}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Redemptions(ctx, types.WindowOf(week.End)); len(got) != 1 || got[0] != late {
		t.Fatalf("the week still open: got %+v", got)
	}
}
