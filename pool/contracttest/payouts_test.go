//go:build contract

package contracttest

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/accounts/keystore"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// anvilImage is the dev chain the payout wallet pays on: Foundry's anvil
// 1.5.1, pinned by digest as the node is.
const anvilImage = "ghcr.io/foundry-rs/foundry@sha256:3a70bfa9bd2c732a767bb60d12c8770b40e8f9b6cca28efc4b12b1be81c7f28e"

// The dev chain's id, and the payout wallet's key: anvil's first account,
// funded with test ether. Test values only.
const (
	devChainID = 31337
	walletKey  = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"
	apiToken   = "pool-api-token"
	readerTok  = "reader-token"
)

// Tests choose their ports from testPorts up to kernelPortsFrom: above the
// dev stacks' (tools/devenv, from 20000 for 4,000), and below the range the
// kernel hands out itself, from 32768 unless set otherwise.
const (
	testPorts       = 24000
	kernelPortsFrom = 32768
)

// freePort answers a port nothing on this host holds, for TCP or UDP, for a
// container to publish or a process to listen on. Not one of the kernel's
// own: it gives those to Docker publishing a port it chooses, and to every
// client's socket, and one could take it before what it is for binds it
// (lfm-519).
func freePort(t *testing.T) int {
	t.Helper()
	for range 100 {
		port := testPorts + rand.IntN(kernelPortsFrom-testPorts)
		tcp, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
		if err != nil {
			continue
		}
		udp, err := net.ListenPacket("udp", fmt.Sprintf(":%d", port))
		_ = tcp.Close()
		if err != nil {
			continue
		}
		_ = udp.Close()
		return port
	}
	t.Fatalf("no free port from %d to %d", testPorts, kernelPortsFrom)
	return 0
}

// devChain starts anvil in Docker, mining only when told to, and answers a
// client of its RPC and the RPC's URL.
func devChain(t *testing.T) (*rpc.Client, string) {
	t.Helper()
	port := freePort(t)
	name := fmt.Sprintf("lfm-anvil-%d-%d", os.Getpid(), port)
	out, err := exec.Command("docker", "run", "-d", "--rm", "--name", name, "-p", fmt.Sprintf("127.0.0.1:%d:8545", port),
		"--entrypoint", "anvil", anvilImage, "--host", "0.0.0.0", "--port", "8545", "--chain-id", strconv.Itoa(devChainID),
		"--no-mining").CombinedOutput()
	if err != nil {
		t.Fatalf("starting anvil: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	client, err := rpc.Dial(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	waitUntil(t, "anvil to answer", 30*time.Second, func() bool {
		var id string
		return client.Call(&id, "eth_chainId") == nil
	})
	return client, url
}

func waitUntil(t *testing.T, what string, limit time.Duration, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(limit); !done(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("gave up after %v waiting for %s", limit, what)
		}
	}
}

// poolProcess is the pool service built from this checkout, which a test
// starts, kills and starts again on the same database.
type poolProcess struct {
	t      *testing.T
	binary string
	dir    string
	url    string
	cmd    *exec.Cmd
	logs   *bytes.Buffer
	// clockOffset, when set, moves the pool's clock ahead from its next start.
	clockOffset string
	// rpcFromFile gives the chain's RPC address in a file the config names.
	rpcFromFile bool
}

func buildPool(t *testing.T) *poolProcess {
	t.Helper()
	dir := t.TempDir()
	binary := filepath.Join(dir, "pool")
	build := exec.Command("go", "build", "-o", binary, "./cmd/pool")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the pool: %v\n%s", err, out)
	}
	p := &poolProcess{t: t, binary: binary, dir: dir, url: fmt.Sprintf("http://127.0.0.1:%d", freePort(t)), logs: &bytes.Buffer{}}
	t.Cleanup(func() {
		p.kill()
		if t.Failed() {
			t.Logf("the pool's log:\n%s", p.logs.String())
		}
	})
	return p
}

func (p *poolProcess) file(name, content string) string {
	path := filepath.Join(p.dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		p.t.Fatal(err)
	}
	return path
}

