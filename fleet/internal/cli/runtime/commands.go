package runtime

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

func price(d contracts.Deployment) string {
	if d.PriceUnit == "hour" {
		return d.PriceUSD + " USD an hour"
	}
	return d.PriceUSD + " USD a request"
}

func (c *command) deployments(args []string) error {
	if err := want(args, 0, "deployments"); err != nil {
		return err
	}
	var list contracts.DeploymentList
	if err := c.call(http.MethodGet, "/v1/deployments", nil, &list); err != nil {
		return err
	}
	return c.show(list, func(w io.Writer) {
		rows := [][]string{}
		for _, d := range list.Deployments {
			rows = append(rows, []string{d.ID, d.Capability, d.Mode, strconv.FormatInt(d.Capacity, 10), price(d), d.Image})
		}
		table(w, []string{"ID", "CAPABILITY", "MODE", "CAPACITY", "PRICE", "IMAGE"}, rows)
	})
}

func (c *command) deployment(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: fleet deployment show|put|delete|test", errUsage)
	}
	switch verb, rest := args[0], args[1:]; verb {
	case "show":
		if err := want(rest, 1, "deployment show <id>"); err != nil {
			return err
		}
		var d contracts.Deployment
		if err := c.call(http.MethodGet, "/v1/deployments/"+escape(rest[0]), nil, &d); err != nil {
			return err
		}
		return c.show(d, func(w io.Writer) {
			table(w, []string{"ID", "CAPABILITY", "MODE", "CAPACITY", "PRICE", "GPUS", "IMAGE"},
				[][]string{{d.ID, d.Capability, d.Mode, strconv.FormatInt(d.Capacity, 10), price(d), d.GPUs, d.Image}})
		})
	case "put":
		if err := want(rest, 1, "deployment put <file.json>"); err != nil {
			return err
		}
		var d contracts.Deployment
		if err := c.readJSON(rest[0], &d); err != nil {
			return err
		}
		var kept contracts.Deployment
		if err := c.call(http.MethodPut, "/v1/deployments/"+escape(d.ID), d, &kept); err != nil {
			return err
		}
		return c.show(kept, func(w io.Writer) { fmt.Fprintf(w, "deployment %s kept\n", kept.ID) })
	case "delete":
		if err := want(rest, 1, "deployment delete <id>"); err != nil {
			return err
		}
		if err := c.call(http.MethodDelete, "/v1/deployments/"+escape(rest[0]), nil, nil); err != nil {
			return err
		}
		fmt.Fprintf(c.env.Out, "deployment %s removed\n", rest[0])
		return nil
	case "test":
		return c.deploymentTest(rest)
	}
	return fmt.Errorf("%w: fleet deployment show|put|delete|test", errUsage)
}

func (c *command) deploymentTest(args []string) error {
	switch {
	case len(args) == 1:
		var test contracts.DeploymentTest
		if err := c.call(http.MethodGet, "/v1/deployments/"+escape(args[0])+"/test", nil, &test); err != nil {
			return err
		}
		return c.show(test, func(w io.Writer) {
			fmt.Fprintf(w, "%s %s, expecting %d within %d ms\n", test.Method, test.Path, test.ExpectStatus, test.TimeoutMs)
		})
	case len(args) == 3 && args[0] == "put":
		var test contracts.DeploymentTest
		if err := c.readJSON(args[2], &test); err != nil {
			return err
		}
		var kept contracts.DeploymentTest
		if err := c.call(http.MethodPut, "/v1/deployments/"+escape(args[1])+"/test", test, &kept); err != nil {
			return err
		}
		return c.show(kept, func(w io.Writer) { fmt.Fprintf(w, "the test of %s kept\n", args[1]) })
	case len(args) == 2 && args[0] == "delete":
		if err := c.call(http.MethodDelete, "/v1/deployments/"+escape(args[1])+"/test", nil, nil); err != nil {
			return err
		}
		fmt.Fprintf(c.env.Out, "the test of %s removed\n", args[1])
		return nil
	}
	return fmt.Errorf("%w: fleet deployment test <id> | test put <id> <file.json> | test delete <id>", errUsage)
}

// instances writes a server's instances as deployment:rotation, marked when
// held or moving.
func instances(s contracts.Server) string {
	var out []string
	for _, in := range s.Instances {
		mark := ""
		if in.Hold {
			mark += "(held)"
		}
		if in.Moving {
			mark += "(moving)"
		}
		out = append(out, in.DeploymentID+":"+in.Rotation+mark)
	}
	return strings.Join(out, " ")
}

func serverRow(s contracts.Server) []string {
	relay := s.RelayID
	if relay == "" {
		relay = "-"
	}
	state := "serving"
	if s.Retiring {
		state = "retiring"
	}
	return []string{s.ID, s.OwnerID, relay, strconv.FormatInt(s.Sessions, 10), state, instances(s)}
}

