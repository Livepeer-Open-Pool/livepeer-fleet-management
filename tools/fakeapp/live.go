package fakeapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Channel is one of a live session's trickle channels, as the node returns it.
type Channel struct {
	Name        string `json:"name"`
	URL         string `json:"url"`          // where readers get it, through the node's public address
	InternalURL string `json:"internal_url"` // where the app publishes, at the node's RunnerServiceURL
}

// LiveStart is the answer to a live session's start.
type LiveStart struct {
	Session  string    `json:"session"`
	Channels []Channel `json:"channels"`
	// PublishedBytes and PublishMs are the media a load test asked for, and
	// how long publishing it took; zero when it asked for none.
	PublishedBytes int64 `json:"published_bytes"`
	PublishMs      int64 `json:"publish_ms"`
}

// segmentBytes is the size of each media segment a load test asks for, and
// maxMedia the most it may ask for in one start.
const (
	segmentBytes = 1 << 20
	maxMedia     = 1 << 30
)

// liveStart serves POST /v1/live/start, as a live runner does: it creates an
// "out" channel with the node's runner callback, at the control URL the node
// sent, and publishes one segment to it, "hello from <session>". The node's
// address in that URL is RunnerServiceURL, so this proves the app reaches it.
// With ?bytes=N it then publishes N bytes more, in segments of a mebibyte,
// for a load test to time.
func liveStart(client *http.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, token := r.Header.Get("Livepeer-Session-Id"), r.Header.Get("Livepeer-Session-Token")
		control := strings.TrimRight(r.Header.Get("Livepeer-Session-Control"), "/")
		if session == "" || token == "" || control == "" {
			http.Error(w, "a live start comes through the node, with its session headers", http.StatusBadRequest)
			return
		}
		var media int64
		if v := r.URL.Query().Get("bytes"); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 || n > maxMedia {
				http.Error(w, "bytes is how much media to publish, from 0 to a gibibyte", http.StatusBadRequest)
				return
			}
			media = n
		}
		channels, err := createChannels(client, control, token)
		if err != nil {
			http.Error(w, "creating channels: "+err.Error(), http.StatusBadGateway)
			return
		}
		for _, ch := range channels {
			if err := publish(client, ch.InternalURL+"/0", []byte("hello from "+session)); err != nil {
				http.Error(w, "publishing to "+ch.Name+": "+err.Error(), http.StatusBadGateway)
				return
			}
		}
		answer := LiveStart{Session: session, Channels: channels}
		started := time.Now()
		segment := bytes.Repeat([]byte{'m'}, segmentBytes)
		for seq := 1; answer.PublishedBytes < media; seq++ {
			n := min(media-answer.PublishedBytes, segmentBytes)
			if err := publish(client, fmt.Sprintf("%s/%d", channels[0].InternalURL, seq), segment[:n]); err != nil {
				http.Error(w, "publishing media: "+err.Error(), http.StatusBadGateway)
				return
			}
			answer.PublishedBytes += n
		}
		if media > 0 {
			answer.PublishMs = time.Since(started).Milliseconds()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answer)
	}
}

func createChannels(client *http.Client, control, token string) ([]Channel, error) {
	req, err := http.NewRequest(http.MethodPost, control+"/channels",
		strings.NewReader(`{"channels":[{"name":"out","mime_type":"text/plain"}]}`))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Livepeer-Session-Token", token)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("node answered %d: %s", resp.StatusCode, body)
	}
	var answer struct {
		Channels []Channel `json:"channels"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || len(answer.Channels) == 0 {
		return nil, fmt.Errorf("node answered with no channels: %s", body)
	}
	return answer.Channels, nil
}

func publish(client *http.Client, url string, segment []byte) error {
	resp, err := client.Post(url, "text/plain", bytes.NewReader(segment))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("node answered %d: %s", resp.StatusCode, body)
	}
	return nil
}

// events keeps the session events the relay tells the app, per session, so a
// test can ask what the app was told.
type events struct {
	mu     sync.Mutex
	seen   map[string][]string
	refuse int // how many of the next events to answer 503
}

// turnAway serves POST /v1/live/events/refuse?next=N: the app answers 503 to
// its next N events and keeps none of them, as an app starting again would.
func (ev *events) turnAway(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.URL.Query().Get("next"))
	if err != nil || n < 0 {
		http.Error(w, "next is how many events to turn away", http.StatusBadRequest)
		return
	}
	ev.mu.Lock()
	ev.refuse = n
	ev.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// tell serves POST /v1/live/events.
func (ev *events) tell(w http.ResponseWriter, r *http.Request) {
	var e struct {
		Event   string `json:"event"`
		Session string `json:"session"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&e); err != nil || e.Event == "" || e.Session == "" {
		http.Error(w, "a session event is JSON with event and session", http.StatusBadRequest)
		return
	}
	ev.mu.Lock()
	defer ev.mu.Unlock()
	if ev.refuse > 0 {
		ev.refuse--
		http.Error(w, "starting again", http.StatusServiceUnavailable)
		return
	}
	ev.seen[e.Session] = append(ev.seen[e.Session], e.Event)
	w.WriteHeader(http.StatusNoContent)
}

// list serves GET /v1/live/events?session=…
func (ev *events) list(w http.ResponseWriter, r *http.Request) {
	ev.mu.Lock()
	seen := append([]string{}, ev.seen[r.URL.Query().Get("session")]...)
	ev.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(seen)
}
