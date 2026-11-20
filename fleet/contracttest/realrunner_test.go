//go:build contract

package contracttest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// runnerImage names the environment variable that holds the live-transcode
// runner's image, one this machine's Docker has.
const runnerImage = "LFM_LIVE_TRANSCODE_IMAGE"

// seen is what dev/real-runner/customer.py says of the session it ran.
type seen struct {
	SessionID         string         `json:"session_id"`
	SourceSegments    int            `json:"source_segments"`
	StartStatus       int            `json:"start_status"`
	StartBody         string         `json:"start_body"`
	StopStatus        int            `json:"stop_status"`
	ReleaseStatus     int            `json:"release_status"`
	Encoder           string         `json:"encoder"`
	Events            []string       `json:"events"`
	Ladder            []string       `json:"ladder"`
	RenditionSegments map[string]int `json:"rendition_segments"`
	Streams1080p      []struct {
		Codec  string `json:"codec"`
		Height int    `json:"height"`
	} `json:"streams_1080p"`
	MaxLagMs int `json:"max_lag_ms"`
}

// A real live runner serves a session through the Fleet Manager: mux-concept's
// live-transcode runner, unchanged, as an app gpu-1's operator started. The
// relay is the runner the node knows; the app makes its session's channels on
// the node itself, reads its source from one and writes its renditions to the
// others, as the fake app only pretends to. The customer is the runner's own
// SDK (dev/real-runner/customer.py).
//
// The image is another repository's and private, so this runs only where
// someone has it: make real-runner, with LFM_LIVE_TRANSCODE_IMAGE naming it.
func TestARealLiveTranscodeRunnerServesASession(t *testing.T) {
	image := os.Getenv(runnerImage)
	if image == "" {
		t.Skipf("no real runner here: set %s to the live-transcode runner's image and run make real-runner (dev/README.md#a-real-runner)", runnerImage)
	}
	const app, source = "relay-1-transcode", 16 // seconds of source
	stack := startWith(t, []string{"dev/real-runner/compose.yaml"}, "node", "nodeproxy", "relay", "fakeapp", "registry", "transcode", "agent")

	// The operator describes the runner as a deployment, with the test that
	// says it is ready: /healthz answers 503 until a test encode has passed.
	stack.operator(t, http.MethodPut, "/v1/deployments/transcode", fmt.Sprintf(`{"id":"transcode","capability":"live-transcode",`+
		`"image":%q,"command":[],"env":[{"name":"ZIO_RUNNER_HOST","value":"0.0.0.0"},{"name":"ZIO_RUNNER_ENCODER","value":"libx264"}],`+
		`"port":9200,"gpus":"none","shm_size":"","cache_path":"","mode":"persistent","capacity":1,"price_usd":"0.7125","price_unit":"hour",`+
		`"events_path":"","envelope":""}`, pushed(t, stack.registry, image)), nil)
	stack.operator(t, http.MethodPut, "/v1/deployments/transcode/test", `{"method":"GET","path":"/healthz","headers":[],"body_kind":"none",`+
		`"body":"","parts":[],"expect_status":200,"expect_content_type":"application/json","expect_contains":["ready"],"expect_json":[],`+
		`"expect_min_bytes":0,"expect_stream":{"min_events":0,"last_contains":""},"timeout_ms":5000}`, nil)
	stack.operator(t, http.MethodPut, "/v1/servers/gpu-1/deployments", `{"deployments":["broken","echo","live","transcode"]}`, nil)
	waitFor(t, "the runner to pass its test and the node to list it", 3*time.Minute, func() bool {
		body, err := get(stack.node + "/discovery")
		return err == nil && strings.Contains(body, "/apps/"+app+"/")
	})

	began := time.Now()
	out, err := stack.run(5*time.Minute, "--profile", "customer", "run", "--rm", "--no-deps", "customer", app, fmt.Sprint(source))
	if err != nil {
		t.Fatalf("the customer: %v\n%s", err, out)
	}
	got := said(t, out)
	got.whole(t, source, "libx264")

	// What the Fleet Manager says of it: the relay saw the session through,
	// and fleet control holds its time at the deployment's price.
	waitFor(t, "the relay to see the session reserved and released", 30*time.Second, func() bool {
		logs := stack.logs("relay", began)
		return hasRecord(logs, "session_reserved", got.SessionID) && hasRecord(logs, "session_released", got.SessionID)
	})
	var row contracts.UsageSummaryRow
	waitFor(t, "fleet control to hold the session's usage", time.Minute, func() bool {
		q := url.Values{"group": {"deployment"}, "period": {"day"},
			"from": {began.Add(-24 * time.Hour).UTC().Format(time.RFC3339)}, "to": {began.Add(24 * time.Hour).UTC().Format(time.RFC3339)}}
		var summary contracts.UsageSummary
		stack.operator(t, http.MethodGet, "/v1/usage/summary?"+q.Encode(), "", &summary)
		for _, r := range summary.Rows {
			if r.Key == "transcode" {
				row = r
				return true
			}
		}
		return false
	})
	// The session lasts about as long as its source: fed live, then drained.
	if least := int64(source-4) * 1000; row.Sessions != 1 || row.SessionMs < least || row.SessionMs > least+60_000 || row.ValueUSD == "0" {
		t.Errorf("fleet control holds %d session of %d ms worth %s USD; want one of some %d s, worth something", row.Sessions, row.SessionMs, row.ValueUSD, source)
	}
}

