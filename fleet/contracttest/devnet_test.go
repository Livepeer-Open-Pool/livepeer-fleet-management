//go:build contract && devnet

package contracttest

import (
	"strings"
	"testing"
	"time"
)

// TestAPaidNodeOnTheDevnet runs the stack on the devnet (dev/devnet): the
// setup job registers the node's account as an orchestrator and makes it
// active, and gives the signer a TicketBroker deposit and reserve; the node,
// paid, lists the apps the relay registers with it, and the signer runs.
// make devnet runs it, once the devnet image is built.
func TestAPaidNodeOnTheDevnet(t *testing.T) {
	stack := startWith(t, []string{"dev/devnet/compose.yaml"},
		"chain", "devnet-setup", "payments-db", "node", "nodeproxy", "relay", "agent", "fakeapp", "registry", "signer")

	accounts, err := stack.run(time.Minute, "exec", "-T", "chain", "cat", "/shared/accounts")
	if err != nil {
		t.Fatalf("the setup job's accounts: %v\n%s", err, accounts)
	}
	lines := strings.Fields(accounts)
	if len(lines) != 2 {
		t.Fatalf("want the orchestrator's and the signer's accounts, got %q", accounts)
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
}
