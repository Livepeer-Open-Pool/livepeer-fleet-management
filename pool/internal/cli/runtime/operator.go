package runtime

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

var operatorCommands = []command{
	{name: "settings", about: "the commission, and whether batches need approval", run: settings},
	{name: "set-commission", args: "<fraction>", about: "change the commission, such as 0.15; a week closes at the one in force", min: 1,
		max: 1, run: setCommission},
	{name: "set-approval", args: "<on|off>", about: "whether the operator approves each payout before it is paid", min: 1, max: 1,
		run: setApproval},
	{name: "audit", args: "[before]", about: "every operator action, newest first; before is a seq, for older ones", max: 1, run: auditLog},
}

func printSettings(out io.Writer, s contracts.Settings) error {
	approval := "no"
	if s.BatchesNeedApproval {
		approval = "yes"
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintf(tw, "Commission\t%s\nBatches need approval\t%s\n", s.Commission, approval)
	return tw.Flush()
}

func settings(ctx context.Context, env Env, _ []string, asJSON bool) error {
	var s contracts.Settings
	if err := env.Client.Do(ctx, "GET", "/v1/settings", nil, &s); err != nil {
		return err
	}
	return show(env, asJSON, s, printSettings)
}

// change reads the settings in force, changes them and puts them back.
func change(ctx context.Context, env Env, asJSON bool, edit func(*contracts.Settings)) error {
	var s contracts.Settings
	if err := env.Client.Do(ctx, "GET", "/v1/settings", nil, &s); err != nil {
		return err
	}
	edit(&s)
	if err := env.Client.Do(ctx, "PUT", "/v1/settings", s, &s); err != nil {
		return err
	}
	return show(env, asJSON, s, printSettings)
}

func setCommission(ctx context.Context, env Env, args []string, asJSON bool) error {
	return change(ctx, env, asJSON, func(s *contracts.Settings) { s.Commission = args[0] })
}

func setApproval(ctx context.Context, env Env, args []string, asJSON bool) error {
	if args[0] != "on" && args[0] != "off" {
		return fmt.Errorf("%w: openpool set-approval takes on or off, not %s", errUsage, args[0])
	}
	return change(ctx, env, asJSON, func(s *contracts.Settings) { s.BatchesNeedApproval = args[0] == "on" })
}

func auditLog(ctx context.Context, env Env, args []string, asJSON bool) error {
	path := "/v1/audit"
	if len(args) == 1 {
		before, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil || before < 1 {
			return fmt.Errorf("%w: openpool audit takes an entry's seq, such as 7, not %s", errUsage, args[0])
		}
		path += "?before=" + args[0]
	}
	var page contracts.AuditPage
	if err := env.Client.Do(ctx, "GET", path, nil, &page); err != nil {
		return err
	}
	return show(env, asJSON, page, func(out io.Writer, p contracts.AuditPage) error {
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "SEQ\tWHEN\tWHO\tACTION\tSUBJECT\tDETAIL")
		for _, e := range p.Entries {
			fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\n", e.Seq, minute(e.At), e.Actor, e.Action, e.Subject,
				strings.Join(strings.Fields(e.Detail), " "))
		}
		if err := tw.Flush(); err != nil {
			return err
		}
		if p.NextBefore > 0 {
			_, err := fmt.Fprintf(out, "\nolder: openpool audit %d\n", p.NextBefore)
			return err
		}
		return nil
	})
}
