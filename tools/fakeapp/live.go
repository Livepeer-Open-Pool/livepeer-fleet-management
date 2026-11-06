package fakeapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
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
}

// liveStart serves POST /v1/live/start, as a live runner does: it creates an
// "out" channel with the node's runner callback, at the control URL the node
// sent, and publishes one segment to it, "hello from <session>". The node's
// address in that URL is RunnerServiceURL, so this proves the app reaches it.
func liveStart(client *http.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, token := r.Header.Get("Livepeer-Session-Id"), r.Header.Get("Livepeer-Session-Token")
		control := strings.TrimRight(r.Header.Get("Livepeer-Session-Control"), "/")
		if session == "" || token == "" || control == "" {
			http.Error(w, "a live start comes through the node, with its session headers", http.StatusBadRequest)
			return
		}
		channels, err := createChannels(client, control, token)
		if err != nil {
			http.Error(w, "creating channels: "+err.Error(), http.StatusBadGateway)
			return
		}
		for _, ch := range channels {
			if err := publish(client, ch.InternalURL+"/0", "hello from "+session); err != nil {
				http.Error(w, "publishing to "+ch.Name+": "+err.Error(), http.StatusBadGateway)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(LiveStart{Session: session, Channels: channels})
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

func publish(client *http.Client, url, segment string) error {
	resp, err := client.Post(url, "text/plain", bytes.NewBufferString(segment))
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
