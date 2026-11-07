package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
)

// How much of an answer a test keeps to check: enough for a generated image
// inside JSON. A longer answer is read to its end and counted, and its last
// answerTail bytes are kept as well. The go-livepeer pool's prober's limits.
const (
	answerStart = 16 << 20
	answerTail  = 64 << 10
)

// Prober sends a deployment's test straight to the app on a server, over the
// server's tunnel, as the agent routes it: under /d/<deployment>/. The node is
// not involved, so nobody pays for a test.
type Prober struct{}

// Probe sends test to the deployment's app on server, and holds the answer
// against it. Ported from the go-livepeer pool's prober.
func (Prober) Probe(ctx context.Context, link service.Link, server, deployment string, test apptest.Test) service.Outcome {
	limit := time.Duration(test.TimeoutMs) * time.Millisecond
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	var body io.Reader
	if test.BodyKind != apptest.BodyNone {
		body = strings.NewReader(test.Body)
	}
	req, err := http.NewRequestWithContext(ctx, test.Method, "http://"+server+"/d/"+deployment+test.Path, body)
	if err != nil {
		return service.Outcome{Detail: fmt.Sprintf("the test request is not usable: %v", err)}
	}
	for _, h := range test.Headers {
		req.Header.Set(h.Name, h.Value)
	}
	if test.BodyKind == apptest.BodyJSON && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	var unreached atomic.Bool // the dial can outlive the request when time runs out
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			c, err := link.Open(ctx)
			unreached.Store(err != nil)
			return c, err
		},
		DisableKeepAlives: true,
	}}

	started := time.Now()
	res, err := client.Do(req)
	latency := func() int64 { return time.Since(started).Milliseconds() }
	switch {
	case err != nil && unreached.Load():
		return service.Outcome{LatencyMs: latency(), Detail: fmt.Sprintf("could not reach the server: %v", unwrap(err))}
	case err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
		return service.Outcome{LatencyMs: latency(), Detail: fmt.Sprintf("no answer within %s", limit)}
	case err != nil:
		return service.Outcome{LatencyMs: latency(), Detail: fmt.Sprintf("request failed: %v", unwrap(err))}
	}
	defer res.Body.Close()
	answer, err := readAnswer(res)
	outcome := service.Outcome{LatencyMs: latency()}
	switch {
	case err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
		outcome.Detail = fmt.Sprintf("answer not finished within %s", limit)
	case err != nil:
		outcome.Detail = fmt.Sprintf("answer cut short: %v", unwrap(err))
	default:
		outcome.Detail = test.Check(answer)
		outcome.OK = outcome.Detail == ""
	}
	return outcome
}

// unwrap drops the request's method and URL from a client error: they say
// nothing the test does not.
func unwrap(err error) error {
	var urlErr interface{ Unwrap() error }
	if errors.As(err, &urlErr) {
		if inner := urlErr.Unwrap(); inner != nil {
			return inner
		}
	}
	return err
}

// readAnswer reads an answer to its end. It keeps the start, up to
// answerStart, and for a longer answer the end as well.
func readAnswer(res *http.Response) (apptest.Answer, error) {
	answer := apptest.Answer{Status: res.StatusCode, ContentType: res.Header.Get("Content-Type")}
	body, err := io.ReadAll(io.LimitReader(res.Body, answerStart))
	answer.Body, answer.Size = body, int64(len(body))
	if err != nil || len(body) < answerStart {
		return answer, err
	}
	chunk := make([]byte, 32<<10)
	for {
		n, err := res.Body.Read(chunk)
		answer.Size += int64(n)
		answer.Tail = append(answer.Tail, chunk[:n]...)
		if len(answer.Tail) > answerTail {
			answer.Tail = answer.Tail[len(answer.Tail)-answerTail:]
		}
		if err == io.EOF {
			return answer, nil
		}
		if err != nil {
			return answer, err
		}
	}
}
