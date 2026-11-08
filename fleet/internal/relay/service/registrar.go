package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/config"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

const (
	// defaultInterval is used until the node says otherwise.
	defaultInterval = 5 * time.Second
	// retryAfter is how long to wait after a heartbeat fails.
	retryAfter = 2 * time.Second
	// unregisterTimeout bounds the goodbye on shutdown.
	unregisterTimeout = 5 * time.Second
	// earliest is the least time between heartbeats sent early because the
	// connected servers changed.
	earliest = time.Second
	// maxCapacity is the most the node takes for one app.
	maxCapacity = 10000
)

// Registrar keeps a relay's deployments registered with the node, and follows
// the node's o2r channel for the sessions it opens on them. Beat and Run are
// not safe to call from more than one goroutine.
type Registrar struct {
	cfg         config.Config
	node        Node
	fleet       *Fleet
	sessions    *Sessions
	credentials Credentials
	log         *slog.Logger

	loaded      bool   // whether the saved credential has been read
	reattaching bool   // whether the credential came from before a restart
	secret      string // the runner's own credential; empty until registered
	channel     string // the o2r channel being followed
	stop        context.CancelFunc
	ended       chan struct{} // closed when the subscription returns
}

// NewRegistrar returns a registrar for cfg's deployments.
func NewRegistrar(cfg config.Config, node Node, fleet *Fleet, sessions *Sessions, credentials Credentials, log *slog.Logger) *Registrar {
	return &Registrar{cfg: cfg, node: node, fleet: fleet, sessions: sessions, credentials: credentials, log: log}
}

// Snapshot is the heartbeat that registers every deployment in the catalog, at the
// operator's prices. The node replaces a runner's apps with each snapshot. A
// deployment served by servers takes their capacity; with none connected it
// stays registered, so its id and URL stay put, but unavailable.
func Snapshot(cfg config.Config, fleet *Fleet) nodetypes.HeartbeatRequest {
	deployments := fleet.Deployments()
	apps := make([]nodetypes.App, 0, len(deployments))
	for _, d := range deployments {
		capacity, status := min(fleet.Capacity(d.ID), maxCapacity), "ready"
		if capacity == 0 {
			capacity, status = 1, "unavailable" // the node takes no less than 1
		}
		apps = append(apps, nodetypes.App{
			ID:         d.AppID(cfg.RelayID),
			App:        d.Capability,
			RunnerURL:  strings.TrimRight(cfg.PublicURL, "/") + "/d/" + d.ID,
			Mode:       d.Mode,
			Capacity:   capacity,
			PriceInfo:  nodetypes.PriceInfo{Price: json.Number(d.PriceUSD), Currency: "usd", Unit: nodeUnit(d.PriceUnit)},
			Status:     status,
			Metadata:   d.Metadata,
			SessionIDs: []string{},
		})
	}
	return nodetypes.HeartbeatRequest{RunnerID: cfg.RelayID, Version: cfg.Version, Apps: apps}
}

// nodeUnit names a price unit as the node does: "fixed" is per request.
func nodeUnit(unit string) string {
	if unit == types.PerRequest {
		return "fixed"
	}
	return "hour"
}

