// Command fleet-relay runs a relay: it registers its deployments with the node
// at the operator's prices, serves the runner endpoint the node proxies
// sessions into, and logs each session the node opens and closes.
//
//	fleet-relay -config relay.json
//
// The config names the file holding the node's bootstrap secret
// (node_bootstrap_secret_file); the relay config in dev/compose.yaml is an
// example.
package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	nodestore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/store"
	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/logging"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/metrics"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tracing"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/config"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	relaystore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/store"
)

// drainTimeout bounds how long in-flight requests may run after shutdown.
const drainTimeout = 30 * time.Second

func main() {
	path := flag.String("config", "relay.json", "the relay's JSON config")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *path); err != nil {
		fmt.Fprintln(os.Stderr, "fleet-relay:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cfg, err := config.Parse(data, os.ReadFile)
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout, "fleet-relay").With("relay_id", cfg.RelayID)
	// The relay reaches the node at its public address (RunnerServiceURL),
	// which the node's answers also name for the o2r channel, so the client
	// trusts that address's certificate.
	node, err := nodestore.New(cfg.NodeURL, nodestore.HTTPClient(cfg.NodeCAs))
	if err != nil {
		return err
	}
	// What the relay serves comes from fleet control. Until it answers, the
	// relay serves the catalog it kept from last time, if any.
	control, err := relaystore.NewControl(cfg.ControlURL, cfg.ControlToken, &http.Client{})
	if err != nil {
		return err
	}
	cache := relaystore.NewCatalogCache(cfg.StateDir)
	fleet := service.NewFleet(nil, nil)
	if cat, ok, err := cache.Load(); err != nil {
		log.Warn("could not read the kept catalog; waiting for fleet control", "event", "catalog_unreadable", "error", err)
	} else if ok {
		fleet.Update(cat)
		log.Info("serving the kept catalog until fleet control answers", "event", "catalog_kept", "revision", cat.Revision)
	}
	stop := service.Stopper(node, cfg.RelayID, log)
	fleet.OnDrop = stop
	sessions := service.NewSessions(fleet, cfg.RelayID, log)
	sessions.OnEvent = runtime.SessionEvents(fleet, log, runtime.EventRetry{})
	// Usage: metered from the node's session events and the requests that come
	// before them, kept in the outbox in the
	// state directory, and delivered to fleet control at least once.
	// What a relay that stopped had open is booked from its meter's last
	// checkpoint, ended then, before anything new is metered; and each of
	// those sessions, which the node still holds, is released on the node.
	meter := &service.Meter{Fleet: fleet, RelayID: cfg.RelayID}
	sessions.Meter = meter
	outbox, checkpoints := relaystore.NewOutbox(cfg.StateDir), relaystore.NewMeterCheckpoints(cfg.StateDir)
	if booked, lost, err := service.BookCheckpoint(meter, checkpoints, outbox); err != nil {
		log.Error("could not book the usage the relay held when it stopped", "event", "usage_unrecovered", "error", err)
	} else if booked > 0 || len(lost) > 0 {
		log.Info("booked the usage the relay held when it stopped", "event", "usage_recovered", "records", booked, "sessions_ended", len(lost))
		service.EndLost(sessions, lost, stop)
	}
	handler := runtime.Handler(fleet, sessions, log)

	// Listen before registering: the node may send work as soon as it accepts
	// the first heartbeat, and servers should be connected by then.
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Traces, to the collector the config names; none without one.
	tracer := tracing.New("fleet-relay", cfg.OTLPEndpoint, log)
	handler = tracer.Handler(handler)
	go tracer.Run(runCtx, 2*time.Second)
	if cfg.MetricsListen != "" {
		// The relay's own metrics, on a listener of their own.
		reg := metrics.New()
		runtime.Metrics(reg, fleet, meter, func() (int, error) {
			waiting, err := outbox.Pending(1 << 30)
			return len(waiting), err
		}, time.Now)
		handler = reg.HTTP("fleet_relay", handler)
		l, err := net.Listen("tcp", cfg.MetricsListen)
		if err != nil {
			return err
		}
		go func() { _ = reg.Serve(runCtx, l, log) }()
	}
	failed := make(chan error, 2) // an endpoint stopping on its own ends the relay
	runner, err := serve(cfg.Listen, handler, failed, cancel)
	if err != nil {
		return err
	}
	log.Info("listening", "event", "start", "version", cfg.Version, "listen", cfg.Listen, "control_url", cfg.ControlURL)
	tunnels, err := serve(cfg.TunnelListen, tunnelsFor(cfg, fleet, log).Handler(), failed, cancel)
	if err != nil {
		return err
	}
	servers := []*http.Server{runner, tunnels}
	log.Info("accepting tunnels", "event", "tunnels_start", "transport", "websocket", "listen", cfg.TunnelListen)
	if cfg.QUICListen != "" {
		quicTunnels, err := tunnel.ListenQUIC(cfg.QUICListen, &tls.Config{Certificates: []tls.Certificate{*cfg.TLS}}, tunnel.Options{})
		if err != nil {
			return err
		}
		defer quicTunnels.Close()
		go tunnelsFor(cfg, fleet, log).ServeQUIC(runCtx, quicTunnels)
		log.Info("accepting tunnels", "event", "tunnels_start", "transport", "quic", "listen", cfg.QUICListen)
	}

	go func() { _ = (&service.Sync{Control: control, Cache: cache, Fleet: fleet, Log: log}).Run(runCtx) }()
	tester := &service.Tester{Fleet: fleet, Prober: runtime.Prober{Files: runtime.KeepFiles(control)}, Reporter: control, Log: log,
		Interval: testInterval, Retry: testRetry, Now: time.Now, NewID: newResultID}
	go tester.Run(runCtx, time.Second)
	go (&service.Status{Fleet: fleet, Reporter: control, RelayID: cfg.RelayID, Log: log}).Run(runCtx, statusInterval)
	go (&service.Deliverer{Fleet: fleet, Sender: runtime.StateSender{}, Log: log, Now: time.Now}).Run(runCtx, time.Second)

	go (&service.UsageDelivery{Meter: meter, Outbox: outbox, Reporter: control, Checkpoints: checkpoints, Log: log,
		Now: time.Now}).Run(runCtx, time.Second)
	if cfg.NodeMetricsURL != "" {
		// A node that charges: what the relay metered is reconciled with what
		// the node charged, and drift is warned of.
		metrics := &http.Client{Timeout: 10 * time.Second}
		go (&service.Drift{Meter: meter, Fleet: fleet, RelayID: cfg.RelayID, Log: log}).Run(runCtx, driftInterval,
			func(ctx context.Context) (nodetypes.Charges, error) {
				return nodestore.Charges(ctx, metrics, cfg.NodeMetricsURL, cfg.RelayID)
			})
	}
	registrar := service.NewRegistrar(cfg, node, fleet, sessions, relaystore.NewCredential(cfg.StateDir), log)
	_ = registrar.Run(runCtx) // waits for a catalog; unregisters before returning

	// Unregistered, the node sends nothing new; let what is running finish.
	drain, done := context.WithTimeout(context.Background(), drainTimeout)
	defer done()
	for _, s := range servers {
		_ = s.Shutdown(drain)
	}
	log.Info("stopped", "event", "stop")
	select {
	case err := <-failed:
		return fmt.Errorf("an endpoint stopped: %w", err)
	default:
		return nil
	}
}

// serve listens on addr and serves handler until shut down. If the server
// stops on its own, it reports why on failed and cancels the relay.
func serve(addr string, handler http.Handler, failed chan<- error, cancel context.CancelFunc) (*http.Server, error) {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			failed <- fmt.Errorf("%s: %w", addr, err)
			cancel()
		}
	}()
	return server, nil
}

func tunnelsFor(cfg config.Config, fleet *service.Fleet, log *slog.Logger) runtime.Tunnels {
	return runtime.Tunnels{Fleet: fleet, NodeTLS: cfg.NodeTLSAddress, Log: log}
}

// driftInterval is how often the relay reconciles what it metered with what
// a node that charges charged.
const driftInterval = time.Minute

// statusInterval is how often the relay tells fleet control which servers
// are connected to it; service.StatusFresh in fleet control allows for four
// reports missed.
const statusInterval = 5 * time.Second

// testInterval is how often a connected instance in rotation is tested
// again: the go-livepeer pool's default. testRetry is how often one that is
// not is: its app may still be starting.
const (
	testInterval = 10 * time.Minute
	testRetry    = 30 * time.Second
)

// newResultID names a test result, so fleet control counts it once.
func newResultID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand does not fail on supported platforms
	return hex.EncodeToString(b)
}
