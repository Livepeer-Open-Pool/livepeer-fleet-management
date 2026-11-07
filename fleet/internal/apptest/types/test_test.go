package types_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
)

func translation(adjust func(*apptest.Test)) apptest.Test {
	t := apptest.Test{Method: "POST", Path: "/v1/audio/translations", BodyKind: apptest.BodyNone, ExpectStatus: 200, TimeoutMs: 30000}
	adjust(&t)
	return t
}

// Ported from the fork's TestATestsRequestAndChecksAreValidated.
func TestATestsRequestAndChecksAreValidated(t *testing.T) {
	bad := map[string]struct {
		adjust func(*apptest.Test)
		reason string
	}{
		"unknown method":         {func(t *apptest.Test) { t.Method = "TRACE" }, "method must be GET, POST, PUT, PATCH or DELETE"},
		"a path that is not one": {func(t *apptest.Test) { t.Path = "v1/x" }, "path must start with /"},
		"a status that is not":   {func(t *apptest.Test) { t.ExpectStatus = 600 }, "must expect an HTTP status between 100 and 599"},
		"no time to answer":      {func(t *apptest.Test) { t.TimeoutMs = 0 }, "time limit must be from 1 ms to 5 minutes"},
		"too long to wait":       {func(t *apptest.Test) { t.TimeoutMs = 300001 }, "time limit must be from 1 ms to 5 minutes"},
		"unknown body kind":      {func(t *apptest.Test) { t.BodyKind = "xml" }, "body must be none, json, text or form"},
		"an upload of nothing":   {func(t *apptest.Test) { t.BodyKind = apptest.BodyForm }, "an upload needs at least one field"},
		"a field with no name": {func(t *apptest.Test) { t.BodyKind, t.Parts = apptest.BodyForm, []apptest.Part{{Name: " ", Value: "x"}} },
			"every field of an upload needs a name"},
		"a file and a value": {func(t *apptest.Test) {
			t.BodyKind, t.Parts = apptest.BodyForm, []apptest.Part{{Name: "file", Value: "x", File: "sample:speech.wav"}}
		}, `upload field "file" is a file or a text, not both`},
		"a file that is not named as one": {func(t *apptest.Test) {
			t.BodyKind, t.Parts = apptest.BodyForm, []apptest.Part{{Name: "file", File: "clip.mp3"}}
		}, `upload field "file" names no file: a file is sample:<name> or sha256:<64 hex digits>`},
		"a field's name too long": {func(t *apptest.Test) {
			t.BodyKind, t.Parts = apptest.BodyForm, []apptest.Part{{Name: strings.Repeat("é", 101), Value: "x"}}
		}, "the name of an upload field is at most 100 characters"},
		"a field's text too long": {func(t *apptest.Test) {
			t.BodyKind, t.Parts = apptest.BodyForm, []apptest.Part{{Name: "prompt", Value: strings.Repeat("é", 1001)}}
		}, `upload field "prompt" has at most 1000 characters of text`},
		"too many fields": {func(t *apptest.Test) {
			t.BodyKind, t.Parts = apptest.BodyForm, make([]apptest.Part, apptest.MaxChecks+1)
			for i := range t.Parts {
				t.Parts[i] = apptest.Part{Name: "f", Value: "v"}
			}
		}, "an upload has at most 20 fields"},
		"JSON that is not": {func(t *apptest.Test) { t.BodyKind, t.Body = apptest.BodyJSON, `{"model": ` }, "body is not valid JSON"},
		"a body too big": {func(t *apptest.Test) { t.BodyKind, t.Body = apptest.BodyText, strings.Repeat("x", apptest.MaxBody+1) },
			"body must be at most 256 kB"},
		"a header with no name": {func(t *apptest.Test) { t.Headers = []apptest.Header{{Name: "", Value: "x"}} }, "every header needs a name"},
		"a header name with a space": {func(t *apptest.Test) { t.Headers = []apptest.Header{{Name: "X Model", Value: "x"}} },
			`header "X Model" is not a header name`},
		"a header value across lines": {func(t *apptest.Test) { t.Headers = []apptest.Header{{Name: "X-Model", Value: "a\r\nb"}} },
			`header "X-Model" has a control character in its value`},
		"a path into JSON that is not one": {func(t *apptest.Test) { t.ExpectJSON = []apptest.ValueCheck{{Path: "data[x]", Is: apptest.Present}} },
			`JSON check "data[x]": a position is a number in brackets, as in [0]`},
		"an unknown JSON check": {func(t *apptest.Test) { t.ExpectJSON = []apptest.ValueCheck{{Path: "text", Is: "matches"}} },
			`JSON check "text" must ask for present, not_empty or equal`},
		"too many checks":   {func(t *apptest.Test) { t.ExpectContains = make([]string, apptest.MaxChecks+1) }, "at most 20 checks of a kind"},
		"a negative size":   {func(t *apptest.Test) { t.ExpectMinBytes = -1 }, "least size must not be negative"},
		"a negative stream": {func(t *apptest.Test) { t.ExpectStream.MinEvents = -1 }, "events must not be negative"},
	}
	for name, tc := range bad {
		t.Run(name, func(t *testing.T) {
			_, err := translation(tc.adjust).Normalize()
			if !errors.Is(err, apptest.ErrInvalid) || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("want an invalid test saying %q, got %v", tc.reason, err)
			}
		})
	}
}

