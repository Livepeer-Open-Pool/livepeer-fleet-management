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
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	nodestore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/logging"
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
	node, err := nodestore.New(cfg.NodeURL, &http.Client{})
	if err != nil {
		return err
	}
	handler, err := runtime.Handler(cfg.Deployments, log)
	if err != nil {
		return err
	}

	// Listen before registering: the node may send work as soon as it accepts
	// the first heartbeat.
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	failed := make(chan error, 1) // the endpoint stopping on its own ends the relay
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			failed <- err
			cancel()
		}
	}()
	log.Info("listening", "event", "start", "listen", cfg.Listen, "deployments", len(cfg.Deployments))

	registrar := service.NewRegistrar(cfg, node, service.NewSessions(log), relaystore.NewCredential(cfg.StateDir), log)
	_ = registrar.Run(runCtx) // unregisters before returning

	// Unregistered, the node sends nothing new; let what is running finish.
	drain, done := context.WithTimeout(context.Background(), drainTimeout)
	defer done()
	_ = server.Shutdown(drain)
	log.Info("stopped", "event", "stop")
	select {
	case err := <-failed:
		return fmt.Errorf("the runner endpoint stopped: %w", err)
	default:
		return nil
	}
}
