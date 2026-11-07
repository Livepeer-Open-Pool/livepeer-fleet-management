// Command pool runs Open Pool's service. So far it keeps the pool's ledger:
// it reads fleet control's usage log by number, through the Control API, and
// serves the pool's API, where the redemption reader delivers what the node
// settled. Each record and each redemption is booked once, in its payout
// window, from the first day the pool counts, and each window closes into
// the batch the settlement rule gives once its end and the settle delay
// have passed.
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
	log := logging.New(os.Stdout, "pool")
	api := runtime.API{Ledger: ledger, ReaderTokenSHA256: cfg.ReaderTokenSHA256, OperatorTokenSHA256: cfg.APITokenSHA256,
		CountsFrom: cfg.CountsFrom, Now: time.Now, Log: log}
	srv := &http.Server{Addr: cfg.Listen, Handler: api.Handler(), ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- srv.ListenAndServe() }()
	log.Info("listening", "event", "start", "listen", cfg.Listen, "counts_from", cfg.CountsFrom.Format("2006-01-02"))

	control := runtime.Control{API: cfg.ControlAPI, Token: cfg.ControlToken, HTTP: &http.Client{Timeout: 30 * time.Second}}
	ticker := time.NewTicker(cfg.PollEvery)
	defer ticker.Stop()
	ran := make(chan error, 1)
	settings := runtime.Settings{CountsFrom: cfg.CountsFrom, SettleDelay: cfg.SettleDelay, Commission: cfg.Commission}
	go func() { ran <- runtime.Run(ctx, ledger, control, settings, time.Now, ticker.C, log) }()

	select {
	case err := <-served:
		return err
	case err := <-ran:
		if err != nil {
			return err
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}