func TestATestIsKeptInOneForm(t *testing.T) {
	got, err := apptest.Test{
		Method: " post ", Path: "/v1/chat/completions", BodyKind: apptest.BodyNone, Body: "left over from a JSON test",
		Headers:           []apptest.Header{{Name: "x-model", Value: " qwen "}},
		ExpectStatus:      200,
		ExpectContentType: " Text/Event-Stream ",
		ExpectJSON:        []apptest.ValueCheck{{Path: " text ", Is: apptest.NotEmpty, Value: "ignored"}},
		ExpectStream:      apptest.StreamCheck{LastContains: "[DONE]"},
		TimeoutMs:         1000,
	}.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	want := apptest.Test{
		Method: "POST", Path: "/v1/chat/completions", BodyKind: apptest.BodyNone, Parts: []apptest.Part{},
		Headers:           []apptest.Header{{Name: "X-Model", Value: "qwen"}},
		ExpectStatus:      200,
		ExpectContentType: "text/event-stream",
		ExpectContains:    []string{},
		ExpectJSON:        []apptest.ValueCheck{{Path: "text", Is: apptest.NotEmpty}},
		ExpectStream:      apptest.StreamCheck{MinEvents: 1, LastContains: "[DONE]"},
		TimeoutMs:         1000,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("want %+v\n got %+v", want, got)
	}

	// A test with no method asks with GET; one with a body and no kind sends it as text.
	got, err = apptest.Test{Path: "/health", Body: "ping", ExpectStatus: 200, TimeoutMs: 1000}.Normalize()
	if err != nil || got.Method != "GET" || got.BodyKind != apptest.BodyText || got.Body != "ping" {
		t.Fatalf("got %+v, %v", got, err)
	}
	got, err = apptest.Test{Path: "/health", ExpectStatus: 200, TimeoutMs: 1000}.Normalize()
	if err != nil || got.BodyKind != apptest.BodyNone {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestAnUploadIsKeptAsItsFieldsInOrder(t *testing.T) {
	got, err := translation(func(t *apptest.Test) {
		t.BodyKind, t.Body = apptest.BodyForm, "left over"
		t.Parts = []apptest.Part{{Name: " file ", File: " sha256:" + strings.Repeat("ab", 32) + " "}, {Name: "model", Value: " whisper-1 "},
			{Name: "clip", File: "sample:speech.wav"}}
	}).Normalize()
	if err != nil {
		t.Fatal(err)
	}
	want := []apptest.Part{{Name: "file", File: "sha256:" + strings.Repeat("ab", 32)}, {Name: "model", Value: " whisper-1 "},
		{Name: "clip", File: "sample:speech.wav"}}
	if got.Body != "" || !reflect.DeepEqual(got.Parts, want) {
		t.Fatalf("got %q, %+v", got.Body, got.Parts)
	}
	if files := got.Files(); !reflect.DeepEqual(files, []string{"sha256:" + strings.Repeat("ab", 32), "sample:speech.wav"}) {
		t.Fatalf("the files it names: %v", files)
	}
	// Any other test sends no fields, whatever it was given.
	got, _ = translation(func(t *apptest.Test) { t.Parts = []apptest.Part{{Name: "file", Value: "x"}} }).Normalize()
	if len(got.Parts) != 0 || got.Parts == nil {
		t.Fatalf("a test with no upload kept %+v", got.Parts)
	}
}
