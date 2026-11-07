// Package runtime is the pool CLI, openpool: the pool's API from a terminal,
// for the operator. Every command is one API call; the CLI keeps no state of
// its own.
package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/cli/store"
)

// Usage is what the CLI says when it is used wrongly.
const Usage = `usage: openpool [-api URL] [-token-file PATH] [--json] <command>

The pool's address comes from -api or OPENPOOL_API_URL; the operator's token
from OPENPOOL_TOKEN or a file (-token-file, else ~/.config/openpool/token).

  windows              each payout week: its state, what it redeemed, each owner's usage
  batch <monday>       what a closed week pays, as 2026-11-02, to check before approving it
`

// Env is what the CLI writes to and calls.
type Env struct {
	Out, Err io.Writer
	Client   *store.Client
}

// errUsage marks a command used wrongly.
var errUsage = errors.New("usage")

var monday = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

// Run runs the command args name, and returns its exit code: 0 when it
// succeeded, 1 when the pool refused or could not be reached, 2 when it was
// used wrongly.
func Run(ctx context.Context, args []string, env Env) int {
	global := flag.NewFlagSet("openpool", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	asJSON := global.Bool("json", false, "print the pool's answers as JSON")
	if err := global.Parse(args); err != nil || global.NArg() == 0 {
		fmt.Fprint(env.Err, Usage)
		return 2
	}
	err := dispatch(ctx, global.Args(), env, *asJSON)
	var refused *store.APIError
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage):
		fmt.Fprintf(env.Err, "%v\n\n%s", err, Usage)
		return 2
	case errors.As(err, &refused):
		fmt.Fprintf(env.Err, "openpool: %s\n", refused.Reason)
		return 1
	default:
		fmt.Fprintf(env.Err, "openpool: %v\n", err)
		return 1
	}
}

func dispatch(ctx context.Context, args []string, env Env, asJSON bool) error {
	switch {
	case args[0] == "windows" && len(args) == 1:
		var list contracts.WindowList
		if err := env.Client.Do(ctx, "GET", "/v1/windows", nil, &list); err != nil {
			return err
		}
		if asJSON {
			return printJSON(env.Out, list)
		}
		return windows(env.Out, list)
	case args[0] == "batch" && len(args) == 2 && monday.MatchString(args[1]):
		var b contracts.Batch
		if err := env.Client.Do(ctx, "GET", "/v1/windows/"+url.PathEscape(args[1])+"/batch", nil, &b); err != nil {
			return err
		}
		if asJSON {
			return printJSON(env.Out, b)
		}
		return batch(env.Out, b)
	}
	return fmt.Errorf("%w: openpool %s", errUsage, strings.Join(args, " "))
}

func windows(out io.Writer, list contracts.WindowList) error {
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "WEEK\tSTATE\tREDEEMED (ETH)\tUSAGE (USD)\tOWNERS\tCLOSED")
	for _, w := range list.Windows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%s\n", day(w.Start), w.State, ether(w.RedeemedWei), w.UsageUSD, len(w.Owners), minute(w.ClosedAt))
	}
	return tw.Flush()
}

func batch(out io.Writer, b contracts.Batch) error {
	fmt.Fprintf(out, "The week of %s, closed %s\n\n", day(b.WindowStart), minute(b.ClosedAt))
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintf(tw, "Pot\t%s ETH, %s ETH of it carried in\n", ether(b.PotWei), ether(b.CarriedInWei))
	fmt.Fprintf(tw, "Commission\t%s ETH (%s)\n", ether(b.CommissionWei), b.Commission)
	fmt.Fprintf(tw, "Payable\t%s ETH\n", ether(b.PayableWei))
	fmt.Fprintf(tw, "Usage\t$%s\n", b.UsageUSD)
	fmt.Fprintf(tw, "Remainder\t%s ETH\n", ether(b.RemainderWei))
	fmt.Fprintf(tw, "Carried out\t%s ETH\n", ether(b.CarriedOutWei))
	if err := tw.Flush(); err != nil {
		return err
	}
	if len(b.Lines) == 0 {
		_, err := fmt.Fprintln(out, "\nNothing was served, so the pot carries over to the next week.")
		return err
	}
	fmt.Fprintln(out)
	tw = tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "OWNER\tUSAGE (USD)\tPAYMENT (ETH)\tPAID")
	for _, l := range b.Lines {
		paid := "yes"
		if !l.Paid {
			paid = "kept"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", l.OwnerID, l.UsageUSD, ether(l.PaymentWei), paid)
	}
	return tw.Flush()
}

func printJSON(out io.Writer, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%s\n", data)
	return err
}

// ether writes a whole number of wei as an exact number of ether.
func ether(wei string) string {
	if len(wei) <= 18 {
		wei = strings.Repeat("0", 19-len(wei)) + wei
	}
	whole, frac := wei[:len(wei)-18], strings.TrimRight(wei[len(wei)-18:], "0")
	if frac == "" {
		return whole
	}
	return whole + "." + frac
}

func day(rfc3339 string) string {
	t, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return rfc3339
	}
	return t.UTC().Format("2006-01-02")
}

func minute(rfc3339 string) string {
	if rfc3339 == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339Nano, rfc3339)
	if err != nil {
		return rfc3339
	}
	return t.UTC().Format("2006-01-02 15:04 UTC")
}
