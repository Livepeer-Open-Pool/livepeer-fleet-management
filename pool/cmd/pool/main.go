// Command pool runs Open Pool's service. It keeps the pool's ledger: it
// reads fleet control's usage log by number, through the Control API, and
// serves the pool's API, where the redemption reader delivers what the node
// settled. Each record and each redemption is booked once, in its payout
// window, from the first day the pool counts, and each window closes into
// the batch the settlement rule gives once its end and the settle delay
// have passed. It signs people in: members with their wallet, the operator
// with a code mailed to them. It keeps the terms of service, which the
// operator publishes, and takes applications to join, signed by the
// applicant's wallet. Approving one registers the new member's servers with
// fleet control, owned by the member; a server fleet control cannot take
// then is registered on a later pass. Members read their servers from fleet
// control, take each server's credential through it, and ask for more
// servers, which the operator approves as an application's. The operator
// changes the commission and whether batches need approval, which config
// gives only first values for, and reads the audit log of every operator
// action, each written in the transaction that made its change. The
// operator bans members: every instance of their servers is held out of
// rotation and every credential replaced, and lifting the ban releases the
// holds; either is applied on a later pass when fleet control does not
// answer. Each closed week becomes a payout, its lines to members' sign-in
// addresses, which the operator approves, or the pool approves itself when
// batches need no approval. The payout wallet, when the config names one,
// sends approved payouts, each payment once, on the chain the config names.
// Members read their earnings, week by week, with the transactions that
// paid them. The operator's fleet calls from the admin site are forwarded
// to fleet control, under /fleet/, with the pool's own token; the sites
// the config lists may call the pool's API from a browser.
//
//	pool -config pool.json
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"

	forwardingruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/forwarding/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/config"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/runtime"
	ledgerservice "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	ledgertypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	payoutsconfig "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/config"
	payoutsruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/runtime"
	payoutsservice "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/service"
	payoutsstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/store"
	peopleconfig "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/config"
	peopleruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/runtime"
	peopleservice "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/service"
	peoplestore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/store"
	peopletypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/clock"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/configfile"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/cors"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/logging"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/mail"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/metrics"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/tracing"
	publicruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/public/runtime"
	publicservice "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/public/service"
	settingsconfig "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/config"
	settingsruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/runtime"
	settingsservice "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/service"
	settingsstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/store"
	signinconfig "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/config"
	signinruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/runtime"
	signinservice "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/service"
	signinstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/store"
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
	sections, rest, err := configfile.Split(data, "sign_in", "mail", "people", "settings", "payouts", "sites")
	if err != nil {
		return err
	}
	cfg, err := config.Parse(rest, os.ReadFile)
	if err != nil {
		return err
	}
	signIn, err := signinconfig.Parse(sections["sign_in"], os.ReadFile)
	if err != nil {
		return err
	}
	region, err := peopleconfig.Parse(sections["people"])
	if err != nil {
		return err
	}
	first, err := settingsconfig.Parse(sections["settings"])
	if err != nil {
		return err
	}
	wallet, paying, err := payoutsconfig.Parse(sections["payouts"], os.ReadFile)
	if err != nil {
		return err
	}
	origins, err := cors.Parse(sections["sites"])
	if err != nil {
		return err
	}
	fleetAPI, err := url.Parse(cfg.ControlAPI)
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout, "pool")
	// The pool's one clock: the real one, unless a test stack moves it ahead.
	payoutChain := int64(0)
	if paying {
		payoutChain = wallet.ChainID
	}
	now, err := clock.New(cfg.ClockOffset, payoutChain, time.Now)
	if err != nil {
		return err
	}
	if cfg.ClockOffset != 0 {
		log.Warn("the pool's clock runs ahead of the real one", "event", "clock_offset", "offset", cfg.ClockOffset.String())
	}
	mailer, err := mail.New(sections["mail"], os.ReadFile, log)
	if err != nil {
		return err
	}
	tokens, err := session.NewTokens(signIn.SessionSecret, signIn.SessionTTL, now)
	if err != nil {
		return err
	}
	// The audit log's table comes first: every domain writes its entries
	// into it, in the transactions that make the changes.
	auditLog, err := audit.Open(cfg.Database)
	if err != nil {
		return err
	}
	defer auditLog.Close()
	ledger, err := store.Open(cfg.Database)
	if err != nil {
		return err
	}
	defer ledger.Close()
	settingsStore, err := settingsstore.Open(cfg.Database, first, now())
	if err != nil {
		return err
	}
	defer settingsStore.Close()
	settings := &settingsservice.Settings{Store: settingsStore, Now: now}
	payoutsStore, err := payoutsstore.Open(cfg.Database)
	if err != nil {
		return err
	}
	defer payoutsStore.Close()
	people, err := peoplestore.Open(cfg.Database)
	if err != nil {
		return err
	}
	defer people.Close()

	mux := http.NewServeMux()
	api := runtime.API{Ledger: ledger, ReaderTokenSHA256: cfg.ReaderTokenSHA256, OperatorTokenSHA256: cfg.APITokenSHA256,
		CountsFrom: cfg.CountsFrom, Now: now, Log: log}
	mux.Handle("/", api.Handler())
	gate := session.Gate{Tokens: tokens, OperatorTokenSHA256: cfg.APITokenSHA256}
	memory := signinstore.NewMemory()
	signinruntime.API{
		Wallet: &signinservice.Wallet{Store: memory, Tokens: tokens, Domains: signIn.Domains, ChainID: signIn.ChainID, Now: now},
		Operator: &signinservice.Operator{Store: memory, Tokens: tokens, Mail: mailer, Email: signIn.OperatorEmail, Now: now,
			Log: log},
		Log: log,
	}.Register(mux)
	fleet := peopleruntime.Fleet{API: cfg.ControlAPI, Token: cfg.ControlToken, HTTP: &http.Client{Timeout: 30 * time.Second}}
	applications := &peopleservice.Applications{
		Store: people, Mail: mailer, Fleet: fleet, Region: region.Region, RegionName: region.RegionName,
		AdminSite: region.AdminSite, OperatorEmail: signIn.OperatorEmail, Now: now, NewID: peopleservice.RandomID, Log: log,
	}
	members := &peopleservice.Members{
		Store: people, Mail: mailer, Fleet: fleet, Region: region.Region, RegionName: region.RegionName,
		AdminSite: region.AdminSite, OperatorEmail: signIn.OperatorEmail, Now: now, NewID: peopleservice.RandomID, Log: log,
	}
	peopleruntime.API{
		Terms:        &peopleservice.Terms{Store: people, Now: now},
		Applications: applications,
		Members:      members,
		Fleet:        fleet,
		Gate:         gate,
		Log:          log,
	}.Register(mux)
	settingsruntime.API{Settings: settings, Audit: auditLog, Gate: gate, Log: log}.Register(mux)
	payouts := &payoutsservice.Payouts{
		Store: payoutsStore, Ledger: ledger, Members: people, NeedApproval: settings.BatchesNeedApproval, Mail: mailer,
		OperatorEmail: signIn.OperatorEmail, Region: region.Region, RegionName: region.RegionName, AdminSite: region.AdminSite,
		CountsFrom: cfg.CountsFrom, Now: now, Log: log, MemberOf: members.Active,
		Weeks: func(ctx context.Context) ([]ledgertypes.WindowSummary, error) {
			return ledgerservice.Windows(ctx, ledger, cfg.CountsFrom, now())
		},
	}
	var sender *payoutsservice.Sender
	if paying {
		// The RPC address may hold its provider's key: no error says it.
		client, err := ethclient.DialContext(ctx, wallet.RPC)
		if err != nil {
			return fmt.Errorf("the payout chain: %w", payoutsservice.Quiet(err, wallet.RPC))
		}
		defer client.Close()
		chain := payoutsservice.WithoutAddress(client, wallet.RPC)
		sender = &payoutsservice.Sender{Store: payoutsStore, Chain: chain, Key: wallet.Key, ChainID: wallet.ChainID,
			ReplaceAfter: wallet.ReplaceAfter, Now: now, Log: log}
		log.Info("the payout wallet sends approved payouts", "event", "payout_wallet", "address",
			crypto.PubkeyToAddress(wallet.Key.PublicKey).Hex(), "chain_id", wallet.ChainID)
	} else {
		log.Warn("no payout wallet: payouts are approved and not sent", "event", "payout_wallet_missing")
	}
	payoutsruntime.API{Payouts: payouts, Sender: sender, Gate: gate, Log: log}.Register(mux)
	forwardingruntime.Forward{Control: fleetAPI, Token: cfg.ControlToken, Gate: gate, Audit: auditLog, Now: now, Log: log,
		MembersServer: func(ctx context.Context, id string) (bool, error) {
			_, err := people.Server(ctx, id)
			if errors.As(err, new(peopletypes.NotFound)) {
				return false, nil
			}
			return err == nil, err
		},
	}.Register(mux)
	publicruntime.API{Public: &publicservice.Public{
		Region: region.Region, RegionName: region.RegionName, CountsFrom: cfg.CountsFrom,
		Settings: func(ctx context.Context) (string, bool, error) {
			s, err := settings.Get(ctx)
			return s.Commission, s.BatchesNeedApproval, err
		},
		Terms:   people.TermsInForce,
		Members: people.Members,
		Weeks:   payouts.Weeks,
		Batch: func(ctx context.Context, w ledgertypes.Window) (ledgertypes.Batch, error) {
			b, _, err := ledger.Batch(ctx, w)
			return b, err
		},
		Fleet: publicruntime.Fleet{API: cfg.ControlAPI, Token: cfg.ControlToken, HTTP: &http.Client{Timeout: 10 * time.Second}},
	}, Now: now, Log: log}.Register(mux)
	// Traces, to the collector the config names; none without one.
	tracer := tracing.New("pool", cfg.OTLPEndpoint, log)
	go tracer.Run(ctx, 2*time.Second)
	handler := tracer.Handler(cors.Wrap(origins, mux))
	if cfg.MetricsListen != "" {
		// The pool's metrics, on a listener of their own: its API is public.
		reg := metrics.New()
		poolMetrics(reg, people.Members, func(ctx context.Context) (int, error) {
			waiting, err := people.Applications(ctx, peopletypes.Pending, "")
			return len(waiting), err
		}, payoutsStore.Payouts)
		handler = reg.HTTP("pool_api", handler)
		l, err := net.Listen("tcp", cfg.MetricsListen)
		if err != nil {
			return err
		}
		go func() { _ = reg.Serve(ctx, l, log) }()
	}
	srv := &http.Server{Addr: cfg.Listen, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- srv.ListenAndServe() }()
	log.Info("listening", "event", "start", "listen", cfg.Listen, "region", region.Region,
		"counts_from", cfg.CountsFrom.Format("2006-01-02"))

	control := runtime.Control{API: cfg.ControlAPI, Token: cfg.ControlToken, HTTP: &http.Client{Timeout: 30 * time.Second}}
	ticker := time.NewTicker(cfg.PollEvery)
	defer ticker.Stop()
	ran := make(chan error, 1)
	rules := runtime.Settings{CountsFrom: cfg.CountsFrom, SettleDelay: cfg.SettleDelay, Commission: settings.Commission}
	go func() { ran <- runtime.Run(ctx, ledger, control, rules, now, ticker.C, log) }()
	registerEvery := time.NewTicker(30 * time.Second)
	defer registerEvery.Stop()
	go peopleruntime.Repeat(ctx, registerEvery.C, applications.RegisterWaiting, members.ApplyStandings)
	payoutEvery := time.NewTicker(10 * time.Second)
	defer payoutEvery.Stop()
	go payoutsruntime.Run(ctx, payouts, sender, payoutEvery.C)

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
