package runtime

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// whoami says whose token the CLI carries.
func (c *command) whoami(args []string) error {
	if err := want(args, 0, "whoami"); err != nil {
		return err
	}
	var me contracts.SignedIn
	if err := c.call(http.MethodGet, "/v1/whoami", nil, &me); err != nil {
		return err
	}
	return c.show(me, func(w io.Writer) {
		if me.Owner {
			fmt.Fprintf(w, "%s: holds the token in fleet control's config, and adds and removes operators\n", me.Name)
			return
		}
		fmt.Fprintln(w, me.Name)
	})
}

// operators lists the named operators.
func (c *command) operators(args []string) error {
	if err := want(args, 0, "operators"); err != nil {
		return err
	}
	var list contracts.OperatorAccountList
	if err := c.call(http.MethodGet, "/v1/operators", nil, &list); err != nil {
		return err
	}
	return c.show(list, func(w io.Writer) {
		rows := [][]string{}
		for _, o := range list.Operators {
			rows = append(rows, []string{o.Name, o.CreatedAt})
		}
		table(w, []string{"NAME", "SINCE"}, rows)
	})
}

// operator adds an operator, showing their token once, or removes one.
func (c *command) operator(args []string) error {
	if len(args) != 2 || (args[0] != "add" && args[0] != "remove") {
		return fmt.Errorf("%w: fleet operator add|remove <name>", errUsage)
	}
	name := args[1]
	if args[0] == "remove" {
		if err := c.call(http.MethodDelete, "/v1/operators/"+escape(name), nil, nil); err != nil {
			return err
		}
		return c.show(struct{}{}, func(w io.Writer) { fmt.Fprintf(w, "operator %s removed: their token no longer works\n", name) })
	}
	var issued contracts.OperatorToken
	if err := c.call(http.MethodPost, "/v1/operators", contracts.NewOperator{Name: name}, &issued); err != nil {
		return err
	}
	return c.show(issued, func(w io.Writer) {
		fmt.Fprintf(w, "operator %s\ntoken: %s\nThis is shown once: give it to them. They sign in to the console with it, or put it in FLEET_TOKEN for the CLI.\n",
			issued.Operator.Name, issued.Token)
	})
}

// audit lists the changes operators made, newest first.
func (c *command) audit(args []string) error {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	limit := fs.Int("limit", 50, "how many changes, newest first")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) != 0 {
		return fmt.Errorf("%w: fleet audit [--limit n]", errUsage)
	}
	var page contracts.AuditPage
	if err := c.call(http.MethodGet, "/v1/audit?limit="+strconv.Itoa(*limit), nil, &page); err != nil {
		return err
	}
	return c.show(page, func(w io.Writer) {
		rows := [][]string{}
		for _, e := range page.Entries {
			rows = append(rows, []string{e.At, e.Actor, e.Action, e.Subject, e.Detail})
		}
		table(w, []string{"AT", "WHO", "WHAT", "TO", "DETAIL"}, rows)
	})
}
