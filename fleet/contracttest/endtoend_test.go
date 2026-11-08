//go:build contract && devnet

package contracttest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// Alice is anvil's test account 5: a public test key, which the devnet funds.
const (
	aliceKey     = "0x8b3a350cf5c34c9194ca85829a2df0ec3153be0318b5e2d3348e872092edffba"
	aliceAddress = "0x9965507D1a55bcC2695C58ba16FB37d819B0A4dc"
)

// TestOnTheDevnetAliceIsPaidHerShareOfWhatTheNodeRedeemed is the end-to-end
// run, nightly: Alice applies to the pool and is approved; she starts her
// server with the command her credential comes with, the agent's real image;
// a customer pays the paid node through its signer for requests her server
// serves; the node redeems the winning tickets on the devnet; the week
// closes; the operator approves its payout; and her address receives
// exactly her share of what the node redeemed, by the settlement rule. Only
// her server serves, so her share is all of it, less the 15% commission.
func TestOnTheDevnetAliceIsPaidHerShareOfWhatTheNodeRedeemed(t *testing.T) {
	stack := startWith(t, []string{"dev/devnet/compose.yaml"},
		"chain", "devnet-setup", "payments-db", "node", "nodeproxy", "relay", "fakeapp", "registry", "signer", "pool", "reader")
	if out, err := stack.run(5*time.Minute, "build", "agent3"); err != nil {
		t.Fatalf("building the agent's image: %v\n%s", err, out)
	}
	accounts, err := stack.run(time.Minute, "exec", "-T", "chain", "cat", "/shared/accounts")
	lines := strings.Fields(accounts)
	if err != nil || len(lines) != 3 {
		t.Fatalf("want the orchestrator's, the signer's and the payout wallet's accounts: %v\n%s", err, accounts)
	}
	signer := lines[1]
	pool := poolAPI{t: t, url: stack.pool}
	pool.call(http.MethodPost, "/v1/terms", stack.poolToken, map[string]string{"scope": "global", "body": "Open Pool's terms."}, nil)

	// Alice signs in with her wallet, applies, and is approved with one
	// server, for deployment applied, whose app the agent runs from its image.
	alice := wallet{t: t, stack: stack, key: aliceKey, address: aliceAddress}
	session := alice.signIn(pool)
	draft := map[string]any{"display_name": "Alice", "servers": []any{map[string]any{"label": "alice-big",
		"gpus": []any{map[string]any{"model": "NVIDIA RTX 4090", "count": 1}}}}}
	var text contracts.ApplicationMessage
	pool.call(http.MethodPost, "/v1/applications/message", session, draft, &text)
	draft["signature"] = alice.sign(text.Message)
	var application contracts.Application
	pool.call(http.MethodPost, "/v1/applications", session, draft, &application)
	var member contracts.Member
	pool.call(http.MethodPost, "/v1/applications/"+application.ID+"/approve", stack.poolToken,
		map[string]any{"servers": []any{map[string]any{"deployments": []string{"applied"}}}}, &member)
	if len(member.Servers) != 1 {
		t.Fatalf("Alice's servers: %+v", member)
	}
	server := member.Servers[0].ID

	// She takes her server's credential, and starts the agent with the
	// command it comes with. Her server passes its test, and serves.
	var credential contracts.MemberCredential
	waitFor(t, "fleet control to register Alice's server", time.Minute, func() bool {
		status, _ := pool.try(http.MethodPost, "/v1/me/servers/"+server+"/credential", session, map[string]any{}, &credential)
		return status == http.StatusOK
	})
	ownersAgent(t, stack, credential.AgentCommand)
	waitFor(t, "Alice's server to serve through the node", 3*time.Minute, func() bool {
		body, err := get(stack.node + "/discovery")
		return err == nil && strings.Contains(body, "/apps/relay-1-applied/app")
	})

	// A customer pays for three requests, which her server serves.
	paidBefore := balance(t, stack, aliceAddress)
	depositBefore := deposit(t, stack, signer)
	c := customer{t: t, node: stack.node, signer: stack.signer, payer: signer}
	applied := stack.node + "/apps/relay-1-applied/app/v1/echo"
	for range 3 {
		status, body := c.paid(http.MethodGet, applied, c.pay(c.challenge(http.MethodGet, applied), "fixed", nil))
		var echo struct {
			App string `json:"app"`
		}
		if status != http.StatusOK || json.Unmarshal(body, &echo) != nil || echo.App != "applied" {
			t.Fatalf("the paid request: %d %s", status, body)
		}
	}

	// The node redeems every winning ticket; the signer's deposit falls by
	// what it redeemed.
	waitFor(t, "the node to settle every winning ticket", 4*time.Minute, func() bool {
		winning := metric(t, stack, "livepeer_payment_tickets_total", `kind="winning"`)
		return winning > 0 && metric(t, stack, "livepeer_redemption_settlements_total", "") == winning
	})
	redeemed := new(big.Int).Sub(depositBefore, deposit(t, stack, signer))

	// The pool's ledger books it all this week, with Alice's usage, the only
	// usage there is: three requests at $0.001.
	seen := ""
	waitFor(t, "the pool to book the week's redemptions and Alice's usage", 3*time.Minute, func() bool {
		w := thisWeek(t, pool, stack.poolToken)
		if now := fmt.Sprintf("%+v", w); now != seen {
			t.Logf("the pool's week: %s", now)
			seen = now
		}
		return w.RedeemedWei == redeemed.String() && len(w.Owners) == 1 && w.Owners[0].OwnerID == "member:"+member.ID &&
			sameValue(w.Owners[0].UsageUSD, "0.003")
	})

	// The week closes: the pool starts again with its clock a week and an
	// hour ahead. The operator approves the payout, and the payout wallet pays.
	monday := thisMonday().Format(time.DateOnly)
	t.Setenv("LFM_POOL_CLOCK_OFFSET", "169h")
	if out, err := stack.run(2*time.Minute, "up", "--detach", "--wait", "--no-deps", "--force-recreate", "pool"); err != nil {
		t.Fatalf("starting the pool a week ahead: %v\n%s", err, out)
	}
	var payout contracts.Payout
	waitFor(t, "the week's payout to wait for the operator", time.Minute, func() bool {
		status, _ := pool.try(http.MethodGet, "/v1/payouts/"+monday, stack.poolToken, nil, &payout)
		return status == http.StatusOK && payout.Status == "waiting"
	})
	// The settlement rule: what the node redeemed, less 15%, shared by usage,
	// all of it Alice's; a wei left over waits for next week.
	share := new(big.Int).Div(new(big.Int).Mul(redeemed, big.NewInt(85)), big.NewInt(100))
	if len(payout.Lines) != 1 || payout.Lines[0].MemberID != member.ID || !strings.EqualFold(payout.Lines[0].Address, aliceAddress) ||
		payout.Lines[0].AmountWei != share.String() {
		t.Fatalf("the payout's lines: %+v; want one, Alice's, of %s wei", payout.Lines, share)
	}
	pool.call(http.MethodPost, "/v1/payouts/"+monday+"/approve", stack.poolToken, map[string]any{}, nil)
	waitFor(t, "Alice's payment to be paid", 2*time.Minute, func() bool {
		pool.call(http.MethodGet, "/v1/payouts/"+monday, stack.poolToken, nil, &payout)
		return payout.Lines[0].Payment == "paid"
	})
	if got := new(big.Int).Sub(balance(t, stack, aliceAddress), paidBefore); got.Cmp(share) != 0 {
		t.Fatalf("Alice's address received %s wei; the node redeemed %s, and her share is %s", got, redeemed, share)
	}
	// The relay reconciled what it metered with what the node charged, every
	// minute of the run, and found them agreeing.
	relayLogs := stack.logs("relay", time.Time{})
	for _, event := range []string{"usage_drift", "usage_unreconciled"} {
		if hasEvent(relayLogs, event) {
			t.Errorf("the relay logged %s:\n%s", event, relayLogs)
		}
	}
}

