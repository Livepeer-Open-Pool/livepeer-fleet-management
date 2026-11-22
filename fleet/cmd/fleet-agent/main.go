// Command fleet-agent runs on a GPU server. It opens one tunnel to its relay,
// outbound, and serves the requests the relay sends over it by passing them to
// the apps on this server. The server opens no port and needs no DNS name.
//
//	fleet-agent -config agent.json
//
// The config names the relay's tunnel address, the file holding this server's
// credential, and the app of each deployment the server serves. Without
// -config, the agent reads its settings from its environment, as the command
// fleet control gives with each credential starts it.
package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/config"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/store"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/logging"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/metrics"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tracing"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
)

// Timeouts for one attempt to open the tunnel. QUIC's is short, so a network
// that drops UDP falls back to TCP 443 quickly.
const (
	dialTimeout     = 15 * time.Second
	quicDialTimeout = 5 * time.Second
)

func main() {
	path := flag.String("config", "", "the agent's JSON config; without it, the agent reads its environment")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *path); err != nil {
		fmt.Fprintln(os.Stderr, "fleet-agent:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, path string) error {
	cfg, err := settings(path)
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout, "fleet-agent").With("server_id", cfg.ServerID)
	log.Info("starting", "event", "start", "relay_url", cfg.RelayURL, "relay_quic", cfg.RelayQUIC, "apps", len(cfg.Apps))
	keeper := &service.Keeper{Key: cfg.OperatorKey, ServerID: cfg.ServerID, Store: store.NewStateFile(cfg.StateDir), Log: log}
	var runs func(string) (*url.URL, bool)
	var upgrader *service.Upgrader
	var nodePath *runtime.NodePath
	image := ""
	if cfg.ComposeProject != "" {
		// What image this agent runs, for fleet control to set beside the one
		// it wants: its own container's, when it has one by the name it was told.
		if image, err = store.ImageOf(ctx, cfg.AgentContainer); err != nil {
			log.Info("the agent cannot say what image it runs", "event", "agent_image_unknown", "container", cfg.AgentContainer, "error", err)
		} else {
			log.Info("the agent's image", "event", "agent_image", "image", image)
		}
		// An agent set aside for its successor, and started again by a
		// reboot before it could go, goes now: the server has its new one.
		if host, err := os.Hostname(); err == nil {
			if name, err := (store.Self{}).NameOf(ctx, host); err == nil && name == service.Aside(cfg.AgentContainer) {
				log.Info("a newer agent has this server; this one goes", "event", "agent_superseded", "container", name)
				return (store.Self{}).Remove(ctx, name)
			}
		}
		// Run the desired state with Docker Compose, and route to its apps.
		// The server's way to the node, for a state that names its address:
		// where the server does not reach it, the agent answers for its name
		// on its apps' networks and carries what arrives through the tunnel.
		nodePath = &runtime.NodePath{Log: log}
		applier := &service.Applier{Docker: store.Compose{Project: cfg.ComposeProject}, Container: cfg.AgentContainer, Node: nodePath, Log: log}
		keeper.OnChange = applier.Want
		if image != "" {
			// And replace this agent with the image the state names for it.
			upgrader = &service.Upgrader{Docker: store.Self{}, Container: cfg.AgentContainer, Image: image, Log: log}
			keeper.OnChange = func(state desired.Signed, file *desired.File) {
				applier.Want(state, file)
				upgrader.Want(file.AgentImage)
			}
		}
		runs = applier.Route
		go applier.Run(ctx)
	}
	if err := keeper.Load(); err != nil {
		log.Warn("the kept desired state does not hold; waiting for a new one", "event", "desired_state_unloaded", "error", err)
	}
	handler := http.NewServeMux()
	handler.Handle("PUT "+runtime.DesiredStatePath, runtime.DesiredState(keeper, image, log))
	handler.Handle("/", runtime.Handler(cfg.Apps, runs, log))
	var reg *metrics.Registry
	// Traces, to the collector the agent is told of; none without one.
	tracer := tracing.New("fleet-agent", cfg.OTLPEndpoint, log)
	go tracer.Run(ctx, 2*time.Second)
	served := tracer.Handler(handler)
	if cfg.MetricsListen != "" {
		reg = metrics.New()
		served = reg.HTTP("fleet_agent", served)
	}
	agent := service.New(dialers(cfg), served, log)
	agent.MoveEvery = cfg.QUICRetryEvery
	if nodePath != nil {
		nodePath.Use(agent.OpenToNode)
	}
	if reg != nil {
		// The agent's metrics, for whoever runs the server to scrape.
		reg.Gauge("fleet_agent_tunnel_open", "Whether the agent's tunnel to its relay is open: 1 or 0.", nil, func(emit metrics.Emit) {
			if open, _ := agent.Tunnels(); open {
				emit(1)
			} else {
				emit(0)
			}
		})
		reg.Total("fleet_agent_tunnel_opens_total", "Tunnels the agent has opened since it started, by transport.", []string{"transport"},
			func(emit metrics.Emit) {
				_, opens := agent.Tunnels()
				for transport, n := range opens {
					emit(float64(n), transport)
				}
			})
		l, err := net.Listen("tcp", cfg.MetricsListen)
		if err != nil {
			return err
		}
		go func() { _ = reg.Serve(ctx, l, log) }()
	}
	if upgrader != nil {
		upgrader.Tunnel = agent
		go upgrader.Run(ctx)
	}
	if cfg.NodeFallbackListen != "" {
		// This server cannot reach the node's public address: its apps reach
		// it here, and the agent carries them through the tunnel.
		l, err := net.Listen("tcp", cfg.NodeFallbackListen)
		if err != nil {
			return err
		}
		go runtime.ServeNodeFallback(ctx, l, agent.OpenToNode, log)
		log.Info("carrying the node's hostname through the tunnel", "event", "fallback_start", "listen", cfg.NodeFallbackListen)
	}
	err = agent.Run(ctx)
	log.Info("stopped", "event", "stop")
	return err
}

