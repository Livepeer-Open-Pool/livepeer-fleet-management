package runtime

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

var peopleCommands = []command{
	{name: "terms", about: "the terms in force: each scope's version and hash", run: terms},
	{name: "publish-terms", args: "<global|regional> <file>", about: "publish a file as the scope's next terms", min: 2, max: 2, run: publishTerms},
	{name: "applications", args: "[pending|approved|rejected]", about: "applications to join, newest first", max: 1, run: applications},
	{name: "application", args: "<id>", about: "one application: its servers and the terms it signed", min: 1, max: 1, run: application},
	{name: "approve", args: "<id> <deployments>...", about: "approve an application: per server, in order, its deployments as a,b or -", min: 2,
		max: -1, run: approve},
	{name: "reject", args: "<id> <reason>", about: "reject an application; the applicant reads the reason", min: 2, max: -1, run: reject},
	{name: "requests", args: "[pending|approved|declined]", about: "members' requests for more servers", max: 1, run: requests},
	{name: "approve-request", args: "<id> <deployments>", about: "approve a request for a server, with its deployments as a,b or -", min: 2,
		max: 2, run: approveRequest},
	{name: "decline-request", args: "<id> <reason>", about: "decline a request for a server", min: 2, max: -1, run: declineRequest},
	{name: "members", about: "the members, newest first", run: members},
	{name: "member", args: "<id>", about: "one member and their servers", min: 1, max: 1, run: member},
	{name: "ban", args: "<id> <reason>", about: "ban a member: their servers out of rotation, their credentials replaced", min: 2, max: -1, run: ban},
	{name: "unban", args: "<id>", about: "lift a member's ban", min: 1, max: 1, run: unban},
	{name: "retire-server", args: "<member> <server>", about: "retire a member's server: it finishes its sessions, then leaves the fleet",
		min: 2, max: 2, run: retireServer},
	{name: "set-server-deployments", args: "<member> <server> <deployments>", about: "change what a member's server runs: its deployments as a,b or -, each capped as chat:4 if you cap it",
		min: 3, max: 3, run: setServerDeployments},
}

func terms(ctx context.Context, env Env, _ []string, asJSON bool) error {
	var inForce contracts.TermsInForce
	if err := env.Client.Do(ctx, "GET", "/v1/terms", nil, &inForce); err != nil {
		return err
	}
	return show(env, asJSON, inForce, func(out io.Writer, t contracts.TermsInForce) error {
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "SCOPE\tVERSION\tSHA-256\tPUBLISHED")
		for _, terms := range t.Terms {
			fmt.Fprintf(tw, "%s\t%d\t%s\t%s\n", terms.Scope, terms.Version, terms.Hash, minute(terms.PublishedAt))
		}
		return tw.Flush()
	})
}

func publishTerms(ctx context.Context, env Env, args []string, asJSON bool) error {
	body, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	var t contracts.Terms
	if err := env.Client.Do(ctx, "POST", "/v1/terms", contracts.NewTerms{Scope: args[0], Body: string(body)}, &t); err != nil {
		return err
	}
	return show(env, asJSON, t, func(out io.Writer, t contracts.Terms) error {
		_, err := fmt.Fprintf(out, "In force: %s terms, version %d, sha256 %s\n", t.Scope, t.Version, t.Hash)
		return err
	})
}

// query is ?status=s, or nothing when no status is given.
func query(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return "?status=" + url.QueryEscape(args[0])
}

func applications(ctx context.Context, env Env, args []string, asJSON bool) error {
	var list contracts.ApplicationList
	if err := env.Client.Do(ctx, "GET", "/v1/applications"+query(args), nil, &list); err != nil {
		return err
	}
	return show(env, asJSON, list, func(out io.Writer, l contracts.ApplicationList) error {
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tSTATUS\tNAME\tADDRESS\tSERVERS\tAPPLIED")
		for _, a := range l.Applications {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%s\n", a.ID, a.Status, a.DisplayName, a.Address, len(a.Servers), minute(a.CreatedAt))
		}
		return tw.Flush()
	})
}

func describe(s contracts.DeclaredServer) string {
	gpus := make([]string, len(s.GPUs))
	for i, g := range s.GPUs {
		gpus[i] = fmt.Sprintf("%d x %s", g.Count, g.Model)
	}
	return s.Label + ": " + strings.Join(gpus, ", ")
}

