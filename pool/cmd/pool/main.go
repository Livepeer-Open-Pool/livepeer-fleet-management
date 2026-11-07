// Command pool runs Open Pool's service. So far it keeps the pool's ledger:
// it reads fleet control's usage log by number, through the Control API, and
// books each record once, in its payout window.
//
//	pool -config pool.json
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

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/config"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/logging"
)

func main() {
	path := flag.String("config", "pool.json", "the pool service's JSON config")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *path); err != nil {
		fmt.Fprintln(os.Stderr, "pool:", err)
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
	ledger, err := store.Open(cfg.Database)
	if err != nil {
		return err
	}
	defer ledger.Close()
	control := runtime.Control{API: cfg.ControlAPI, Token: cfg.ControlToken, HTTP: &http.Client{Timeout: 30 * time.Second}}
	ticker := time.NewTicker(cfg.PollEvery)
	defer ticker.Stop()
	return runtime.Run(ctx, ledger, control, ticker.C, logging.New(os.Stdout, "pool"))
}
