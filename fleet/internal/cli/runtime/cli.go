// Package runtime is the fleet CLI: the operator's Control API from a
// terminal. Every command is one or two Control API calls; the CLI keeps no
// state of its own.
package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"strings"
	"text/tabwriter"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/cli/store"
)

// Usage is what the CLI says when it is used wrongly.
const Usage = `usage: fleet [-api URL] [-token-file PATH] [--json] <command>

The Control API's address comes from -api or FLEET_API_URL; your token, the
owner's or one made for you, from FLEET_TOKEN or a file (-token-file, else
~/.config/fleet/token).

  deployments                           list deployments
  deployment show <id>                  show one
  deployment put <file.json>            create or replace one, price included
  deployment delete <id>                remove one no server is assigned
  deployment test <id>                  show a deployment's test
  deployment test put <id> <file.json>  give it a test
  deployment test delete <id>           remove its test
  test-files                            list the files tests send, samples and uploads
  test-file upload <path> [--type t]    upload one; a test names it by the id shown

  servers                               list servers, their relay, sessions and instances
  server show <id>                      show one
  server add <id> [--owner o] [--deployments a,b]
                                        add one; its credential is shown once
  server assign <id> <a,b>              replace its deployments
  server hold <id> <deployment> <probation|in|out> [--reason words]
                                        hold an instance there
  server release <id> <deployment>      let its tests move it again
  server cap <id> <deployment> <n>      cap the sessions an instance takes; 0 for its deployment's
  server retire <id>                    remove it once its sessions finish
  server credential <id>                issue a new credential; the old one stops
  server tests <id>                     its latest test results

  rollouts                              how far each deployment's instances have got towards its spec
  agents                                the image each server's agent runs, beside the one fleet control wants
  signing-key                           the public key agents are installed with
  usage --group server|deployment --period hour|day --from <date> --to <date> [--csv]
                                        usage summed, from the usage log; --csv as the console exports it

  whoami                                whose token this is
  operators                             list the operators with tokens of their own
  operator add <name>                   give someone a token of their own, shown once; the owner's to do
  operator remove <name>                withdraw it at once
  audit [--limit n]                     who changed what, newest first
`

// Env is what the CLI writes to and calls.
type Env struct {
	Out, Err io.Writer
	Client   *store.Client
	ReadFile func(path string) ([]byte, error)
}

// errUsage marks a command used wrongly.
var errUsage = errors.New("usage")

// Run runs the command args name, and returns its exit code: 0 when it
// succeeded, 1 when fleet control refused or could not be reached, 2 when it
// was used wrongly.
func Run(ctx context.Context, args []string, env Env) int {
	global := flag.NewFlagSet("fleet", flag.ContinueOnError)
	global.SetOutput(io.Discard)
	asJSON := global.Bool("json", false, "print fleet control's answers as JSON")
	if err := global.Parse(args); err != nil || global.NArg() == 0 {
		fmt.Fprint(env.Err, Usage)
		return 2
	}
	c := &command{ctx: ctx, env: env, json: *asJSON}
	err := c.dispatch(global.Args())
	var refused *store.APIError
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage):
		fmt.Fprintf(env.Err, "%v\n\n%s", err, Usage)
		return 2
	case errors.As(err, &refused):
		fmt.Fprintf(env.Err, "fleet: %s\n", refused.Reason)
		return 1
	default:
		fmt.Fprintf(env.Err, "fleet: %v\n", err)
		return 1
	}
}

type command struct {
	ctx  context.Context
	env  Env
	json bool
}

func (c *command) dispatch(args []string) error {
	name, rest := args[0], args[1:]
	switch name {
	case "deployments":
		return c.deployments(rest)
	case "deployment":
		return c.deployment(rest)
	case "servers":
		return c.servers(rest)
	case "server":
		return c.server(rest)
	case "test-files":
		return c.testFiles(rest)
	case "test-file":
		return c.testFile(rest)
	case "rollouts":
		return c.rollouts(rest)
	case "agents":
		return c.agents(rest)
	case "whoami":
		return c.whoami(rest)
	case "operators":
		return c.operators(rest)
	case "operator":
		return c.operator(rest)
	case "audit":
		return c.audit(rest)
	case "signing-key":
		return c.signingKey(rest)
	case "usage":
		return c.usage(rest)
	}
	return fmt.Errorf("%w: fleet has no command %q", errUsage, name)
}

// want checks a command has exactly n arguments.
func want(args []string, n int, what string) error {
	if len(args) != n {
		return fmt.Errorf("%w: fleet %s", errUsage, what)
	}
	return nil
}

// parse reads flags anywhere among the arguments, and returns the others.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, fmt.Errorf("%w: %v", errUsage, err)
		}
		if fs.NArg() == 0 {
			return positional, nil
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// call sends one Control API request, decoding its answer into out.
func (c *command) call(method, path string, body, out any) error {
	return c.env.Client.Do(c.ctx, method, path, body, out)
}

// show prints v as JSON when asked, or else as print says.
func (c *command) show(v any, print func(w io.Writer)) error {
	if c.json {
		enc := json.NewEncoder(c.env.Out)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	print(c.env.Out)
	return nil
}

// table prints rows under a header, in aligned columns.
func table(w io.Writer, header []string, rows [][]string) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join(header, "\t"))
	for _, r := range rows {
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	tw.Flush()
}

// readJSON reads a file holding a Control API body, held to its contract.
func (c *command) readJSON(path string, into any) error {
	data, err := c.env.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func escape(id string) string { return url.PathEscape(id) }
