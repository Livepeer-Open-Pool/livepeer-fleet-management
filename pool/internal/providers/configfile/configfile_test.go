package configfile_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/configfile"
)

func TestSplitsTheSectionsFromTheRest(t *testing.T) {
	sections, rest, err := configfile.Split([]byte(`{"listen":"127.0.0.1:8090","sign_in":{"domains":["a.example"]},
		"counts_from":"2026-11-09"}`), "sign_in", "mail")
	if err != nil {
		t.Fatal(err)
	}
	if string(sections["sign_in"]) != `{"domains":["a.example"]}` || sections["mail"] != nil {
		t.Fatalf("sections %q", sections)
	}
	var got map[string]any
	if err := json.Unmarshal(rest, &got); err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"listen": "127.0.0.1:8090", "counts_from": "2026-11-09"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the rest: %v", got)
	}
	for _, bad := range []string{``, `[]`, `{"sign_in":`, `{"listen":"x"} {}`} {
		if _, _, err := configfile.Split([]byte(bad), "sign_in"); err == nil {
			t.Errorf("%q: split it", bad)
		}
	}
}