var serverHeader = []string{"ID", "OWNER", "RELAY", "SESSIONS", "STATE", "INSTANCES"}

func (c *command) servers(args []string) error {
	if err := want(args, 0, "servers"); err != nil {
		return err
	}
	var list contracts.ServerList
	if err := c.call(http.MethodGet, "/v1/servers", nil, &list); err != nil {
		return err
	}
	return c.show(list, func(w io.Writer) {
		rows := [][]string{}
		for _, s := range list.Servers {
			rows = append(rows, serverRow(s))
		}
		table(w, serverHeader, rows)
	})
}

func (c *command) server(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: fleet server show|add|assign|hold|release|cap|retire|credential|tests", errUsage)
	}
	verb, rest := args[0], args[1:]
	switch verb {
	case "add":
		return c.addServer(rest)
	case "hold":
		return c.hold(rest)
	case "cap":
		return c.capInstance(rest)
	}
	switch {
	case verb == "show" && len(rest) == 1, verb == "retire" && len(rest) == 1:
		var s contracts.Server
		method, path := http.MethodGet, "/v1/servers/"+escape(rest[0])
		if verb == "retire" {
			method, path = http.MethodPost, path+"/retire"
		}
		if err := c.call(method, path, nil, &s); err != nil {
			return err
		}
		return c.show(s, func(w io.Writer) { table(w, serverHeader, [][]string{serverRow(s)}) })
	case verb == "assign" && len(rest) == 2:
		var s contracts.Server
		body := contracts.ServerDeployments{Deployments: list(rest[1])}
		if err := c.call(http.MethodPut, "/v1/servers/"+escape(rest[0])+"/deployments", body, &s); err != nil {
			return err
		}
		return c.show(s, func(w io.Writer) { table(w, serverHeader, [][]string{serverRow(s)}) })
	case verb == "release" && len(rest) == 2:
		var in contracts.Instance
		if err := c.call(http.MethodDelete, "/v1/servers/"+escape(rest[0])+"/instances/"+escape(rest[1])+"/hold", nil, &in); err != nil {
			return err
		}
		return c.show(in, func(w io.Writer) { fmt.Fprintf(w, "%s %s: %s, released\n", rest[0], rest[1], in.Rotation) })
	case verb == "credential" && len(rest) == 1:
		var issued contracts.ServerCredential
		if err := c.call(http.MethodPost, "/v1/servers/"+escape(rest[0])+"/credential", nil, &issued); err != nil {
			return err
		}
		return c.show(issued, func(w io.Writer) { printCredential(w, issued) })
	case verb == "tests" && len(rest) == 1:
		var results contracts.TestResultList
		if err := c.call(http.MethodGet, "/v1/servers/"+escape(rest[0])+"/test-results", nil, &results); err != nil {
			return err
		}
		return c.show(results, func(w io.Writer) {
			rows := [][]string{}
			for _, r := range results.Results {
				outcome := "passed"
				if !r.OK {
					outcome = "failed: " + r.Detail
				}
				rows = append(rows, []string{r.At, r.DeploymentID, strconv.FormatInt(r.LatencyMs, 10) + " ms", outcome})
			}
			table(w, []string{"AT", "DEPLOYMENT", "LATENCY", "OUTCOME"}, rows)
		})
	}
	return fmt.Errorf("%w: fleet server %s", errUsage, verb)
}

func (c *command) addServer(args []string) error {
	fs := flag.NewFlagSet("server add", flag.ContinueOnError)
	owner := fs.String("owner", "operator", "whose server it is")
	deployments := fs.String("deployments", "", "the deployments it serves, comma-separated")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if err := want(rest, 1, "server add <id> [--owner o] [--deployments a,b]"); err != nil {
		return err
	}
	var issued contracts.ServerCredential
	body := contracts.NewServer{ID: rest[0], OwnerID: *owner, Deployments: list(*deployments)}
	if err := c.call(http.MethodPost, "/v1/servers", body, &issued); err != nil {
		return err
	}
	return c.show(issued, func(w io.Writer) { printCredential(w, issued) })
}

// printCredential shows a credential, once, with the command that starts the
// server's agent when fleet control gives one.
func printCredential(w io.Writer, issued contracts.ServerCredential) {
	fmt.Fprintf(w, "server %s\ncredential: %s\n", issued.Server.ID, issued.Credential)
	if issued.AgentCommand == "" {
		fmt.Fprintln(w, "This is shown once: put it in the file the server's agent names as credential_file.")
		return
	}
	fmt.Fprintf(w, "This is shown once. Start the server's agent with it, on the server:\n\n  %s\n", issued.AgentCommand)
}

