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
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/cli/store"
)

// Usage is what the CLI says when it is used wrongly.
var Usage = usage()

// command is one of the CLI's commands: its name, the words that follow it,
// what it does, how many arguments it takes, and what it runs.
type command struct {
	name, args, about string
	min, max          int // arguments after the name; max -1 takes any number
	run               func(ctx context.Context, env Env, args []string, asJSON bool) error
}

// commands are the CLI's commands, in the order the usage lists them; each
// file adds its own.
var commands = slices.Concat(ledgerCommands, peopleCommands, payoutCommands, operatorCommands)

func usage() string {
	var b strings.Builder
	b.WriteString(`usage: openpool [-api URL] [-token-file PATH] [--json] <command>

The pool's address comes from -api or OPENPOOL_API_URL; the operator's token
from OPENPOOL_TOKEN or a file (-token-file, else ~/.config/openpool/token).

`)
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	for _, c := range commands {
		fmt.Fprintf(tw, "  %s\t%s\n", strings.TrimSpace(c.name+" "+c.args), c.about)
	}
	_ = tw.Flush()
	return b.String()
}

// Env is what the CLI writes to and calls.
type Env struct {
	Out, Err io.Writer
	Client   *store.Client
}

// errUsage marks a command used wrongly.
var errUsage = errors.New("usage")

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
	for _, c := range commands {
		n := len(args) - 1
		if args[0] == c.name && n >= c.min && (c.max < 0 || n <= c.max) {
			return c.run(ctx, env, args[1:], asJSON)
		}
	}
	return fmt.Errorf("%w: openpool %s", errUsage, strings.Join(args, " "))
}

// show prints the pool's answer as JSON when asked, or as print writes it.
func show[T any](env Env, asJSON bool, v T, print func(io.Writer, T) error) error {
	if asJSON {
		return printJSON(env.Out, v)
	}
	return print(env.Out, v)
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
