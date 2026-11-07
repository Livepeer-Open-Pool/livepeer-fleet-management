// Command pool-redemption-reader reads the tickets the node settled from its
// payments database, read-only, beside the node and as the node's user, and
// delivers them to the pool's ledger. It stops when the database has
// migrations it was not tested against.
//
//	pool-redemption-reader -config reader.json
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

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/logging"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/config"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/store"
)

func main() {
	path := flag.String("config", "reader.json", "the redemption reader's JSON config")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *path); err != nil {
		fmt.Fprintln(os.Stderr, "pool-redemption-reader:", err)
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
	payments, err := store.OpenPayments(cfg.PaymentsDatabase)
	if err != nil {
		return err
	}
	defer payments.Close()
	ticker := time.NewTicker(cfg.PollEvery)
	defer ticker.Stop()
	pool := runtime.Pool{API: cfg.PoolAPI, Token: cfg.PoolToken, NodeID: cfg.NodeID, HTTP: &http.Client{Timeout: 30 * time.Second}}
	log := logging.New(os.Stdout, "pool-redemption-reader")
	log.Info("reading the node's payments database", "event", "start", "node", cfg.NodeID, "pool", cfg.PoolAPI,
		"every", cfg.PollEvery.String())
	return runtime.Run(ctx, service.NewReader(payments), pool, ticker.C, log)
}
