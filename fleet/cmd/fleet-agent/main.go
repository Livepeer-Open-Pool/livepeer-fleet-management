// Command fleet-agent runs on a GPU server. It opens one tunnel to its relay,
// outbound, and serves the requests the relay sends over it by passing them to
// the apps on this server. The server opens no port and needs no DNS name.
//
//	fleet-agent -config agent.json
//
// The config names the relay's tunnel address, the file holding this server's
// credential, and the app of each deployment the server serves.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/config"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/logging"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
)

// dialTimeout bounds one attempt to open the tunnel.
const dialTimeout = 15 * time.Second

func main() {
	path := flag.String("config", "agent.json", "the agent's JSON config")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *path); err != nil {
		fmt.Fprintln(os.Stderr, "fleet-agent:", err)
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
	log := logging.New(os.Stdout, "fleet-agent").With("server_id", cfg.ServerID)
	header := http.Header{"Authorization": {"Bearer " + cfg.Credential}}
	dial := func(ctx context.Context) (tunnel.Session, error) {
		ctx, cancel := context.WithTimeout(ctx, dialTimeout)
		defer cancel()
		return tunnel.Dial(ctx, cfg.RelayURL, header, tunnel.Options{})
	}
	log.Info("starting", "event", "start", "relay_url", cfg.RelayURL, "apps", len(cfg.Apps))
	err = service.New(dial, runtime.Handler(cfg.Apps, log), log).Run(ctx)
	log.Info("stopped", "event", "stop")
	return err
}
