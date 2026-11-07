package runtime

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"text/tabwriter"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

var payoutCommands = []command{
	{name: "payouts", about: "each week's payout: its status, what it pays", run: listPayouts},
	{name: "payout", args: "<monday>", about: "one week's payout, line by line, with each payment", min: 1, max: 1, run: payout},
	{name: "include", args: "<monday> <owner>", about: "pay an owner's line in a payout waiting for approval", min: 2, max: 2,
		run: lineDecision(true)},
	{name: "exclude", args: "<monday> <owner>", about: "leave an owner's line unpaid in a payout waiting for approval", min: 2, max: 2,
		run: lineDecision(false)},
	{name: "approve-payout", args: "<monday>", about: "approve a week's payout; the payout wallet then pays it", min: 1, max: 1,
		run: payoutAction("approve")},
	{name: "retry", args: "<monday>", about: "put a payout's failed payments back in line", min: 1, max: 1, run: payoutAction("retry")},
	{name: "wallet", about: "the payout wallet: its address, chain, balance and what it owes", run: wallet},
}

func listPayouts(ctx context.Context, env Env, _ []string, asJSON bool) error {
	var list contracts.PayoutList
	if err := env.Client.Do(ctx, "GET", "/v1/payouts", nil, &list); err != nil {
		return err
	}
	return show(env, asJSON, list, func(out io.Writer, l contracts.PayoutList) error {
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "WEEK\tSTATUS\tPAYING (ETH)\tLINES\tAPPROVED\tPAID")
		for _, p := range l.Payouts {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\t%s\n", day(p.WindowStart), p.Status, ether(p.PayingWei), len(p.Lines),
				minute(p.ApprovedAt), minute(p.PaidAt))
		}
		return tw.Flush()
	})
}

func printPayout(out io.Writer, p contracts.Payout) error {
	fmt.Fprintf(out, "The week of %s: %s, paying %s of %s ETH", day(p.WindowStart), p.Status, ether(p.PayingWei), ether(p.PayableWei))
	if p.ApprovedAt != "" {
		fmt.Fprintf(out, "; approved %s by %s", minute(p.ApprovedAt), p.ApprovedBy)
	}
	if p.PaidAt != "" {
		fmt.Fprintf(out, "; paid %s", minute(p.PaidAt))
	}
	fmt.Fprintln(out)
	if p.Problem != "" {
		fmt.Fprintf(out, "Held up: %s\n", p.Problem)
	}
	fmt.Fprintln(out)
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "OWNER\tNAME\tADDRESS\tAMOUNT (ETH)\tLINE\tPAYMENT\tTX")
	for _, l := range p.Lines {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", l.OwnerID, l.DisplayName, l.Address, ether(l.AmountWei), l.State, l.Payment, l.TxHash)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for _, l := range p.Lines {
		if why := l.Reason + l.Problem; why != "" {
			fmt.Fprintf(out, "%s: %s %s\n", l.OwnerID, l.Reason, l.Problem)
		}
	}
	return nil
}

// week checks a Monday given as a word.
func week(arg, command string) error {
	if !monday.MatchString(arg) {
		return fmt.Errorf("%w: openpool %s takes a week's Monday, such as 2026-11-02, not %s", errUsage, command, arg)
	}
	return nil
}

func payout(ctx context.Context, env Env, args []string, asJSON bool) error {
	if err := week(args[0], "payout"); err != nil {
		return err
	}
	var p contracts.Payout
	if err := env.Client.Do(ctx, "GET", "/v1/payouts/"+args[0], nil, &p); err != nil {
		return err
	}
	return show(env, asJSON, p, printPayout)
}

func lineDecision(included bool) func(context.Context, Env, []string, bool) error {
	return func(ctx context.Context, env Env, args []string, asJSON bool) error {
		if err := week(args[0], "include"); err != nil {
			return err
		}
		var p contracts.Payout
		if err := env.Client.Do(ctx, "PUT", "/v1/payouts/"+args[0]+"/lines/"+url.PathEscape(args[1]),
			contracts.LineDecision{Included: included}, &p); err != nil {
			return err
		}
		return show(env, asJSON, p, printPayout)
	}
}

func payoutAction(action string) func(context.Context, Env, []string, bool) error {
	return func(ctx context.Context, env Env, args []string, asJSON bool) error {
		if err := week(args[0], action); err != nil {
			return err
		}
		var p contracts.Payout
		if err := env.Client.Do(ctx, "POST", "/v1/payouts/"+args[0]+"/"+action, nil, &p); err != nil {
			return err
		}
		return show(env, asJSON, p, printPayout)
	}
}

func wallet(ctx context.Context, env Env, _ []string, asJSON bool) error {
	var w contracts.PayoutWallet
	if err := env.Client.Do(ctx, "GET", "/v1/payout-wallet", nil, &w); err != nil {
		return err
	}
	return show(env, asJSON, w, func(out io.Writer, w contracts.PayoutWallet) error {
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		if !w.Configured {
			fmt.Fprintln(tw, "No payout wallet: payouts are approved and not sent.")
		} else {
			balance := "unknown"
			if w.BalanceWei != "" {
				balance = ether(w.BalanceWei) + " ETH"
			}
			fmt.Fprintf(tw, "Address\t%s\nChain\t%d\nBalance\t%s\n", w.Address, w.ChainID, balance)
		}
		fmt.Fprintf(tw, "Owed\t%s ETH\n", ether(w.OwedWei))
		if w.Problem != "" {
			fmt.Fprintf(tw, "Problem\t%s\n", w.Problem)
		}
		return tw.Flush()
	})
}