// start writes the config, with settleDelay keeping last week open or
// letting it close, and starts the pool until it answers.
func (p *poolProcess) start(control, chain string, countsFrom time.Time, settleDelay string) {
	t := p.t
	t.Helper()
	key, err := crypto.HexToECDSA(walletKey)
	if err != nil {
		t.Fatal(err)
	}
	ks, err := keystore.EncryptKey(&keystore.Key{Address: crypto.PubkeyToAddress(key.PublicKey), PrivateKey: key}, "wallet password",
		keystore.LightScryptN, keystore.LightScryptP)
	if err != nil {
		t.Fatal(err)
	}
	settings := map[string]any{
		"listen": strings.TrimPrefix(p.url, "http://"), "database": filepath.Join(p.dir, "pool.sqlite"), "control_api": control,
		"control_token_file": p.file("control_token", operatorToken), "reader_token_file": p.file("reader_token", readerTok),
		"api_token_file": p.file("api_token", apiToken), "counts_from": countsFrom.Format(time.DateOnly), "poll_every": "1s",
		"settle_delay": settleDelay,
		"sign_in": map[string]any{"session_secret_file": p.file("session_secret", strings.Repeat("s", 40)), "domains": []string{"member.test"},
			"operator_email": "ops@open-pool.test"},
		"people":   map[string]any{"region": "us-east", "region_name": "US East", "admin_site": "https://admin.open-pool.test"},
		"settings": map[string]any{"commission": "0.15", "batches_need_approval": true},
		"payouts": map[string]any{"rpc": chain, "chain_id": devChainID, "keystore_file": p.file("keystore.json", string(ks)),
			"password_file": p.file("password", "wallet password"), "replace_after": "10m"},
	}
	if p.clockOffset != "" {
		settings["clock_offset"] = p.clockOffset
	}
	if p.rpcFromFile {
		payouts := settings["payouts"].(map[string]any)
		delete(payouts, "rpc")
		payouts["rpc_file"] = p.file("rpc", chain+"\n")
	}
	config, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	p.cmd = exec.Command(p.binary, "-config", p.file("pool.json", string(config)))
	p.cmd.Stdout, p.cmd.Stderr = p.logs, p.logs
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the pool to answer", 30*time.Second, func() bool {
		res, err := http.Get(p.url + "/healthz")
		if err == nil {
			res.Body.Close()
		}
		return err == nil && res.StatusCode == http.StatusOK
	})
}

// kill stops the pool at once, as a crash would: no chance to finish anything.
func (p *poolProcess) kill() {
	if p.cmd == nil || p.cmd.Process == nil {
		return
	}
	_ = p.cmd.Process.Signal(syscall.SIGKILL)
	_ = p.cmd.Wait()
	p.cmd = nil
}

// call makes a request to the pool, which must succeed, and decodes its answer into out.
func (p *poolProcess) call(method, path, token string, body, out any) {
	t := p.t
	t.Helper()
	var in io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		in = bytes.NewReader(data)
	}
	req, _ := http.NewRequest(method, p.url+path, in)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode/100 != 2 {
		t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, data)
		}
	}
}

// personalSign signs text as a browser wallet's personal_sign does.
func personalSign(t *testing.T, key *ecdsa.PrivateKey, text string) string {
	t.Helper()
	sig, err := crypto.Sign(accounts.TextHash([]byte(text)), key)
	if err != nil {
		t.Fatal(err)
	}
	sig[crypto.RecoveryIDOffset] += 27
	return "0x" + hex.EncodeToString(sig)
}

// applyAndJoin has a new wallet sign in, apply with the terms signed, and be
// approved by the operator; it answers the wallet's key and its member id.
func applyAndJoin(t *testing.T, pool *poolProcess) (*ecdsa.PrivateKey, string) {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	address := crypto.PubkeyToAddress(key.PublicKey).Hex()
	var nonce contracts.WalletNonce
	pool.call(http.MethodPost, "/v1/sign-in/wallet/nonce", "", nil, &nonce)
	message := strings.Join([]string{
		"member.test wants you to sign in with your Ethereum account:", address, "", "Sign in to Open Pool.", "",
		"URI: https://member.test", "Version: 1", "Chain ID: " + strconv.FormatInt(nonce.ChainID, 10), "Nonce: " + nonce.Nonce,
		"Issued At: " + time.Now().UTC().Format(time.RFC3339),
	}, "\n")
	var session contracts.Session
	pool.call(http.MethodPost, "/v1/sign-in/wallet", "", map[string]string{"message": message, "signature": personalSign(t, key, message)}, &session)
	draft := map[string]any{"display_name": "Alice", "servers": []any{map[string]any{"label": "big",
		"gpus": []any{map[string]any{"model": "NVIDIA RTX 4090", "count": 1}}}}}
	var text contracts.ApplicationMessage
	pool.call(http.MethodPost, "/v1/applications/message", session.Token, draft, &text)
	draft["signature"] = personalSign(t, key, text.Message)
	var application contracts.Application
	pool.call(http.MethodPost, "/v1/applications", session.Token, draft, &application)
	var member contracts.Member
	pool.call(http.MethodPost, "/v1/applications/"+application.ID+"/approve", apiToken,
		map[string]any{"servers": []any{map[string]any{"deployments": []string{}}}}, &member)
	return key, member.ID
}

