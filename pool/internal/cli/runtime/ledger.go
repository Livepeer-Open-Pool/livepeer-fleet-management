package runtime

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"text/tabwriter"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

var monday = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

var ledgerCommands = []command{
	{name: "windows", about: "each payout week: its state, what it redeemed, each owner's usage", run: listWindows},
	{name: "batch", args: "<monday>", about: "what a closed week pays, as 2026-11-02, to check before approving it", min: 1, max: 1,
		run: showBatch},
}

func listWindows(ctx context.Context, env Env, _ []string, asJSON bool) error {
	var list contracts.WindowList
	if err := env.Client.Do(ctx, "GET", "/v1/windows", nil, &list); err != nil {
		return err
	}
	return show(env, asJSON, list, windows)
}

func showBatch(ctx context.Context, env Env, args []string, asJSON bool) error {
	if !monday.MatchString(args[0]) {
		return fmt.Errorf("%w: openpool batch %s", errUsage, args[0])
	}
	var b contracts.Batch
	if err := env.Client.Do(ctx, "GET", "/v1/windows/"+url.PathEscape(args[0])+"/batch", nil, &b); err != nil {
		return err
	}
	return show(env, asJSON, b, batch)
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