// dialers are the ways to open the tunnel, best first: QUIC when the config
// names the relay's QUIC address, then a WebSocket on TCP. An agent on TCP
// tries QUIC again, every quic_retry_every while nothing runs on its tunnel.
func dialers(cfg config.Config) []service.Dialer {
	var ds []service.Dialer
	if cfg.RelayQUIC != "" {
		host, _, _ := net.SplitHostPort(cfg.RelayQUIC)
		trust := &tls.Config{RootCAs: cfg.RelayCAs, ServerName: host, MinVersion: tls.VersionTLS13}
		dial := func(opts tunnel.Options) func(ctx context.Context) (tunnel.Session, error) {
			return func(ctx context.Context) (tunnel.Session, error) {
				ctx, cancel := context.WithTimeout(ctx, quicDialTimeout)
				defer cancel()
				return tunnel.DialQUIC(ctx, cfg.RelayQUIC, trust, cfg.Credential, opts)
			}
		}
		// An agent that fell back to TCP moves back to QUIC once it opens.
		ds = append(ds, service.Dialer{Transport: "quic", Dial: dial(tunnel.Options{}), Move: dial(tunnel.Options{Switch: true})})
	}
	header := http.Header{"Authorization": {"Bearer " + cfg.Credential}}
	return append(ds, service.Dialer{Transport: "websocket", Dial: func(ctx context.Context) (tunnel.Session, error) {
		ctx, cancel := context.WithTimeout(ctx, dialTimeout)
		defer cancel()
		return tunnel.Dial(ctx, cfg.RelayURL, header, tunnel.Options{})
	}})
}

// settings reads the agent's config from the file at path, or from its
// environment when there is no path.
func settings(path string) (config.Config, error) {
	if path == "" {
		return config.FromEnv(os.Getenv)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return config.Config{}, err
	}
	return config.Parse(data, os.ReadFile)
}