func (c *command) hold(args []string) error {
	fs := flag.NewFlagSet("server hold", flag.ContinueOnError)
	reason := fs.String("reason", "", "why, in your words")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if err := want(rest, 3, "server hold <id> <deployment> <probation|in|out> [--reason words]"); err != nil {
		return err
	}
	var in contracts.Instance
	body := contracts.InstanceHold{Rotation: rest[2], Reason: *reason}
	if err := c.call(http.MethodPut, "/v1/servers/"+escape(rest[0])+"/instances/"+escape(rest[1])+"/hold", body, &in); err != nil {
		return err
	}
	return c.show(in, func(w io.Writer) { fmt.Fprintf(w, "%s %s: %s, held: %s\n", rest[0], rest[1], in.Rotation, in.Reason) })
}

// capInstance caps the sessions an instance takes; 0 gives it its
// deployment's capacity again.
func (c *command) capInstance(args []string) error {
	const how = "server cap <id> <deployment> <sessions>, a whole number; 0 for its deployment's capacity"
	if err := want(args, 3, how); err != nil {
		return err
	}
	n, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil {
		return fmt.Errorf("%w: fleet %s", errUsage, how)
	}
	var in contracts.Instance
	path := "/v1/servers/" + escape(args[0]) + "/instances/" + escape(args[1]) + "/capacity"
	if err := c.call(http.MethodPut, path, contracts.InstanceCapacity{Capacity: n}, &in); err != nil {
		return err
	}
	return c.show(in, func(w io.Writer) {
		if in.Capacity == 0 {
			fmt.Fprintf(w, "%s %s: takes its deployment's capacity\n", args[0], args[1])
			return
		}
		fmt.Fprintf(w, "%s %s: takes %d sessions\n", args[0], args[1], in.Capacity)
	})
}

func (c *command) signingKey(args []string) error {
	if err := want(args, 0, "signing-key"); err != nil {
		return err
	}
	var key contracts.SigningKey
	if err := c.call(http.MethodGet, "/v1/signing-key", nil, &key); err != nil {
		return err
	}
	return c.show(key, func(w io.Writer) { fmt.Fprintln(w, key.PublicKey) })
}

func (c *command) usage(args []string) error {
	fs := flag.NewFlagSet("usage", flag.ContinueOnError)
	group := fs.String("group", "server", "server or deployment")
	period := fs.String("period", "day", "hour or day")
	from := fs.String("from", "", "the first day or time, as 2026-11-07 or 2026-11-07T10:00:00Z")
	to := fs.String("to", "", "the day or time it stops before")
	asCSV := fs.Bool("csv", false, "print the rows as CSV, as the console exports them")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if err := want(rest, 0, "usage --group server|deployment --period hour|day --from <date> --to <date>"); err != nil {
		return err
	}
	q := url.Values{"group": {*group}, "period": {*period}, "from": {moment(*from)}, "to": {moment(*to)}}
	var summary contracts.UsageSummary
	if err := c.call(http.MethodGet, "/v1/usage/summary?"+q.Encode(), nil, &summary); err != nil {
		return err
	}
	if *asCSV {
		return usageCSV(c.env.Out, summary)
	}
	return c.show(summary, func(w io.Writer) {
		rows := [][]string{}
		for _, r := range summary.Rows {
			starts := r.StartsAt
			if t, err := time.Parse(time.RFC3339, r.StartsAt); err == nil {
				starts = t.Format("2006-01-02 15:04")
				if summary.Period == "day" {
					starts = t.Format("2006-01-02")
				}
			}
			rows = append(rows, []string{starts, r.Key, r.ValueUSD, strconv.FormatInt(r.Sessions, 10),
				(time.Duration(r.SessionMs) * time.Millisecond).String(), strconv.FormatInt(r.Requests, 10)})
		}
		table(w, []string{"STARTS", strings.ToUpper(summary.Group), "VALUE (USD)", "SESSIONS", "SESSION TIME", "REQUESTS"}, rows)
	})
}

// usageCSV writes a usage summary's rows as the console exports them, for
// the operator's own accounting: a header, then a line a row, ending CRLF.
func usageCSV(w io.Writer, s contracts.UsageSummary) error {
	out := csv.NewWriter(w)
	out.UseCRLF = true
	_ = out.Write([]string{"starts_at", s.Group, "value_usd", "sessions", "session_ms", "requests"})
	for _, r := range s.Rows {
		_ = out.Write([]string{r.StartsAt, r.Key, r.ValueUSD, strconv.FormatInt(r.Sessions, 10),
			strconv.FormatInt(r.SessionMs, 10), strconv.FormatInt(r.Requests, 10)})
	}
	out.Flush()
	return out.Error()
}

// moment turns a day, as 2026-11-07, into its start in UTC; a time stays.
func moment(s string) string {
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t.Format(time.RFC3339)
	}
	return s
}

// list splits a comma-separated list, empty when s is.
func list(s string) []string {
	out := []string{}
	for _, item := range strings.Split(s, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}