// Beat sends one heartbeat and says when to send the next. The first beat
// uses the credential saved before a restart, if there is one. A refused
// credential means the node no longer knows this runner, so the next beat
// registers again with the bootstrap secret, under the same ids, and the
// sessions the node had end.
func (r *Registrar) Beat(ctx context.Context) (time.Duration, error) {
	if !r.loaded {
		r.loaded = true
		saved, err := r.credentials.Load()
		if err != nil {
			r.log.Warn("could not read the saved credential; registering afresh", "event", "credential_unreadable", "error", err)
		}
		r.secret, r.reattaching = saved, saved != ""
	}
	credential := r.secret
	if credential == "" {
		credential = r.cfg.BootstrapSecret
	}
	sent := time.Now()
	resp, err := r.node.Heartbeat(ctx, credential, Snapshot(r.cfg, r.fleet))
	if err != nil {
		var refusal *nodetypes.Refusal
		if errors.As(err, &refusal) && refusal.Status == http.StatusUnauthorized {
			r.secret, r.reattaching = "", false
			r.save("")
			// The node no longer knows this runner: it restarted, and its
			// sessions ended with it, though it will never release them.
			if ended := r.sessions.EndAll(time.Now()); ended > 0 {
				r.log.Warn("the node forgot this relay and its sessions; their usage ends now", "event", "sessions_ended_by_node",
					"sessions", ended)
			}
		}
		return retryAfter, err
	}
	if r.reattaching {
		r.reattaching = false
		r.log.Info("re-attached to the node with the saved credential", "event", "reattached", "runner_id", resp.RunnerID)
	}
	if resp.HeartbeatSecret != "" {
		if r.secret == "" {
			r.log.Info("registered with the node", "event", "registered", "runner_id", resp.RunnerID, "apps", len(resp.Apps))
		}
		r.secret = resp.HeartbeatSecret
		r.save(r.secret)
	}
	if resp.O2R != nil {
		r.follow(resp.O2R.URL)
	}
	// The answer lists each app's live sessions: those whose release was
	// lost on the o2r channel end now.
	listed := make(map[string][]string, len(resp.Apps))
	for _, app := range resp.Apps {
		listed[app.ID] = app.SessionIDs
	}
	r.sessions.Reconcile(listed, sent)
	interval, err := time.ParseDuration(resp.HeartbeatInterval)
	if err != nil || interval <= 0 {
		interval = defaultInterval
	}
	return interval, nil
}

// follow subscribes to the o2r channel at url, unless it already is and the
// subscription has not ended.
func (r *Registrar) follow(url string) {
	if url == r.channel && !r.subscriptionEnded() {
		return
	}
	r.unfollow()
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan struct{})
	r.channel, r.stop, r.ended = url, stop, ended
	go func() {
		defer close(ended)
		err := r.node.Subscribe(ctx, url, r.sessions.Observe)
		if ctx.Err() == nil {
			r.log.Warn("the o2r channel ended; following it again on the next heartbeat", "event", "o2r_ended", "error", err)
		}
	}()
}

func (r *Registrar) subscriptionEnded() bool {
	if r.ended == nil {
		return true
	}
	select {
	case <-r.ended:
		return true
	default:
		return false
	}
}

func (r *Registrar) unfollow() {
	if r.stop != nil {
		r.stop()
		<-r.ended
	}
	r.channel, r.stop, r.ended = "", nil, nil
}

// Run beats until ctx ends, then stops following the o2r channel and
// unregisters, so the node stops sending work at once rather than when the
// registration expires. When servers connect or leave it beats early, at
// most once a second, so the node's capacity follows the fleet.
func (r *Registrar) Run(ctx context.Context) error {
	select { // register nothing until the relay knows what it serves
	case <-r.fleet.Loaded():
	case <-ctx.Done():
		return nil
	}
	for {
		last := time.Now()
		next, err := r.Beat(ctx)
		if err != nil && ctx.Err() == nil {
			r.log.Warn("heartbeat failed", "event", "heartbeat_failed", "error", err)
		}
		if !r.wait(ctx, next, last) {
			r.unfollow()
			return r.unregister()
		}
	}
}

// wait returns when it is time to beat again: after next, or as soon as the
// fleet changes but no sooner than earliest after last. It reports false when
// ctx ends.
func (r *Registrar) wait(ctx context.Context, next time.Duration, last time.Time) bool {
	timer := time.NewTimer(next)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	case <-r.fleet.Changed():
	}
	soonest := time.NewTimer(time.Until(last.Add(earliest)))
	defer soonest.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-soonest.C:
		return true
	}
}

func (r *Registrar) unregister() error {
	if r.secret == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), unregisterTimeout)
	defer cancel()
	if err := r.node.Unregister(ctx, r.cfg.RelayID, r.secret); err != nil {
		r.log.Warn("unregister failed; the node drops the registration when it expires", "event", "unregister_failed", "error", err)
		return nil
	}
	r.log.Info("unregistered from the node", "event", "unregistered", "runner_id", r.cfg.RelayID)
	r.save("") // the node has forgotten the runner, so the credential is useless
	return nil
}

func (r *Registrar) save(secret string) {
	if err := r.credentials.Save(secret); err != nil {
		r.log.Warn("could not save the runner credential; a restart will wait for the node to expire the registration",
			"event", "credential_not_saved", "error", err)
	}
}
