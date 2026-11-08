//go:build devnet

package devnet_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// nodeImage is the livepeer/node image the stack pins (dev/compose.yaml).
const nodeImage = "ghcr.io/livepeer/node:sha-d5af6f14f102a3857eb4cdd29d5bdd7f76a31f27"

func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// rpc calls the devnet's JSON-RPC and answers its result as a string.
func rpc(url, method string, params ...any) (string, error) {
	if params == nil {
		params = []any{}
	}
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	res, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var out struct {
		Result string                    `json:"result"`
		Error  *struct{ Message string } `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.Error != nil {
		return "", fmt.Errorf("%s: %s", method, out.Error.Message)
	}
	return out.Result, nil
}

// deployer is anvil's first account, which deployed the contracts and which
// the devnet leaves unlocked.
const deployer = "0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266"

// rpcObject calls the devnet's JSON-RPC and answers an object result.
func rpcObject(url, method string, params ...any) (map[string]any, error) {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	res, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var out struct {
		Result map[string]any `json:"result"`
	}
	return out.Result, json.NewDecoder(res.Body).Decode(&out)
}

// word answers the i-th 32-byte word of a call's hex result.
func word(t *testing.T, result string, i int) *big.Int {
	t.Helper()
	hex := strings.TrimPrefix(result, "0x")
	if len(hex) < 64*(i+1) {
		t.Fatalf("result %s has no word %d", result, i)
	}
	n, _ := new(big.Int).SetString(hex[64*i:64*(i+1)], 16)
	return n
}

func TestTheDevnetHasLivepeersContractsAndAFreshPriceFeed(t *testing.T) {
	image := os.Getenv("LFM_DEVNET_IMAGE")
	if image == "" {
		image = "lfm-devnet:local"
	}
	var addresses map[string]string
	if err := json.Unmarshal([]byte(docker(t, "run", "--rm", "--entrypoint", "cat", image, "/devnet/addresses.json")), &addresses); err != nil {
		t.Fatal(err)
	}

	network := fmt.Sprintf("lfm-devnet-test-%d", os.Getpid())
	docker(t, "network", "create", network)
	t.Cleanup(func() { _ = exec.Command("docker", "network", "rm", network).Run() })
	name := network + "-chain"
	docker(t, "run", "-d", "--rm", "--name", name, "--network", network, "--network-alias", "devnet", "-p", "127.0.0.1::8545", image)
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	url := "http://" + strings.Replace(docker(t, "port", name, "8545/tcp"), "0.0.0.0", "127.0.0.1", 1)

	var chainID string
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		var err error
		if chainID, err = rpc(url, "eth_chainId"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the devnet did not answer: %v", err)
		}
	}
	if chainID != "0x7a69" {
		t.Fatalf("chain id %s, want 31337", chainID)
	}

	// The pinned node reads the protocol through the devnet's Controller.
	chain := func(args ...string) string {
		t.Helper()
		return docker(t, append([]string{"run", "--rm", "--network", network, "-e", "LIVEPEER_CHAIN_RPC_URL=http://devnet:8545",
			"--entrypoint", "/usr/local/bin/livepeer", nodeImage, "chain", "--config=", "--network", "devnet", "--chain-id", "31337",
			"--controller-address", addresses["Controller"]}, args...)...)
	}
	contracts := chain("contracts")
	for _, name := range []string{"BondingManager", "LivepeerToken", "Minter", "RoundsManager", "TicketBroker"} {
		if want := name + ": " + strings.ToLower(addresses[name]); addresses[name] == "" || !strings.Contains(contracts, want) {
			t.Errorf("the node's contracts lack %q:\n%s", want, contracts)
		}
	}
	if protocol := chain("protocol", "get"); !strings.Contains(protocol, "Paused: false") || !strings.Contains(protocol, "Supply: ") {
		t.Errorf("the protocol, unpaused:\n%s", protocol)
	}
	if round := chain("round", "get"); !strings.Contains(round, "Current round: 0") || !strings.Contains(round, "Initialized: true") {
		t.Errorf("round 0, initialized:\n%s", round)
	}

	// Rounds are the rounds manager's own blocks, not anvil's: a round passes
	// when it mines 5,760 of them, and the round's block hash, which tickets
	// are checked against, is whatever it is set to. Anyone may do both; the
	// deployer, unlocked, does. Then the round initializes, which needs the
	// Minter to read the global supply through the data cache's stand-in.
	send := func(data string) {
		t.Helper()
		tx, err := rpc(url, "eth_sendTransaction", map[string]string{"from": deployer, "to": addresses["RoundsManager"], "data": data})
		if err != nil {
			t.Fatalf("%s: %v", data[:10], err)
		}
		for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(200 * time.Millisecond) {
			if receipt, err := rpcObject(url, "eth_getTransactionReceipt", tx); err == nil && receipt["status"] != nil {
				if receipt["status"] != "0x1" {
					t.Fatalf("%s reverted: %v", data[:10], receipt)
				}
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s was not mined", data[:10])
			}
		}
	}
	send("0xf82de7b0" + fmt.Sprintf("%064x", 5760))                                         // mineBlocks(5760)
	send("0x2127c30a" + "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90") // setBlockHash
	send("0xd4807fb2")                                                                      // initializeRound()
	if round := chain("round", "get"); !strings.Contains(round, "Current round: 1") || !strings.Contains(round, "Last initialized round: 1") {
		t.Errorf("round 1, initialized:\n%s", round)
	}

	// The stand-in feed: 2,000 USD an ether at 8 decimals, observed at the
	// latest block, which the devnet mines every second.
	feed := addresses["DevnetPriceFeed"]
	decimals, err := rpc(url, "eth_call", map[string]string{"to": feed, "data": "0x313ce567"}, "latest")
	if err != nil || word(t, decimals, 0).Int64() != 8 {
		t.Fatalf("decimals: %s, %v", decimals, err)
	}
	// The node checks that its feed quotes ETH / USD, by its description: an
	// ABI string, its length at word 1 and its bytes from word 2.
	description, err := rpc(url, "eth_call", map[string]string{"to": feed, "data": "0x7284e416"}, "latest")
	if err != nil || word(t, description, 1).Int64() != 9 || !strings.HasPrefix(strings.TrimPrefix(description, "0x")[128:], "455448202f20555344") {
		t.Errorf("description %s, %v: want ETH / USD", description, err)
	}
	time.Sleep(2 * time.Second) // a block or two since the devnet started
	latest, err := rpc(url, "eth_call", map[string]string{"to": feed, "data": "0xfeaf968c"}, "latest")
	if err != nil {
		t.Fatal(err)
	}
	if answer := word(t, latest, 1); answer.Cmp(big.NewInt(200_000_000_000)) != 0 {
		t.Errorf("answer %s, want 200000000000", answer)
	}
	if updated := time.Unix(word(t, latest, 3).Int64(), 0); time.Since(updated).Abs() > 10*time.Second {
		t.Errorf("updated at %s, %s ago: the feed is stale", updated, time.Since(updated))
	}

	// The node redeems a payer's next ticket once the last redemption is
	// final, so the devnet finalizes a block two blocks deep, not anvil's 64.
	number := func(tag string) int64 {
		t.Helper()
		block, err := rpcObject(url, "eth_getBlockByNumber", tag, false)
		hex, _ := block["number"].(string)
		n, ok := new(big.Int).SetString(strings.TrimPrefix(hex, "0x"), 16)
		if err != nil || !ok {
			t.Fatalf("the %s block: %v, %v", tag, block, err)
		}
		return n.Int64()
	}
	if head, final := number("latest"), number("finalized"); head-final > 2 {
		t.Errorf("block %d is final at block %d, %d deep; want at most 2", final, head, head-final)
	}
}