// TestAPayoutIsPaidOnceOnADevChainAcrossACrashMidSend: Alice is approved
// and her servers serve last week, the only usage there is; the node
// redeemed 0.05 ETH that week. The week closes, and the operator approves
// its payout. The payout wallet sends Alice's payment, and the pool crashes
// before the chain mines it, starts again and finds it still unmined, then
// crashes again while the chain mines it. Once the pool starts again, the
// payment is paid, once: Alice holds 0.05 ETH less the 15% commission, and
// the wallet sent one transaction.
func TestAPayoutIsPaidOnceOnADevChainAcrossACrashMidSend(t *testing.T) {
	ctx := context.Background()
	chainRPC, chain := devChain(t)
	eth := ethclient.NewClient(chainRPC)
	control := fleetControl(t)
	today := time.Now().UTC()
	thisMonday := time.Date(today.Year(), today.Month(), today.Day()-(int(today.Weekday())+6)%7, 0, 0, 0, 0, time.UTC)
	lastMonday := thisMonday.AddDate(0, 0, -7)

	pool := buildPool(t)
	pool.start(control, chain, lastMonday, "200h")
	pool.call(http.MethodPost, "/v1/terms", apiToken, map[string]string{"scope": "global", "body": "Open Pool's terms."}, nil)
	alice, memberID := applyAndJoin(t, pool)
	aliceAddress := crypto.PubkeyToAddress(alice.PublicKey)

	ended := lastMonday.Add(26 * time.Hour)
	deliver(t, control, []contracts.UsageRecord{{RecordID: "gpu:chat:1", Kind: "requests", RelayID: "relay-1", ServerID: memberID + "-1",
		DeploymentID: "chat", OwnerID: "member:" + memberID, StartedAt: ended.Add(-time.Minute).Format(time.RFC3339Nano),
		EndedAt: ended.Format(time.RFC3339Nano), Requests: 100, PriceUSD: "0.001", PriceUnit: "request", ValueUSD: "0.1"}})
	pool.call(http.MethodPost, "/v1/redemptions", readerTok, contracts.RedemptionReport{Redemptions: []contracts.Redemption{{
		TicketID: "0x" + strings.Repeat("ab", 65), NodeID: "us-east-1", FaceValueWei: "50000000000000000",
		Sender: "0x" + strings.Repeat("1", 40), Recipient: "0x" + strings.Repeat("2", 40), TxHash: "0x" + strings.Repeat("c", 64),
		SettledAt: ended.Add(time.Hour).Format(time.RFC3339Nano)}}}, nil)

	// The pool starts again with a short settle delay, so last week closes.
	pool.kill()
	pool.start(control, chain, lastMonday, "1s")
	monday := lastMonday.Format(time.DateOnly)
	line := func() contracts.PayoutLine {
		var payout contracts.Payout
		pool.call(http.MethodGet, "/v1/payouts/"+monday, apiToken, nil, &payout)
		for _, l := range payout.Lines {
			if l.MemberID == memberID {
				return l
			}
		}
		return contracts.PayoutLine{}
	}
	waitUntil(t, "last week's payout to wait for approval", 60*time.Second, func() bool {
		var list contracts.PayoutList
		pool.call(http.MethodGet, "/v1/payouts", apiToken, nil, &list)
		return len(list.Payouts) == 1 && list.Payouts[0].Status == "waiting"
	})
	if got := line(); got.AmountWei != "42500000000000000" || got.Address != aliceAddress.Hex() {
		t.Fatalf("Alice's line: %+v", got)
	}

	// Approved, the payment is signed, kept and sent; the chain mines nothing yet.
	pool.call(http.MethodPost, "/v1/payouts/"+monday+"/approve", apiToken, map[string]any{}, nil)
	waitUntil(t, "the payment to be sent", 60*time.Second, func() bool { return line().Payment == "sending" })
	sent := line().TxHash
	if sent == "" {
		t.Fatal("a payment being sent names no transaction")
	}

	// The pool crashes with the transaction in the chain's pool, unmined, and
	// starts again: a pass finds no receipt and sends the kept transaction
	// again, never a new one.
	pool.kill()
	pool.start(control, chain, lastMonday, "1s")
	time.Sleep(12 * time.Second) // the pool sends payouts every 10 s
	if got := line(); got.Payment != "sending" || got.TxHash != sent {
		t.Fatalf("after a pass with nothing mined: %+v", got)
	}
	// It crashes again; the chain mines while it is down, and it starts again.
	pool.kill()
	if err := chainRPC.Call(nil, "evm_mine"); err != nil {
		t.Fatal(err)
	}
	pool.start(control, chain, lastMonday, "1s")
	waitUntil(t, "the payment to be paid", 60*time.Second, func() bool { return line().Payment == "paid" })
	if got := line().TxHash; got != sent {
		t.Fatalf("paid in %s, but %s was sent before the crash", got, sent)
	}

	// Paid once: later passes and blocks change nothing.
	time.Sleep(12 * time.Second) // the pool sends payouts every 10 s
	for range 3 {
		if err := chainRPC.Call(nil, "evm_mine"); err != nil {
			t.Fatal(err)
		}
	}
	balance, err := eth.BalanceAt(ctx, aliceAddress, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := new(big.Int).SetString("42500000000000000", 10); balance.Cmp(want) != 0 {
		t.Fatalf("Alice holds %s wei, want %s", balance, want)
	}
	walletKeyECDSA, _ := crypto.HexToECDSA(walletKey)
	sentTxs, err := eth.NonceAt(ctx, crypto.PubkeyToAddress(walletKeyECDSA.PublicKey), nil)
	if err != nil {
		t.Fatal(err)
	}
	if sentTxs != 1 {
		t.Fatalf("the payout wallet sent %d transactions, want 1", sentTxs)
	}
	if line().Payment != "paid" {
		t.Fatalf("the payment is %s after more blocks", line().Payment)
	}
}

// TestThePoolNeverSaysItsRPCAddress: an RPC address often holds its
// provider's key, so the pool takes it from a file, and when the chain does
// not answer, neither the payout wallet's problem, which the admin site
// shows, nor the pool's log says the address the request went to.
func TestThePoolNeverSaysItsRPCAddress(t *testing.T) {
	control := fleetControl(t)
	pool := buildPool(t)
	pool.rpcFromFile = true
	// Nothing listens there: every call fails, and Go's error names the address.
	pool.start(control, fmt.Sprintf("http://127.0.0.1:%d/v2/its-key", refusingPort(t)), time.Now().UTC().AddDate(0, 0, -7), "10m")

	var wallet struct {
		Configured bool   `json:"configured"`
		Problem    string `json:"problem"`
	}
	pool.call(http.MethodGet, "/v1/payout-wallet", apiToken, nil, &wallet)
	if !wallet.Configured || !strings.Contains(wallet.Problem, "connection refused") {
		t.Fatalf("the payout wallet, with its chain not answering: %+v", wallet)
	}
	if strings.Contains(wallet.Problem, "its-key") {
		t.Errorf("the payout wallet's problem says the RPC address: %s", wallet.Problem)
	}
	if strings.Contains(pool.logs.String(), "its-key") {
		t.Errorf("the pool's log says the RPC address:\n%s", pool.logs.String())
	}
}

// refusingPort is a port on this host that refuses connections for as long
// as the test runs: bound, so nothing else is given it, and not listening.
// A port asked for and given back can be another server's a moment later,
// the pool's own among them.
func refusingPort(t *testing.T) int {
	t.Helper()
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Close(fd) })
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}); err != nil {
		t.Fatal(err)
	}
	bound, err := syscall.Getsockname(fd)
	if err != nil {
		t.Fatal(err)
	}
	return bound.(*syscall.SockaddrInet4).Port
}

func TestARefusingPortRefusesAndIsNotGivenAway(t *testing.T) {
	port := refusingPort(t)
	address := fmt.Sprintf("127.0.0.1:%d", port)
	if conn, err := net.DialTimeout("tcp", address, time.Second); err == nil || !strings.Contains(err.Error(), "connection refused") {
		if conn != nil {
			conn.Close()
		}
		t.Fatalf("dialing it: %v; want connection refused", err)
	}
	if l, err := net.Listen("tcp", address); err == nil {
		l.Close()
		t.Fatal("another server was given the port")
	}
}