func application(ctx context.Context, env Env, args []string, asJSON bool) error {
	var a contracts.Application
	if err := env.Client.Do(ctx, "GET", "/v1/applications/"+url.PathEscape(args[0]), nil, &a); err != nil {
		return err
	}
	return show(env, asJSON, a, func(out io.Writer, a contracts.Application) error {
		fmt.Fprintf(out, "%s (%s), %s, applied %s\n", a.DisplayName, a.Address, a.Status, minute(a.CreatedAt))
		if a.Reason != "" {
			fmt.Fprintf(out, "Why: %s\n", a.Reason)
		}
		signed := make([]string, len(a.Terms))
		for i, t := range a.Terms {
			signed[i] = fmt.Sprintf("%s terms version %d", t.Scope, t.Version)
		}
		fmt.Fprintf(out, "Signed: %s\nServers:\n", strings.Join(signed, ", "))
		for _, s := range a.Servers {
			fmt.Fprintf(out, "- %s\n", describe(s))
		}
		return nil
	})
}

// deployments reads a server's deployments as a,b, or - for none.
func deployments(arg string) []string {
	if arg == "-" {
		return []string{}
	}
	return strings.Split(arg, ",")
}

// assignment reads deployments as a,b or -, each capped as name:sessions if
// the operator caps it: chat:4,image.
func assignment(arg string) (contracts.MemberServerAssignment, error) {
	a := contracts.MemberServerAssignment{Deployments: []string{}, Capacities: []contracts.DeploymentCap{}}
	for _, d := range deployments(arg) {
		name, cap, capped := strings.Cut(d, ":")
		a.Deployments = append(a.Deployments, name)
		if !capped {
			continue
		}
		sessions, err := strconv.Atoi(cap)
		if err != nil || sessions < 1 {
			return a, fmt.Errorf("%s: a cap is a number of sessions, as in chat:4", d)
		}
		a.Capacities = append(a.Capacities, contracts.DeploymentCap{DeploymentID: name, Capacity: int64(sessions)})
	}
	return a, nil
}

func servers(out io.Writer, servers []contracts.MemberServer) error {
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "SERVER\tLABEL\tDEPLOYMENTS\tREGISTRATION\tPROBLEM")
	for _, s := range servers {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", s.ID, s.Label, strings.Join(s.Deployments, ","), s.Registration, s.Problem)
	}
	return tw.Flush()
}

func showMember(out io.Writer, m contracts.Member) error {
	fmt.Fprintf(out, "%s (%s), %s, member %s since %s\n", m.DisplayName, m.Address, m.Status, m.ID, minute(m.CreatedAt))
	if m.Status == "banned" {
		fmt.Fprintf(out, "banned: %s\n", m.Reason)
	}
	if !m.StandingApplied {
		fmt.Fprintln(out, "Their standing is not yet applied in fleet control; the pool applies it on its next pass.")
	}
	return servers(out, m.Servers)
}

func approve(ctx context.Context, env Env, args []string, asJSON bool) error {
	body := contracts.Approval{Servers: make([]contracts.ServerDeployments, len(args)-1)}
	for i, arg := range args[1:] {
		body.Servers[i] = contracts.ServerDeployments{Deployments: deployments(arg)}
	}
	var m contracts.Member
	if err := env.Client.Do(ctx, "POST", "/v1/applications/"+url.PathEscape(args[0])+"/approve", body, &m); err != nil {
		return err
	}
	return show(env, asJSON, m, showMember)
}

func reject(ctx context.Context, env Env, args []string, asJSON bool) error {
	var a contracts.Application
	if err := env.Client.Do(ctx, "POST", "/v1/applications/"+url.PathEscape(args[0])+"/reject",
		contracts.Rejection{Reason: strings.Join(args[1:], " ")}, &a); err != nil {
		return err
	}
	return show(env, asJSON, a, func(out io.Writer, a contracts.Application) error {
		_, err := fmt.Fprintf(out, "Application %s from %s %s: %s\n", a.ID, a.DisplayName, a.Status, a.Reason)
		return err
	})
}