// poolAPI calls the pool's API.
type poolAPI struct {
	t   *testing.T
	url string
}

// try makes a request with the token, decodes a 2xx answer into out, and
// answers the status and the body.
func (p poolAPI) try(method, path, token string, body, out any) (int, []byte) {
	p.t.Helper()
	var in io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		in = bytes.NewReader(data)
	}
	req, _ := http.NewRequest(method, p.url+path, in)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		p.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 == 2 && out != nil {
		if err := json.Unmarshal(answer, out); err != nil {
			p.t.Fatalf("%s %s: the answer breaks its contract: %v\n%s", method, path, err, answer)
		}
	}
	return resp.StatusCode, answer
}

// call makes a request that must succeed.
func (p poolAPI) call(method, path, token string, body, out any) {
	p.t.Helper()
	if status, answer := p.try(method, path, token, body, out); status/100 != 2 {
		p.t.Fatalf("%s %s: the pool answered %d: %s", method, path, status, answer)
	}
}

// wallet is a browser wallet: it signs as personal_sign does, with foundry's
// cast in the devnet's chain container.
type wallet struct {
	t       *testing.T
	stack   *stack
	key     string
	address string
}

func (w wallet) sign(text string) string {
	w.t.Helper()
	out, err := w.stack.run(time.Minute, "exec", "-T", "chain", "cast", "wallet", "sign", "--private-key", w.key, text)
	if err != nil || !strings.HasPrefix(strings.TrimSpace(out), "0x") {
		w.t.Fatalf("signing as %s: %v\n%s", w.address, err, out)
	}
	return strings.TrimSpace(out)
}

