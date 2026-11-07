package runtime_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/runtime"
	relaytypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// dialer is a tunnel that reaches an app the test serves, as an agent would
// route it.
type dialer string

func (d dialer) Open(ctx context.Context) (net.Conn, error) {
	var nd net.Dialer
	return nd.DialContext(ctx, "tcp", string(d))
}

// app serves handler, and returns a tunnel to it.
func app(t *testing.T, handler http.HandlerFunc) dialer {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return dialer(strings.TrimPrefix(srv.URL, "http://"))
}

func chatTest() apptest.Test {
	return apptest.Test{Method: "POST", Path: "/v1/chat/completions?stream=true", BodyKind: apptest.BodyJSON, Body: `{"model":"qwen"}`,
		Headers: []apptest.Header{{Name: "Authorization", Value: "Bearer test"}}, ExpectStatus: 200,
		ExpectJSON: []apptest.ValueCheck{{Path: "choices[0].message.content", Is: apptest.NotEmpty}}, TimeoutMs: 2000}
}

func TestATestIsSentToTheDeploymentsAppAndItsAnswerChecked(t *testing.T) {
	var got string
	link := app(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.RequestURI() + " " + r.Host + " " + r.Header.Get("Content-Type") + " " + r.Header.Get("Authorization") + " " + string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"Hi"}}]}`)
	})
	outcome := runtime.Prober{}.Probe(context.Background(), link, "gpu-1", "chat", chatTest())
	if !outcome.OK || outcome.Detail != "" || outcome.LatencyMs < 0 {
		t.Fatalf("want a pass, got %+v", outcome)
	}
	want := `POST /d/chat/v1/chat/completions?stream=true gpu-1 application/json Bearer test {"model":"qwen"}`
	if got != want {
		t.Fatalf("the app got\n  %s\nwant\n  %s", got, want)
	}
}

func TestAnAnswerThatFailsSaysWhy(t *testing.T) {
	link := app(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, "CUDA out of memory")
	})
	outcome := runtime.Prober{}.Probe(context.Background(), link, "gpu-1", "chat", chatTest())
	if outcome.OK || outcome.Detail != "answered 500, expected 200: CUDA out of memory" {
		t.Fatalf("got %+v", outcome)
	}
}

func TestAnAppThatTakesTooLongFails(t *testing.T) {
	release := make(chan struct{})
	link := app(t, func(w http.ResponseWriter, r *http.Request) { <-release })
	defer close(release)
	test := chatTest()
	test.TimeoutMs = 100
	outcome := runtime.Prober{}.Probe(context.Background(), link, "gpu-1", "chat", test)
	if outcome.OK || outcome.Detail != "no answer within 100ms" {
		t.Fatalf("got %+v", outcome)
	}
}

func TestAServerWhoseTunnelFailsFails(t *testing.T) {
	outcome := runtime.Prober{}.Probe(context.Background(), broken{}, "gpu-1", "chat", chatTest())
	if outcome.OK || !strings.HasPrefix(outcome.Detail, "could not reach the server: ") {
		t.Fatalf("got %+v", outcome)
	}
}

func TestALongStreamIsJudgedByItsEnd(t *testing.T) {
	link := app(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		chunk := strings.Repeat("data: {\"delta\":\"token\"}\n\n", 1<<14) // 400 kB
		for range 45 {                                                    // 18 MB, more than the start kept
			_, _ = io.WriteString(w, chunk)
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	})
	test := apptest.Test{Method: "GET", Path: "/v1/stream", BodyKind: apptest.BodyNone, ExpectStatus: 200,
		ExpectContentType: "text/event-stream", ExpectStream: apptest.StreamCheck{MinEvents: 2, LastContains: "[DONE]"},
		ExpectMinBytes: 18_000_000, TimeoutMs: 10_000}
	outcome := runtime.Prober{}.Probe(context.Background(), link, "gpu-1", "chat", test)
	if !outcome.OK {
		t.Fatalf("want a pass, got %+v", outcome)
	}
}

// files is fleet control's test files as a relay fetches them, counting
// each fetch.
type files struct {
	kept    map[string]relaytypes.TestFile
	fetched int
}

func (f *files) TestFile(_ context.Context, id string) (relaytypes.TestFile, error) {
	f.fetched++
	file, ok := f.kept[id]
	if !ok {
		return relaytypes.TestFile{}, errors.New("fleet control has no file " + id)
	}
	return file, nil
}

// Ported from the fork's TestARunnersTestIsSentWithItsFiles.
func TestATestIsSentWithItsFiles(t *testing.T) {
	clip := "sha256:" + strings.Repeat("ab", 32)
	source := &files{kept: map[string]relaytypes.TestFile{clip: {Name: "clip.mp3", ContentType: "audio/mpeg", Data: []byte("ID3 a clip")}}}
	type part struct{ name, filename, contentType, data string }
	var got []part
	link := app(t, func(w http.ResponseWriter, r *http.Request) {
		reader, err := r.MultipartReader()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		for {
			p, err := reader.NextPart()
			if err != nil {
				break
			}
			data, _ := io.ReadAll(p)
			got = append(got, part{p.FormName(), p.FileName(), p.Header.Get("Content-Type"), string(data)})
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"text":"Hello"}`)
	})
	test := apptest.Test{Method: "POST", Path: "/v1/audio/translations", BodyKind: apptest.BodyForm, ExpectStatus: 200, TimeoutMs: 2000,
		Parts: []apptest.Part{{Name: "file", File: clip}, {Name: "model", Value: "whisper-1"}}}
	prober := runtime.Prober{Files: runtime.KeepFiles(source)}
	if outcome := prober.Probe(context.Background(), link, "gpu-1", "whisper", test); !outcome.OK {
		t.Fatalf("want a pass, got %+v", outcome)
	}
	want := []part{{"file", "clip.mp3", "audio/mpeg", "ID3 a clip"}, {"model", "", "", "whisper-1"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the app got %+v, want %+v", got, want)
	}
	// A file is fetched once: it is named by its content, so it never changes.
	prober.Probe(context.Background(), link, "gpu-1", "whisper", test)
	if source.fetched != 1 {
		t.Fatalf("fetched %d times", source.fetched)
	}

	// A file fleet control does not have fails the test, saying so, and sends nothing.
	got = nil
	test.Parts[0].File = "sha256:" + strings.Repeat("cd", 32)
	outcome := prober.Probe(context.Background(), link, "gpu-1", "whisper", test)
	if outcome.OK || !strings.Contains(outcome.Detail, "could not fetch the test's file") || got != nil {
		t.Fatalf("got %+v, sent %+v", outcome, got)
	}
}