func requests(ctx context.Context, env Env, args []string, asJSON bool) error {
	var list contracts.ServerRequestList
	if err := env.Client.Do(ctx, "GET", "/v1/server-requests"+query(args), nil, &list); err != nil {
		return err
	}
	return show(env, asJSON, list, func(out io.Writer, l contracts.ServerRequestList) error {
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tSTATUS\tMEMBER\tSERVER\tASKED")
		for _, r := range l.Requests {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", r.ID, r.Status, r.MemberID, describe(r.Server), minute(r.CreatedAt))
		}
		return tw.Flush()
	})
}

func approveRequest(ctx context.Context, env Env, args []string, asJSON bool) error {
	var s contracts.MemberServer
	if err := env.Client.Do(ctx, "POST", "/v1/server-requests/"+url.PathEscape(args[0])+"/approve",
		contracts.ServerDeployments{Deployments: deployments(args[1])}, &s); err != nil {
		return err
	}
	return show(env, asJSON, s, func(out io.Writer, s contracts.MemberServer) error {
		return servers(out, []contracts.MemberServer{s})
	})
}

func declineRequest(ctx context.Context, env Env, args []string, asJSON bool) error {
	var r contracts.ServerRequest
	if err := env.Client.Do(ctx, "POST", "/v1/server-requests/"+url.PathEscape(args[0])+"/decline",
		contracts.Rejection{Reason: strings.Join(args[1:], " ")}, &r); err != nil {
		return err
	}
	return show(env, asJSON, r, func(out io.Writer, r contracts.ServerRequest) error {
		_, err := fmt.Fprintf(out, "Request %s %s: %s\n", r.ID, r.Status, r.Reason)
		return err
	})
}

func members(ctx context.Context, env Env, _ []string, asJSON bool) error {
	var list contracts.MemberList
	if err := env.Client.Do(ctx, "GET", "/v1/members", nil, &list); err != nil {
		return err
	}
	return show(env, asJSON, list, func(out io.Writer, l contracts.MemberList) error {
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tSTATUS\tNAME\tADDRESS\tSERVERS\tSINCE")
		for _, m := range l.Members {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%s\n", m.ID, m.Status, m.DisplayName, m.Address, len(m.Servers), minute(m.CreatedAt))
		}
		return tw.Flush()
	})
}

func member(ctx context.Context, env Env, args []string, asJSON bool) error {
	var m contracts.Member
	if err := env.Client.Do(ctx, "GET", "/v1/members/"+url.PathEscape(args[0]), nil, &m); err != nil {
		return err
	}
	return show(env, asJSON, m, showMember)
}

func ban(ctx context.Context, env Env, args []string, asJSON bool) error {
	var m contracts.Member
	if err := env.Client.Do(ctx, "POST", "/v1/members/"+url.PathEscape(args[0])+"/ban",
		contracts.Ban{Reason: strings.Join(args[1:], " ")}, &m); err != nil {
		return err
	}
	return show(env, asJSON, m, showMember)
}

func unban(ctx context.Context, env Env, args []string, asJSON bool) error {
	var m contracts.Member
	if err := env.Client.Do(ctx, "POST", "/v1/members/"+url.PathEscape(args[0])+"/unban", nil, &m); err != nil {
		return err
	}
	return show(env, asJSON, m, showMember)
}

func retireServer(ctx context.Context, env Env, args []string, asJSON bool) error {
	var s contracts.MemberServer
	path := "/v1/members/" + url.PathEscape(args[0]) + "/servers/" + url.PathEscape(args[1]) + "/retire"
	if err := env.Client.Do(ctx, "POST", path, nil, &s); err != nil {
		return err
	}
	return show(env, asJSON, s, func(out io.Writer, s contracts.MemberServer) error {
		_, err := fmt.Fprintf(out, "%s %s %s\n", s.ID, s.Label, s.Registration)
		return err
	})
}

func setServerDeployments(ctx context.Context, env Env, args []string, asJSON bool) error {
	var s contracts.MemberServer
	path := "/v1/members/" + url.PathEscape(args[0]) + "/servers/" + url.PathEscape(args[1]) + "/deployments"
	body, err := assignment(args[2])
	if err != nil {
		return err
	}
	if err := env.Client.Do(ctx, "PUT", path, body, &s); err != nil {
		return err
	}
	return show(env, asJSON, s, func(out io.Writer, s contracts.MemberServer) error {
		return servers(out, []contracts.MemberServer{s})
	})
}
