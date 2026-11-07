package types_test

import (
	"bytes"
	"testing"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
)

// Ported from the fork's TestATestSaysWhatIsWrongWithAnAnswer.
func TestATestSaysWhatIsWrongWithAnAnswer(t *testing.T) {
	json := func(body string) apptest.Answer {
		return apptest.Answer{Status: 200, ContentType: "application/json; charset=utf-8", Body: []byte(body), Size: int64(len(body))}
	}
	mp3 := append([]byte("ID3\x04\x00"), bytes.Repeat([]byte{0xff, 0xfb, 0x90}, 4000)...)
	audio := apptest.Answer{Status: 200, ContentType: "audio/mpeg", Body: mp3, Size: int64(len(mp3))}
	stream := func(body string) apptest.Answer {
		return apptest.Answer{Status: 200, ContentType: "text/event-stream", Body: []byte(body), Size: int64(len(body))}
	}
	chat := "data: {\"choices\":[{\"delta\":{\"content\":\"Hel\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"lo\"}}]}\n\ndata: [DONE]\n\n"

	base := apptest.Test{Method: "POST", Path: "/x", ExpectStatus: 200, TimeoutMs: 1000}
	with := func(adjust func(*apptest.Test)) apptest.Test {
		test := base
		adjust(&test)
		return test
	}
	values := func(checks ...apptest.ValueCheck) func(*apptest.Test) {
		return func(t *apptest.Test) { t.ExpectJSON = checks }
	}
	cases := map[string]struct {
		test   apptest.Test
		answer apptest.Answer
		wrong  string
	}{
		"status alone":      {base, json(`{}`), ""},
		"wrong status":      {base, apptest.Answer{Status: 500, Body: []byte("CUDA out of memory"), Size: 18}, "answered 500, expected 200: CUDA out of memory"},
		"nothing came back": {base, apptest.Answer{Status: 402}, "answered 402, expected 200: an empty answer"},

		"the type it should be":   {with(func(t *apptest.Test) { t.ExpectContentType = "audio/" }), audio, ""},
		"another type":            {with(func(t *apptest.Test) { t.ExpectContentType = "audio/" }), json(`{"error":"no voice"}`), "answer is application/json, expected audio/"},
		"no type at all":          {with(func(t *apptest.Test) { t.ExpectContentType = "audio/" }), apptest.Answer{Status: 200, Body: []byte("x"), Size: 1}, "answer is no type, expected audio/"},
		"long enough":             {with(func(t *apptest.Test) { t.ExpectMinBytes = 10000 }), audio, ""},
		"too short":               {with(func(t *apptest.Test) { t.ExpectMinBytes = 50000 }), audio, "answer is 12.0 kB, expected at least 50.0 kB"},
		"sound is not shown raw":  {with(func(t *apptest.Test) { t.ExpectContains = []string{"words"} }), audio, `answer does not contain "words": audio/mpeg, 12.0 kB`},
		"sound has its signature": {with(func(t *apptest.Test) { t.ExpectContains = []string{"ID3"} }), audio, ""},

		"a value is there":   {with(values(apptest.ValueCheck{Path: "text", Is: apptest.NotEmpty})), json(`{"text":"Open Pool pays."}`), ""},
		"a value is empty":   {with(values(apptest.ValueCheck{Path: "text", Is: apptest.NotEmpty})), json(`{"text":"  "}`), `answer's text is empty: {"text":"  "}`},
		"a value is missing": {with(values(apptest.ValueCheck{Path: "text", Is: apptest.Present})), json(`{"error":"x"}`), `answer has no text: {"error":"x"}`},
		"null is missing":    {with(values(apptest.ValueCheck{Path: "text", Is: apptest.Present})), json(`{"text":null}`), `answer has no text: {"text":null}`},
		"inside a list": {with(values(
			apptest.ValueCheck{Path: "data[0].embedding", Is: apptest.NotEmpty},
			apptest.ValueCheck{Path: "data.0.index", Is: apptest.Equal, Value: "0"},
			apptest.ValueCheck{Path: "object", Is: apptest.Equal, Value: "list"})),
			json(`{"object":"list","data":[{"index":0,"embedding":[0.1,0.2]}]}`), ""},
		"past the end of a list": {with(values(apptest.ValueCheck{Path: "data[1]", Is: apptest.Present})), json(`{"data":[1]}`), `answer has no data[1]: {"data":[1]}`},
		"another value":          {with(values(apptest.ValueCheck{Path: "done", Is: apptest.Equal, Value: "true"})), json(`{"done":false}`), `answer's done is "false", expected "true": {"done":false}`},
		"a value that is a list": {with(values(apptest.ValueCheck{Path: "data", Is: apptest.Equal, Value: "1"})), json(`{"data":[1]}`), `answer's data is not a text, a number or true/false: {"data":[1]}`},
		"not JSON at all":        {with(values(apptest.ValueCheck{Path: "text", Is: apptest.Present})), audio, "answer is not JSON: audio/mpeg, 12.0 kB"},
		"JSON too long to read": {with(values(apptest.ValueCheck{Path: "text", Is: apptest.Present})),
			apptest.Answer{Status: 200, Body: []byte(`{"text":`), Size: 3 << 20}, "answer is 3.1 MB, too long to read as JSON"},

		"a stream that ended": {with(func(t *apptest.Test) { t.ExpectStream = apptest.StreamCheck{MinEvents: 2, LastContains: "[DONE]"} }), stream(chat), ""},
		"a stream cut off": {with(func(t *apptest.Test) { t.ExpectStream = apptest.StreamCheck{MinEvents: 1, LastContains: "[DONE]"} }),
			stream("data: {\"a\":1}\n\ndata: {\"a\":2}\n\n"), `the stream's last event does not contain "[DONE]": {"a":2}`},
		"too few events": {with(func(t *apptest.Test) { t.ExpectStream = apptest.StreamCheck{MinEvents: 5} }), stream(chat), "the stream had 3 events, expected at least 5"},
		"not a stream":   {with(func(t *apptest.Test) { t.ExpectStream = apptest.StreamCheck{MinEvents: 1} }), json(`{"choices":[]}`), `answer is not a stream of events: {"choices":[]}`},
		"a long stream is judged by its end": {with(func(t *apptest.Test) {
			t.ExpectStream = apptest.StreamCheck{MinEvents: 1, LastContains: "response.completed"}
		}),
			apptest.Answer{Status: 200, ContentType: "text/event-stream", Body: []byte("data: {\"type\":\"response.created\"}\n\ndata: {\"type\":\"resp"),
				Tail: []byte("ta\"}\n\nevent: response.completed\ndata: {\"type\":\"response.completed\"}\n\n"), Size: 1 << 25}, ""},
		"no stream asked": {base, json(`{}`), ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := tc.test.Check(tc.answer); got != tc.wrong {
				t.Fatalf("want %q\n got %q", tc.wrong, got)
			}
		})
	}
}

func TestALongTextAnswerIsShownByItsStart(t *testing.T) {
	long := bytes.Repeat([]byte("é"), 400) // 800 bytes, cut at 600 inside no character
	test := apptest.Test{Method: "GET", Path: "/", ExpectStatus: 200, TimeoutMs: 1000}
	got := test.Check(apptest.Answer{Status: 503, Body: long, Size: int64(len(long))})
	want := "answered 503, expected 200: " + string(bytes.Repeat([]byte("é"), 200)) + "…"
	if got != want {
		t.Fatalf("want %q\n got %q", want, got)
	}
}