// pushed pushes image to a stack's registry and answers its reference
// pinned by digest, as a deployment names an image.
func pushed(t *testing.T, registry, image string) string {
	t.Helper()
	ref := registry + "/live-transcode:real"
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", ref).Run() })
	for _, args := range [][]string{{"tag", image, ref}, {"push", "--quiet", ref}} {
		if out, err := exec.Command("docker", args...).CombinedOutput(); err != nil {
			t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	out, err := exec.Command("docker", "image", "inspect", "--format", `{{range .RepoDigests}}{{println .}}{{end}}`, ref).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, digest := range strings.Fields(string(out)) {
		if strings.HasPrefix(digest, registry+"/live-transcode@") {
			return digest
		}
	}
	t.Fatalf("the pushed runner has no digest from %s: %s", registry, out)
	return ""
}

// said reads what the customer saw from what it printed: its last line,
// after whatever started it said of its own.
func said(t *testing.T, out string) seen {
	t.Helper()
	var got seen
	last := out[max(0, strings.LastIndex(out, "\n{")):]
	if err := json.Unmarshal([]byte(strings.TrimSpace(last)), &got); err != nil {
		t.Fatalf("the customer did not say what it saw: %v\n%s", err, out)
	}
	return got
}

// whole checks that the customer saw a whole session of source seconds,
// encoded by encoder: started, drained and released; the runner's events from
// ladder to drained; four renditions carrying the same span; and a 1080p
// segment that is H.264 with AAC.
func (got seen) whole(t *testing.T, source int, encoder string) {
	t.Helper()
	if got.StartStatus != http.StatusCreated || got.StopStatus != http.StatusOK || got.ReleaseStatus != http.StatusOK {
		t.Fatalf("start, stop and release answered %d, %d and %d; want 201, 200 and 200: %s",
			got.StartStatus, got.StopStatus, got.ReleaseStatus, got.StartBody)
	}
	if got.Encoder != encoder {
		t.Errorf("the runner encoded with %q, want %s", got.Encoder, encoder)
	}
	// What the runner says of the session, on its events channel.
	if len(got.Events) < 2 || got.Events[0] != "ladder" || got.Events[len(got.Events)-1] != "drained" {
		t.Errorf("the events run %v; want from ladder to drained", got.Events)
	}
	rungs := []string{"1080p", "720p", "480p", "360p"}
	if !slices.Equal(got.Ladder, rungs) {
		t.Errorf("the ladder is %v, want %v", got.Ladder, rungs)
	}
	// Every rendition carries the same span: as many segments each, and
	// about one for every two seconds of source.
	for _, rung := range rungs {
		if n := got.RenditionSegments[rung]; n != got.RenditionSegments["1080p"] || n < source/2-1 {
			t.Errorf("rendition %s has %d segments, 1080p %d, of %d s of source: %v", rung, n, got.RenditionSegments["1080p"], source, got.RenditionSegments)
		}
	}
	if s := got.Streams1080p; len(s) != 2 || s[0].Codec != "aac" || s[1].Codec != "h264" || s[1].Height != 1080 {
		t.Errorf("a 1080p segment holds %+v; want AAC, and H.264 at 1080", s)
	}
	// How far behind its source a segment came is the encoder's doing and
	// this machine's, beside whatever else runs: said, not judged. The
	// runner's own test wants it under two seconds.
	t.Logf("%d s of source in %d pieces, encoded by %s; each rendition %d segments; a 1080p segment at most %d ms after its source",
		source, got.SourceSegments, got.Encoder, got.RenditionSegments["1080p"], got.MaxLagMs)
}
