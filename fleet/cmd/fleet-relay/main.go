// Command fleet-relay runs a relay: it registers its deployments with the node
// at the operator's prices, serves the runner endpoint the node proxies
// sessions into, and logs each session the node opens and closes.
//
//	fleet-relay -config relay.json
//
// The config names the file holding the node's bootstrap secret
// (node_bootstrap_secret_file); dev/relay.json is an example.
package main

import (
	"context"
	"crypto/tls"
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
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/logging"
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
	// The node's answers name its public address (RunnerServiceURL) for the
	// o2r channel, so the client trusts that address's certificate too.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: cfg.NodeCAs}
	node, err := nodestore.New(cfg.NodeURL, &http.Client{Transport: transport})
	if err != nil {
		return err
	}
	fleet := service.NewFleet(cfg.Deployments, cfg.Servers)
	fleet.OnDrop = service.Stopper(node, cfg.RelayID, log)
	handler := runtime.Handler(cfg.Deployments, fleet, log)

	// Listen before registering: the node may send work as soon as it accepts
	// the first heartbeat, and servers should be connected by then.
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	failed := make(chan error, 2) // an endpoint stopping on its own ends the relay
	runner, err := serve(cfg.Listen, handler, failed, cancel)
	if err != nil {
		return err
	}
	log.Info("listening", "event", "start", "listen", cfg.Listen, "deployments", len(cfg.Deployments))
	servers := []*http.Server{runner}
	if len(cfg.Servers) > 0 {
		tunnels, err := serve(cfg.TunnelListen, tunnelsFor(cfg, fleet, log).Handler(), failed, cancel)
		if err != nil {
			return err
		}
		servers = append(servers, tunnels)
		log.Info("accepting tunnels", "event", "tunnels_start", "transport", "websocket", "listen", cfg.TunnelListen, "servers", len(cfg.Servers))
	}
	if cfg.QUICListen != "" {
		quicTunnels, err := tunnel.ListenQUIC(cfg.QUICListen, &tls.Config{Certificates: []tls.Certificate{*cfg.TLS}}, tunnel.Options{})
		if err != nil {
			return err
		}
		defer quicTunnels.Close()
		go tunnelsFor(cfg, fleet, log).ServeQUIC(runCtx, quicTunnels)
		log.Info("accepting tunnels", "event", "tunnels_start", "transport", "quic", "listen", cfg.QUICListen)
	}

	sessions := service.NewSessions(fleet, cfg.RelayID, log)
	sessions.OnEvent = runtime.SessionEvents(cfg.Deployments, fleet, log)
	registrar := service.NewRegistrar(cfg, node, fleet, sessions, relaystore.NewCredential(cfg.StateDir), log)
	_ = registrar.Run(runCtx) // unregisters before returning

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
	return runtime.Tunnels{Servers: cfg.Servers, Fleet: fleet, NodeTLS: cfg.NodeTLSAddress, Log: log}
}
