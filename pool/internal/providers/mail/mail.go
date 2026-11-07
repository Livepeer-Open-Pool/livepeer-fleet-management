// Package mail sends the pool's email, all of it to the operator: sign-in
// codes and notices that something waits for approval. Members are never
// emailed; the pool knows only their wallets. It sends through an API
// compatible with Resend's, from the config's "mail" section.
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrNotSetUp means the config has no mail section, so nothing was sent.
var ErrNotSetUp = errors.New("mail is not set up")

// Mailer sends one plain-text email.
type Mailer interface {
	Send(ctx context.Context, to, subject, text string) error
}

// New answers the mailer the config's "mail" section describes, reading the
// API key from the file it names with read. Without a section, it answers a
// mailer that sends nothing, logs that, and says so: it never logs what it
// would have sent, which may be a sign-in code.
func New(section []byte, read func(string) ([]byte, error), log *slog.Logger) (Mailer, error) {
	if len(bytes.TrimSpace(section)) == 0 {
		return notSetUp{log: log}, nil
	}
	var raw struct {
		API        string `json:"api"`
		APIKeyFile string `json:"api_key_file"`
		From       string `json:"from"`
	}
	dec := json.NewDecoder(bytes.NewReader(section))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("mail config: %w", err)
	}
	if raw.API == "" {
		raw.API = "https://api.resend.com"
	}
	api, err := url.Parse(strings.TrimRight(raw.API, "/"))
	if err != nil || (api.Scheme != "https" && api.Scheme != "http") || api.Host == "" {
		return nil, fmt.Errorf("mail config: api %q must be the mail API's address, such as https://api.resend.com", raw.API)
	}
	if raw.From == "" {
		return nil, errors.New("mail config: from must be the address mail is sent from")
	}
	key, err := read(raw.APIKeyFile)
	if err != nil {
		return nil, fmt.Errorf("mail config: api_key_file: %w", err)
	}
	r := resend{api: api.String(), key: strings.TrimSpace(string(key)), from: raw.From,
		http: &http.Client{Timeout: 20 * time.Second}}
	if r.key == "" {
		return nil, errors.New("mail config: api_key_file is empty")
	}
	return r, nil
}

type resend struct {
	api, key, from string
	http           *http.Client
}

func (r resend) Send(ctx context.Context, to, subject, text string) error {
	body, err := json.Marshal(map[string]any{"from": r.from, "to": []string{to}, "subject": subject, "text": text})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.api+"/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := r.http.Do(req)
	if err != nil {
		return fmt.Errorf("sending mail: %w", err)
	}
	defer res.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode/100 != 2 {
		var refusal struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(answer, &refusal)
		return fmt.Errorf("sending mail: %d: %s", res.StatusCode, refusal.Message)
	}
	return nil
}

type notSetUp struct{ log *slog.Logger }

func (n notSetUp) Send(context.Context, string, string, string) error {
	n.log.Warn("mail is not set up, so nothing was sent", "event", "mail_not_set_up")
	return ErrNotSetUp
}
