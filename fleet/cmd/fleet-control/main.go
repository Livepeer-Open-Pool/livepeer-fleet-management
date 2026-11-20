// Command fleet-control runs fleet control: the system of record for an
// operator's deployments, servers and their credentials, served through the
// Control API (contracts/openapi/control-api.yaml). It also moves rollouts on,
// and removes retiring servers once they are done.
//
//	fleet-control -config control.json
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

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/config"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/logging"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/metrics"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tracing"
)

// relayWait is how long a relay's request for its config waits for a change.
const relayWait = 30 * time.Second

func main() {
	path := flag.String("config", "control.json", "fleet control's JSON config")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *path); err != nil {
		fmt.Fprintln(os.Stderr, "fleet-control:", err)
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
	log := logging.New(os.Stdout, "fleet-control")
	s, err := store.Open(cfg.Database)
	if err != nil {
		return err
	}
	defer s.Close()
	key, err := store.LoadOrCreateKey(cfg.SigningKeyFile)
	if err != nil {
		return err
	}
	control := service.New(s)
	control.Key, control.NodeAddress = key, cfg.NodeAddress
	api := runtime.API{Control: control, OperatorSHA256: cfg.APITokenSHA256, RelaySHA256: cfg.RelayTokenSHA256,
		RelayWait: relayWait, ConsoleOrigins: cfg.ConsoleOrigins, Agent: types.AgentSetup{Image: cfg.Agent.Image, RelayURL: cfg.Agent.RelayURL, RelayQUIC: cfg.Agent.RelayQUIC, RelayCA: cfg.Agent.RelayCA}, Log: log}
	// Traces, to the collector the config names; none without one.
	tracer := tracing.New("fleet-control", cfg.OTLPEndpoint, log)
	handler := tracer.Handler(api.Handler())
	go tracer.Run(ctx, 2*time.Second)
	if cfg.MetricsListen != "" {
		// Fleet control's metrics, on a listener of their own.
		reg := metrics.New()
		runtime.Metrics(reg, control, cfg.Agent.Image)
		handler = reg.HTTP("fleet_control_api", handler)
		l, err := net.Listen("tcp", cfg.MetricsListen)
		if err != nil {
			return err
		}
		go func() { _ = reg.Serve(ctx, l, log) }()
	}
	server := &http.Server{Addr: cfg.Listen, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go api.Maintain(ctx, 5*time.Second)
	served := make(chan error, 1)
	go func() { served <- server.ListenAndServe() }()
	log.Info("listening", "event", "start", "listen", cfg.Listen, "database", cfg.Database)
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	drain, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	if err := server.Shutdown(drain); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("stopped", "event", "stop")
	return nil
}
