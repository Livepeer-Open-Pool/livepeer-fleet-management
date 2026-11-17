//go:build contract && devnet

package contracttest

import (
	"bytes"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// faceValue is each ticket's face value, in wei, as dev/devnet/compose.yaml
// sets the node's. Every ticket wins on the devnet.
const faceValue = 1_000_000_000_000_000

// TestAPaidNodeOnTheDevnet runs the stack on the devnet (dev/devnet): the
// setup job registers the node's account as an orchestrator and makes it
// active, and gives the signer a TicketBroker deposit and reserve; the node,
// paid, lists the apps the relay registers with it, and the signer runs.
// Then a customer pays through the signer, and the pool books what the node
// redeems. make devnet runs it, once the devnet image is built.
func TestAPaidNodeOnTheDevnet(t *testing.T) {
	stack := startWith(t, []string{"dev/devnet/compose.yaml"},
		"chain", "devnet-setup", "payments-db", "node", "nodeproxy", "relay", "agent", "fakeapp", "registry", "signer",
		"pool", "reader")

	accounts, err := stack.run(time.Minute, "exec", "-T", "chain", "cat", "/shared/accounts")
	if err != nil {
		t.Fatalf("the setup job's accounts: %v\n%s", err, accounts)
	}
	lines := strings.Fields(accounts)
	if len(lines) != 3 {
		t.Fatalf("want the orchestrator's, the signer's and the payout wallet's accounts, got %q", accounts)
	}
	orchestrator, signer := lines[0], lines[1]

	// The node's own chain commands, in its container, against the devnet.
	chain := func(args ...string) string {
		t.Helper()
		script := `. /shared/orchestrator.env && exec /usr/local/bin/livepeer chain --config= --network devnet --chain-id 31337 ` +
			`--controller-address "$LIVEPEER_ORCHESTRATOR_CONTROLLER_ADDRESS" --rpc-url-file /shared/rpc-url --data-dir /tmp/chain ` +
			strings.Join(args, " ")
		out, err := stack.run(time.Minute, "exec", "-T", "node", "/bin/sh", "-c", script)
		if err != nil {
			t.Fatalf("chain %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	if got := chain("orchestrator", "get", "--account", orchestrator); !strings.Contains(got, "Active: true") ||
		!strings.Contains(got, "Service uri: https://node-public:8443") {
		t.Errorf("the node's account is an active orchestrator:\n%s", got)
	}
	if got := chain("ticketbroker", "get", "--account", signer); !strings.Contains(got, "10 ETH") {
		t.Errorf("the signer's deposit and reserve:\n%s", got)
	}

	// The node, paid, lists the relay's apps once the agent connects.
	waitForDiscovery(t, stack, true, 60*time.Second)
	if logs := stack.logs("signer", time.Time{}); strings.Contains(logs, "level=ERROR") {
		t.Errorf("the signer logged errors:\n%s", logs)
	}

	t.Run("a customer pays through the signer, and the pool books what the node redeems", func(t *testing.T) {
		before := deposit(t, stack, signer)
		c := customer{t: t, node: stack.node, signer: stack.signer, payer: signer}

		// A request to a single-shot app, at its fixed price.
		echo := stack.node + "/apps/" + appID + "/app/v1/echo?x=1"
		if status, body := c.paid(http.MethodGet, echo, c.pay(c.challenge(http.MethodGet, echo), "fixed", nil)); status != http.StatusOK {
			t.Fatalf("the paid request: %d %s", status, body)
		}

		// A live session: paid ten seconds ahead, then for the time it ran.
		live := stack.node + "/apps/relay-1-live/session"
		challenge := c.challenge(http.MethodPost, live)
		first := c.pay(challenge, "live", nil)
		status, body := c.paid(http.MethodPost, live, first)
		var session struct {
			SessionID string `json:"session_id"`
		}
		if status != http.StatusOK || json.Unmarshal(body, &session) != nil || session.SessionID == "" {
			t.Fatalf("the paid session: %d %s", status, body)
		}
		time.Sleep(3 * time.Second)
		if status, body := c.paid(http.MethodPost, challenge.PaymentURL, c.pay(challenge, "live", first.State)); status != http.StatusOK {
			t.Fatalf("paying for the session as it runs: %d %s", status, body)
		}
		stop(t, stack, "relay-1-live", session.SessionID)

		// What the node charged, labelled as a relay reads it to reconcile its
		// usage (node_metrics_url): by its app's id and its runner's.
		relay1 := `runner_id="relay-1"`
		if n := metric(t, stack, "livepeer_payment_fixed_charges_total", `app_id="`+appID+`"`, relay1); n != 1 {
			t.Errorf("the node charged %v requests to %s, as a relay reads it; want the one", n, appID)
		}
		if s := metric(t, stack, "livepeer_payment_billed_seconds_total", `app_id="relay-1-live"`, relay1); s < 1 {
			t.Errorf("the node charged %v seconds to relay-1-live, as a relay reads it; want the session's", s)
		}

		// The node redeems each winning ticket once its parameters expire, and
		// counts it settled once the devnet finalizes the redemption.
		var winning float64
		waitFor(t, "the node to settle every winning ticket", 4*time.Minute, func() bool {
			winning = metric(t, stack, "livepeer_payment_tickets_total", `kind="winning"`)
			return winning > 0 && metric(t, stack, "livepeer_redemption_settlements_total", "") == winning
		})
		redeemed := new(big.Int).Sub(before, deposit(t, stack, signer))
		if want := new(big.Int).Mul(big.NewInt(int64(winning)), big.NewInt(faceValue)); redeemed.Cmp(want) != 0 {
			t.Fatalf("the signer's deposit fell by %s wei; the node settled %v tickets of %d wei", redeemed, winning, faceValue)
		}

		// The reader delivers what the node settled, and the pool books it once,
		// even after a reader started again sends it all again.
		waitFor(t, "the pool to book what the node redeemed", time.Minute, func() bool {
			return booked(t, stack).Cmp(redeemed) == 0
		})
		restarted := time.Now()
		stack.must("restart", "reader")
		waitFor(t, "the restarted reader to deliver again", time.Minute, func() bool {
			return hasEvent(stack.logs("reader", restarted), "redemptions_delivered")
		})
		if got := booked(t, stack); got.Cmp(redeemed) != 0 {
			t.Errorf("after the reader delivered again, the pool booked %s wei; the node redeemed %s", got, redeemed)
		}
	})
}

// customer pays the node as a gateway does: it asks for work, and answers the
// node's payment challenge with a payment the signer makes from its deposit.
type customer struct {
	t      *testing.T
	node   string
	signer string // the signer's payment API
	payer  string // the signer's account
}

// challenge is the node's answer to work asked for without a payment.
type challenge struct {
	PaymentParams string `json:"payment_params"` // the node's ticket parameters, for the signer
	PaymentURL    string `json:"payment_url"`    // where a session's later payments go
}

// payment is the signer's: the two headers that pay the node, and the state
// that carries a session's payments on.
type payment struct {
	Payment  string          `json:"payment"`
	SegCreds string          `json:"segCreds"`
	State    json.RawMessage `json:"state"`
}

// challenge asks for work on the payer's account, without a payment, and
// returns the node's payment challenge.
func (c customer) challenge(method, url string) challenge {
	c.t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	req.Header.Set("Livepeer-Payer-Address", c.payer)
	status, body := c.do(req)
	var ch challenge
	if status != http.StatusPaymentRequired || json.Unmarshal(body, &ch) != nil || ch.PaymentParams == "" {
		c.t.Fatalf("%s %s without a payment: %d %s; want a payment challenge", method, url, status, body)
	}
	return ch
}

// pay asks the signer to pay the challenge, for a fixed-price request or a
// live session; state, the last payment's, continues a session's payments.
func (c customer) pay(ch challenge, kind string, state json.RawMessage) payment {
	c.t.Helper()
	request := map[string]any{"orchestrator": ch.PaymentParams, "type": kind}
	if state != nil {
		request["state"] = state
	}
	body, _ := json.Marshal(request)
	req, _ := http.NewRequest(http.MethodPost, c.signer+"/generate-live-payment", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	status, answer := c.do(req)
	var p payment
	if status != http.StatusOK || json.Unmarshal(answer, &p) != nil || p.Payment == "" || p.SegCreds == "" {
		c.t.Fatalf("the signer's %s payment: %d %s", kind, status, answer)
	}
	return p
}

// paid sends the request with the payment's headers.
func (c customer) paid(method, url string, p payment) (int, []byte) {
	c.t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	req.Header.Set("Livepeer-Payment", p.Payment)
	req.Header.Set("Livepeer-Segment", p.SegCreds)
	return c.do(req)
}

func (c customer) do(req *http.Request) (int, []byte) {
	c.t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", req.Method, req.URL, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

// deposit reads the account's TicketBroker deposit, in wei, from the chain.
func deposit(t *testing.T, stack *stack, account string) *big.Int {
	t.Helper()
	addresses, err := stack.run(time.Minute, "exec", "-T", "chain", "cat", "/shared/addresses.json")
	if err != nil {
		t.Fatalf("the devnet's addresses: %v\n%s", err, addresses)
	}
	var named map[string]string
	if err := json.Unmarshal([]byte(addresses), &named); err != nil || named["TicketBroker"] == "" {
		t.Fatalf("the devnet's addresses name no TicketBroker: %v\n%s", err, addresses)
	}
	out, err := stack.run(time.Minute, "exec", "-T", "chain", "cast", "call", named["TicketBroker"],
		"getSenderInfo(address)(uint256,uint256,uint256,uint256)", account)
	fields := strings.Fields(out)
	if err != nil || len(fields) == 0 {
		t.Fatalf("the TicketBroker's sender info for %s: %v\n%s", account, err, out)
	}
	wei, ok := new(big.Int).SetString(fields[0], 10)
	if !ok {
		t.Fatalf("the TicketBroker's sender info for %s starts with no deposit: %s", account, out)
	}
	return wei
}

// metric sums the node's metric over the series whose labels hold every
// match.
func metric(t *testing.T, stack *stack, name string, match ...string) float64 {
	t.Helper()
	body, err := get(stack.nodeMetrics + "/metrics")
	if err != nil {
		t.Fatalf("the node's metrics: %v", err)
	}
	var sum float64
	for _, line := range strings.Split(body, "\n") {
		series, value, ok := strings.Cut(line, " ")
		if !ok || (series != name && !strings.HasPrefix(series, name+"{")) || !containsAll(series, match) {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			t.Fatalf("the node's metric %s: %q", series, value)
		}
		sum += v
	}
	return sum
}

func containsAll(s string, parts []string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}

// booked sums what the pool's ledger booked as redeemed, in wei, over every
// window: a run near Monday 00:00 UTC books into two.
func booked(t *testing.T, stack *stack) *big.Int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, stack.pool+"/v1/windows", nil)
	req.Header.Set("Authorization", "Bearer "+stack.poolToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("the pool's windows: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var list contracts.WindowList
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &list) != nil {
		t.Fatalf("the pool's windows: %d %s", resp.StatusCode, body)
	}
	sum := new(big.Int)
	for _, w := range list.Windows {
		wei, _ := new(big.Int).SetString(w.RedeemedWei, 10)
		sum.Add(sum, wei)
	}
	return sum
}
