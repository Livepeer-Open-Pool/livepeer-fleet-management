package types_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

const alice = "0x8ba1f109551bD432803012645Ac136ddd64DBA72"

var (
	global   = types.Terms{Scope: types.Global, Version: 1, Hash: strings.Repeat("a", 64)}
	regional = types.Terms{Scope: types.Regional, Version: 2, Hash: strings.Repeat("b", 64)}
)

func TestTheMessageNamesEveryServerAndEachTermsSigned(t *testing.T) {
	draft := types.Draft{DisplayName: "Alice", Servers: []types.ServerSpec{
		{Label: "big", GPUs: []types.GPU{{Model: "NVIDIA RTX 4090", Count: 2}}},
		{Label: "small", GPUs: []types.GPU{{Model: "NVIDIA RTX 3060", Count: 1}, {Model: "NVIDIA RTX 3090", Count: 1}}},
	}}
	got := types.ApplicationMessage("us-east", alice, draft, []types.Terms{global, regional})
	want := "Open Pool application\n\n" +
		"Region: us-east\n" +
		"Address: " + alice + "\n" +
		"Display name: Alice\n" +
		"Servers:\n" +
		"- big: 2 x NVIDIA RTX 4090\n" +
		"- small: 1 x NVIDIA RTX 3060, 1 x NVIDIA RTX 3090\n" +
		"Global terms: version 1, sha256 " + global.Hash + "\n" +
		"Regional terms: version 2, sha256 " + regional.Hash + "\n" +
		"\nBy signing I accept these terms. Payouts go to the address above, which cannot be changed."
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}

	// A region with no terms of its own says so, so the signer knows.
	got = types.ApplicationMessage("us-east", alice, draft, []types.Terms{global})
	if !strings.Contains(got, "\nRegional terms: none\n") {
		t.Fatalf("got\n%s", got)
	}
	// Another GPU in a server is another message, so a signature covers the
	// servers themselves, not how many there are.
	more := draft
	more.Servers = []types.ServerSpec{draft.Servers[0], {Label: "small", GPUs: []types.GPU{{Model: "NVIDIA RTX 3060", Count: 2}}}}
	if types.ApplicationMessage("us-east", alice, more, []types.Terms{global}) == got {
		t.Fatal("two drafts with different GPUs gave the same message")
	}
}

func server(label string, gpus ...types.GPU) types.ServerSpec {
	return types.ServerSpec{Label: label, GPUs: gpus}
}

var rtx4090 = types.GPU{Model: "NVIDIA RTX 4090", Count: 2}

func TestADraftIsCheckedAndTidied(t *testing.T) {
	got, err := types.CheckDraft(types.Draft{DisplayName: " Alice ", Servers: []types.ServerSpec{
		server(" big ", types.GPU{Model: " NVIDIA RTX 4090 ", Count: 2}),
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := types.Draft{DisplayName: "Alice", Servers: []types.ServerSpec{server("big", rtx4090)}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}

	many := func(n int, each func(i int) types.ServerSpec) []types.ServerSpec {
		out := make([]types.ServerSpec, n)
		for i := range out {
			out[i] = each(i)
		}
		return out
	}
	labelled := func(i int) types.ServerSpec { return server(strings.Repeat("s", i+1), rtx4090) }
	models := make([]types.GPU, 9)
	for i := range models {
		models[i] = types.GPU{Model: "GPU " + strings.Repeat("x", i+1), Count: 1}
	}
	for name, d := range map[string]types.Draft{
		"no name":           {DisplayName: " ", Servers: []types.ServerSpec{server("big", rtx4090)}},
		"a long name":       {DisplayName: strings.Repeat("a", 41), Servers: []types.ServerSpec{server("big", rtx4090)}},
		"a name on 2 lines": {DisplayName: "Alice\nBob", Servers: []types.ServerSpec{server("big", rtx4090)}},
		"no servers":        {DisplayName: "Alice"},
		"21 servers":        {DisplayName: "Alice", Servers: many(21, labelled)},
		"no label":          {DisplayName: "Alice", Servers: []types.ServerSpec{server("", rtx4090)}},
		"the same label":    {DisplayName: "Alice", Servers: []types.ServerSpec{server("big", rtx4090), server("big", rtx4090)}},
		"no GPUs":           {DisplayName: "Alice", Servers: []types.ServerSpec{server("big")}},
		"9 GPU models":      {DisplayName: "Alice", Servers: []types.ServerSpec{server("big", models...)}},
		"no GPU model":      {DisplayName: "Alice", Servers: []types.ServerSpec{server("big", types.GPU{Model: " ", Count: 1})}},
		"none of a GPU":     {DisplayName: "Alice", Servers: []types.ServerSpec{server("big", types.GPU{Model: "A100", Count: 0})}},
		"17 of a GPU":       {DisplayName: "Alice", Servers: []types.ServerSpec{server("big", types.GPU{Model: "A100", Count: 17})}},
		"a model twice": {DisplayName: "Alice", Servers: []types.ServerSpec{server("big", types.GPU{Model: "A100", Count: 1},
			types.GPU{Model: "A100", Count: 1})}},
	} {
		_, err := types.CheckDraft(d)
		var refusal types.Refusal
		if !errors.As(err, &refusal) {
			t.Errorf("%s: got %v, want a refusal", name, err)
		}
	}
	// Twenty servers of eight models each is as large as a draft gets.
	if _, err := types.CheckDraft(types.Draft{DisplayName: "Alice", Servers: many(20, func(i int) types.ServerSpec {
		return server(strings.Repeat("s", i+1), models[:8]...)
	})}); err != nil {
		t.Fatal(err)
	}
}
