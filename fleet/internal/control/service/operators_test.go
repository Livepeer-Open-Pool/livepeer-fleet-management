package service_test

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// Each person who operates the fleet has a token of their own: fleet control
// makes it, gives it once, and knows it afterwards only by its hash.
func TestAnOperatorsTokenIsGivenOnceAndKnownByItsHash(t *testing.T) {
	c, _ := control(t)
	ctx := context.Background()
	alice, token, err := c.AddOperator(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if alice.Name != "alice" || !alice.CreatedAt.Equal(c.Now()) || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(token) {
		t.Fatalf("alice: %+v, token %q", alice, token)
	}
	if name, err := c.OperatorByToken(ctx, hash(token)); err != nil || name != "alice" {
		t.Fatalf("whose token it is: %q, %v", name, err)
	}
	if _, err := c.OperatorByToken(ctx, hash("not a token")); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a token nobody has: %v", err)
	}
	_, bobs, _ := c.AddOperator(ctx, "bob")
	if bobs == token {
		t.Fatal("two operators were given one token")
	}
	list, err := c.Operators(ctx)
	if err != nil || len(list) != 2 || list[0].Name != "alice" || list[1].Name != "bob" {
		t.Fatalf("the operators, by name: %+v, %v", list, err)
	}
}

func TestAnOperatorsNameIsTheirsAlone(t *testing.T) {
	c, _ := control(t)
	ctx := context.Background()
	if _, _, err := c.AddOperator(ctx, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.AddOperator(ctx, "alice"); !errors.Is(err, store.ErrExists) {
		t.Fatalf("a second alice: %v", err)
	}
	// The owner is whoever holds the token in the config file.
	if _, _, err := c.AddOperator(ctx, types.Owner); !errors.Is(err, service.ErrInvalidOperator) {
		t.Fatalf("an operator named as the owner is: %v", err)
	}
	for _, name := range []string{"", "Alice", "has space", "-starts-with-a-dash"} {
		if _, _, err := c.AddOperator(ctx, name); !errors.Is(err, service.ErrInvalidOperator) {
			t.Errorf("the name %q: %v", name, err)
		}
	}
}

// Removing an operator withdraws their token at once, and nobody else's.
func TestARemovedOperatorsTokenIsNoLongerKnown(t *testing.T) {
	c, _ := control(t)
	ctx := context.Background()
	_, alices, _ := c.AddOperator(ctx, "alice")
	_, bobs, _ := c.AddOperator(ctx, "bob")
	if err := c.RemoveOperator(ctx, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.OperatorByToken(ctx, hash(alices)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("alice's token after she was removed: %v", err)
	}
	if name, err := c.OperatorByToken(ctx, hash(bobs)); err != nil || name != "bob" {
		t.Fatalf("bob's token: %q, %v", name, err)
	}
	if err := c.RemoveOperator(ctx, "alice"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("removing her twice: %v", err)
	}
	// Her name can be given again, with a new token.
	if _, again, err := c.AddOperator(ctx, "alice"); err != nil || again == alices {
		t.Fatalf("alice again: %v", err)
	}
}