// signIn signs in to the pool as the member site does, and answers the
// session's token.
func (w wallet) signIn(pool poolAPI) string {
	w.t.Helper()
	var nonce contracts.WalletNonce
	pool.call(http.MethodPost, "/v1/sign-in/wallet/nonce", "", nil, &nonce)
	message := strings.Join([]string{
		"127.0.0.1:5174 wants you to sign in with your Ethereum account:", w.address, "", "Sign in to Open Pool.", "",
		"URI: http://127.0.0.1:5174", "Version: 1", "Chain ID: " + strconv.FormatInt(nonce.ChainID, 10), "Nonce: " + nonce.Nonce,
		"Issued At: " + time.Now().UTC().Format(time.RFC3339),
	}, "\n")
	var session contracts.Session
	pool.call(http.MethodPost, "/v1/sign-in/wallet", "", map[string]string{"message": message, "signature": w.sign(message)}, &session)
	return session.Token
}

// balance reads the address's balance, in wei, from the devnet.
func balance(t *testing.T, stack *stack, address string) *big.Int {
	t.Helper()
	out, err := stack.run(time.Minute, "exec", "-T", "chain", "cast", "balance", address)
	wei, ok := new(big.Int).SetString(strings.TrimSpace(out), 10)
	if err != nil || !ok {
		t.Fatalf("the balance of %s: %v\n%s", address, err, out)
	}
	return wei
}

func thisMonday() time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), now.Day()-(int(now.Weekday())+6)%7, 0, 0, 0, 0, time.UTC)
}

// thisWeek is the pool's window for this week.
func thisWeek(t *testing.T, pool poolAPI, token string) contracts.Window {
	t.Helper()
	var list contracts.WindowList
	pool.call(http.MethodGet, "/v1/windows", token, nil, &list)
	for _, w := range list.Windows {
		if w.Start == thisMonday().Format(time.RFC3339) {
			return w
		}
	}
	return contracts.Window{}
}

// sameValue compares two decimal amounts exactly.
func sameValue(a, b string) bool {
	x, okX := new(big.Rat).SetString(a)
	y, okY := new(big.Rat).SetString(b)
	return okX && okY && x.Cmp(y) == 0
}
