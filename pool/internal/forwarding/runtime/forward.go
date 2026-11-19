// Package runtime forwards the operator's fleet calls from the pool's admin
// site to fleet control. The admin site shows the fleet console's pages,
// which call the Control API; through the pool they call /fleet/v1/..., with
// the operator's session, and the pool calls fleet control with the
// operator token it holds. So the operator signs in once, and fleet
// control's token never reaches a browser.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/tracing"
)

// Forward is the pool's forwarding of the operator's fleet calls.
type Forward struct {
	Control *url.URL // fleet control's Control API
	Token   string   // the operator token the pool calls it with
	Gate    session.Gate
	Audit   *audit.Log
	Now     func() time.Time
	Log     *slog.Logger
	// MembersServer reports whether the server with this id is a member's,
	// which the pool owns: such a server is retired, and what it runs is
	// changed, on the member's page, through the pool, which records it,
	// never by a forwarded call.
	MembersServer func(ctx context.Context, id string) (bool, error)
}

const prefix = "/fleet"

// serverCall matches a call on one server, with its id and what it does.
var serverCall = regexp.MustCompile(`^/v1/servers/([A-Za-z0-9._:-]+)(/retire|/deployments|/instances/[A-Za-z0-9._:-]+/capacity)?$`)

// membersOnly are the calls on a server that the pool makes itself when the
// server is a member's, by method and what follows the server's id, with
// what the refusal says after "server <id> is a member's".
var membersOnly = map[string]string{
	"POST /retire":     ": retire it on the member's page, so the pool knows",
	"DELETE ":          ": retire it on the member's page, so the pool knows",
	"PUT /deployments": ", and the pool keeps what it runs: change it on the member's page",
	"PUT /capacity":    ", and the pool keeps what it runs: change it on the member's page",
}

// membersServerIn answers the member's server a call would change, if the
// pool changes it itself, and what to do instead.
func (f Forward) membersServerIn(r *http.Request, path string) (server, instead string, members bool, err error) {
	m := serverCall.FindStringSubmatch(path)
	if m == nil {
		return "", "", false, nil
	}
	call := m[2]
	if strings.HasSuffix(call, "/capacity") { // any of its instances
		call = "/capacity"
	}
	instead, ok := membersOnly[r.Method+" "+call]
	if !ok {
		return "", "", false, nil
	}
	members, err = f.MembersServer(r.Context(), m[1])
	return m[1], instead, members, err
}

// fleetPaths are the Control API's operator endpoints the fleet pages use:
// servers, deployments, the files tests upload, usage, rollouts, agents and
// the signing key. Relays' endpoints, and anything else, are never forwarded.
var fleetPaths = regexp.MustCompile(`^/v1/((servers|deployments|usage|test-files)(/[A-Za-z0-9._:-]+)*|rollouts|agents|signing-key)$`)

// Register adds the forwarding to mux, under /fleet/.
func (f Forward) Register(mux *http.ServeMux) {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(f.Control)
			pr.Out.URL.Path = strings.TrimRight(f.Control.Path, "/") + strings.TrimPrefix(pr.In.URL.Path, prefix)
			pr.Out.URL.RawPath = ""
			pr.Out.URL.RawQuery = pr.In.URL.RawQuery
			pr.Out.Header.Set("Authorization", "Bearer "+f.Token)
			// Fleet control continues the trace from the pool's span.
			tracing.Inject(pr.Out.Header, pr.In.Context())
			for _, h := range []string{"Cookie", "Origin", "Referer"} {
				pr.Out.Header.Del(h)
			}
		},
		ModifyResponse: func(res *http.Response) error {
			// The pool answers the browser's origin itself.
			for h := range res.Header {
				if strings.HasPrefix(h, "Access-Control-") {
					res.Header.Del(h)
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			f.Log.Warn("fleet control did not answer a forwarded call", "event", "fleet_call_failed", "path", r.URL.Path,
				"error", err.Error())
			fail(w, http.StatusBadGateway, "fleet control did not answer; try again")
		},
	}
	mux.HandleFunc(prefix+"/", func(w http.ResponseWriter, r *http.Request) {
		id, ok := f.Gate.Operator(r)
		if !ok {
			fail(w, http.StatusUnauthorized, "only the operator reaches the fleet; sign in as the operator")
			return
		}
		path := strings.TrimPrefix(r.URL.Path, prefix)
		if !fleetPaths.MatchString(path) {
			fail(w, http.StatusNotFound, "the pool forwards only the fleet's servers, deployments, test files and usage")
			return
		}
		switch r.Method {
		case http.MethodGet:
			proxy.ServeHTTP(w, r)
			return
		case http.MethodPost, http.MethodPut, http.MethodDelete:
		default:
			fail(w, http.StatusMethodNotAllowed, "the fleet takes GET, POST, PUT and DELETE")
			return
		}
		switch server, instead, members, err := f.membersServerIn(r, path); {
		case err != nil:
			f.Log.Error("could not tell whether a server is a member's", "event", "member_server_lookup_failed", "server", server,
				"error", err.Error())
			fail(w, http.StatusInternalServerError, "the pool could not check whose server this is; try again")
			return
		case members:
			fail(w, http.StatusConflict, fmt.Sprintf("server %s is a member's%s", server, instead))
			return
		}
		rec := &status{ResponseWriter: w, code: http.StatusOK}
		proxy.ServeHTTP(rec, r)
		if rec.code >= 300 {
			return
		}
		call := r.Method + " " + path
		f.Log.Info("the operator changed the fleet", "event", "fleet_call", "call", call, "by", id.Subject)
		if err := f.Audit.Record(r.Context(), audit.Entry{At: f.Now(), Actor: id.Subject, Action: "fleet.call", Subject: call}); err != nil {
			f.Log.Error("could not audit a fleet call", "event", "audit_failed", "call", call, "error", err.Error())
		}
	})
}

// status remembers the status fleet control answered.
type status struct {
	http.ResponseWriter
	code int
}

func (s *status) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

func fail(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(contracts.Error{Error: message})
}
