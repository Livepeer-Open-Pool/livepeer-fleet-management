//go:build contract

package contracttest

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts/keystore"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// TestAPoolOperatorInstallsFromTheExample: a pool's operator installs a
// region of Open Pool from deploy/, as deploy/POOL.md says, with this
// checkout's images under the names the release publishes: the Fleet
// Manager's install with the pool and the sites laid over it, chosen by
// COMPOSE_FILE in .env. The operator adds a deployment with the fleet CLI
// and publishes terms with openpool. A wallet signs in and applies through
// the pool's public address, as the member site does; the operator approves
// it with openpool; the member takes their server's credential and runs the
// command it came with; and a customer's request through the node's public
// address reaches the member's app. The pool then books that usage, and a
// ticket the reader finds redeemed in the node's payments database; the
// payout wallet answers on its chain; the operator signs in with a mailed
// code from the admin site's origin; and each site is served at its name,
// listing the region.
//
// What a test cannot do is stood in for, and nothing else: Caddy's own
// authority stands for Let's Encrypt; a network named internet stands for the
// internet; anvil stands for Arbitrum; a server that keeps what it is sent
// stands for the mail API; a registry beside the stack holds the app's image;
// and the redeemed ticket is written into the database the node's own
// command made, since only a node paid on a chain wins one (the nightly
// devnet run does).
func TestAPoolOperatorInstallsFromTheExample(t *testing.T) {
	in := installPool(t)

	// The fleet's side, as deploy/README.md says: a deployment and its test.
	in.fleetCLI("deployment", "put", in.file("echo.json", `{"id":"echo","capability":"echo","image":"`+in.app+`",`+
		`"command":["-name","installed"],"env":[],"port":9000,"gpus":"none","shm_size":"","cache_path":"","mode":"single-shot",`+
		`"capacity":2,"price_usd":"0.001","price_unit":"request","events_path":"","envelope":""}`))
	in.fleetCLI("deployment", "test", "put", "echo", in.file("test.json", `{"method":"GET","path":"/healthz","headers":[],`+
		`"body_kind":"none","body":"","parts":[],"expect_status":200,"expect_content_type":"","expect_contains":[],"expect_json":[],`+
		`"expect_min_bytes":0,"expect_stream":{"min_events":0,"last_contains":""},"timeout_ms":5000}`))

	// The pool's side, as deploy/POOL.md says: the terms people sign.
	in.openpool("publish-terms", "global", in.file("terms.md", "Serve what you are sent, and be paid your share.\n"))

	// A wallet signs in and applies, through the pool's public address, with
	// a message addressed to the member site.
	pool := "https://pool.fleet.test:" + in.https
	memberSite := "members.fleet.test:" + in.https
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	address := crypto.PubkeyToAddress(key.PublicKey).Hex()
	var nonce contracts.WalletNonce
	in.call(http.MethodPost, pool+"/v1/sign-in/wallet/nonce", "", "", nil, &nonce)
	message := strings.Join([]string{
		memberSite + " wants you to sign in with your Ethereum account:", address, "", "Sign in to Open Pool.", "",
		"URI: https://" + memberSite, "Version: 1", "Chain ID: " + strconv.FormatInt(nonce.ChainID, 10), "Nonce: " + nonce.Nonce,
		"Issued At: " + time.Now().UTC().Format(time.RFC3339),
	}, "\n")
	var member contracts.Session
	in.call(http.MethodPost, pool+"/v1/sign-in/wallet", "", "https://"+memberSite,
		map[string]string{"message": message, "signature": personalSign(t, key, message)}, &member)
	draft := map[string]any{"display_name": "Alice", "servers": []any{map[string]any{"label": "big",
		"gpus": []any{map[string]any{"model": "NVIDIA RTX 4090", "count": 1}}}}}
	var text contracts.ApplicationMessage
	in.call(http.MethodPost, pool+"/v1/applications/message", member.Token, "https://"+memberSite, draft, &text)
	draft["signature"] = personalSign(t, key, text.Message)
	var application contracts.Application
	in.call(http.MethodPost, pool+"/v1/applications", member.Token, "https://"+memberSite, draft, &application)

	// The operator signs in on the admin site with the code the pool mails,
	// and the pool lets that site's pages call it.
	adminSite := "https://admin.fleet.test:" + in.https
	in.call(http.MethodPost, pool+"/v1/sign-in/operator/code", "", adminSite, map[string]string{"email": "ops@fleet.test"}, nil)
	var code string
	waitUntil(t, "the pool to mail the operator a sign-in code", 30*time.Second, func() bool {
		for _, mail := range in.mailed() {
			if found := regexp.MustCompile(`\b[0-9]{6}\b`).FindString(mail.Text); found != "" && strings.Contains(mail.Subject, "sign-in") {
				if mail.To[0] != "ops@fleet.test" || mail.From != "Open Pool <pool@fleet.test>" {
					t.Fatalf("the sign-in code was mailed from %q to %q", mail.From, mail.To)
				}
				code = found
			}
		}
		return code != ""
	})
	var operator contracts.Session
	in.call(http.MethodPost, pool+"/v1/sign-in/operator", "", adminSite, map[string]string{"email": "ops@fleet.test", "code": code}, &operator)
	var waiting contracts.ApplicationList
	in.call(http.MethodGet, pool+"/v1/applications?status=pending", operator.Token, adminSite, nil, &waiting)
	if len(waiting.Applications) != 1 || waiting.Applications[0].ID != application.ID {
		t.Fatalf("the operator, signed in on the admin site, sees the applications waiting: %+v", waiting)
	}
	// The pool mailed the operator about the application, with a link to its
	// page on the admin site.
	link := adminSite + "/applications/" + application.ID + "?region=us-east"
	waitUntil(t, "the pool to mail the operator about the application", 30*time.Second, func() bool {
		for _, mail := range in.mailed() {
			if strings.Contains(mail.Text, link) {
				return true
			}
		}
		return false
	})

	// The operator approves it with openpool, its server to run the
	// deployment; the member takes the server's credential and runs the
	// command it came with.
	in.openpool("approve", application.ID, "echo")
	var servers contracts.MemberServerStateList
	waitUntil(t, "the member's server to be registered with fleet control", time.Minute, func() bool {
		in.call(http.MethodGet, pool+"/v1/me/servers", member.Token, "https://"+memberSite, nil, &servers)
		return len(servers.Servers) == 1 && servers.Servers[0].Server.Registration == "registered"
	})
	var credential contracts.MemberCredential
	in.call(http.MethodPost, pool+"/v1/me/servers/"+servers.Servers[0].Server.ID+"/credential", member.Token, "https://"+memberSite, nil, &credential)
	if want := " -e FLEET_RELAY_URL=wss://relay.fleet.test:" + in.https + "/tunnel "; !strings.Contains(credential.AgentCommand, want) {
		t.Fatalf("the agent command the member is given:\n%s\nwant it to hold\n%s", credential.AgentCommand, want)
	}
	in.agent("alice-big", credential.AgentCommand)

	waitUntil(t, "the member's instance to enter rotation", 3*time.Minute, func() bool {
		return strings.Contains(in.fleetCLI("servers"), "echo:in")
	})
	waitUntil(t, "the node to offer the app at its public address", time.Minute, func() bool {
		body, err := in.get("https://node.fleet.test:" + in.https + "/discovery")
		return err == nil && strings.Contains(body, "/apps/relay-1-echo/app")
	})
	body, err := in.get("https://node.fleet.test:" + in.https + "/apps/relay-1-echo/app/v1/echo")
	var echo struct {
		App string `json:"app"`
	}
	if err != nil || json.Unmarshal([]byte(body), &echo) != nil || echo.App != "installed" {
		t.Fatalf("a customer's request through the node's public address: %v %s", err, body)
	}

	// The pool's ledger books the ticket the reader found redeemed, and the
	// member's usage once the relay has reported the minute it was served in.
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("openpool windows:\n%s", in.openpool("--json", "windows"))
		}
	})
	thisWeek := func() contracts.Window {
		var list contracts.WindowList
		if err := json.Unmarshal([]byte(in.openpool("--json", "windows")), &list); err != nil || len(list.Windows) == 0 {
			t.Fatalf("openpool windows: %v %+v", err, list)
		}
		now := time.Now().UTC().Format(time.RFC3339)
		for _, w := range list.Windows {
			if w.Start <= now && now < w.End {
				return w
			}
		}
		t.Fatalf("openpool windows: no week holds this moment: %+v", list)
		return contracts.Window{}
	}
	waitUntil(t, "the reader to deliver the redeemed ticket to the pool", time.Minute, func() bool {
		return thisWeek().RedeemedWei == "5000000000000000"
	})
	waitUntil(t, "the pool to book the member's usage", 4*time.Minute, func() bool {
		week := thisWeek()
		return len(week.Owners) == 1 && week.Owners[0].UsageUSD == "0.001"
	})

	// The pool and the reader serve their metrics on listeners of their own,
	// on the host's own network; the pool's public address serves none.
	for service, c := range map[string]struct{ port, has string }{
		"pool":   {"9102", `pool_members{status="active"} 1`},
		"reader": {"9103", "pool_reader_redemptions_delivered_total 1"},
	} {
		out, err := in.compose(time.Minute, "exec", "-T", service, "wget", "-qO-", "http://127.0.0.1:"+c.port+"/metrics")
		if err != nil || !strings.Contains(out, c.has+"\n") {
			t.Errorf("%s's metrics: want %q, got %v\n%s", service, c.has, err, out)
		}
	}
	if res, err := in.client.Get(pool + "/metrics"); err != nil || res.StatusCode != http.StatusNotFound {
		t.Errorf("the pool's public address answered /metrics: %v, %v", res, err)
	}

	// Only the reader, on the host's own network, delivers redemptions: the
	// pool's public address does not offer the way in, though the pool has it.
	for url, want := range map[string]int{pool + "/v1/redemptions": http.StatusNotFound,
		"http://127.0.0.1:" + in.poolPort + "/v1/redemptions": http.StatusUnauthorized} {
		res, err := in.client.Post(url, "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("POST %s with no token: %d, want %d", url, res.StatusCode, want)
		}
	}

	// The reader's container holds the node's payments database and nothing
	// else of the node's: a keystore put where the guide says is out of its
	// reach.
	put := in.command("run", "--rm", "--no-deps", "-T", "--user", "0", "--entrypoint", "install", "node",
		"-o", "livepeer", "-g", "livepeer", "-m", "600", "/dev/stdin", "/home/livepeer/keys/keystore.json")
	put.Stdin = strings.NewReader(`{"a keystore":"stands here"}`)
	if out, err := put.CombinedOutput(); err != nil {
		t.Fatalf("putting a keystore where the guide says: %v\n%s", err, out)
	}
	if out, err := in.compose(time.Minute, "exec", "-T", "reader", "/bin/sh", "-c",
		"find / -name keystore.json 2>/dev/null; echo searched"); strings.TrimSpace(out) != "searched" {
		t.Errorf("the reader's container can reach the node's keystore: %q, %v", out, err)
	}

	// The payout wallet is the keystore's, and answers on its chain.
	var wallet contracts.PayoutWallet
	if err := json.Unmarshal([]byte(in.openpool("--json", "wallet")), &wallet); err != nil || !wallet.Configured ||
		!strings.EqualFold(wallet.Address, in.payoutAddress) || wallet.ChainID != devChainID || wallet.Problem != "" ||
		wallet.BalanceWei != "10000000000000000000000" {
		t.Fatalf("the payout wallet: %+v, %v", wallet, err)
	}

	// Each site is served at its name, listing the region at the pool's
	// public address, which its policy lets it call.
	for site, element := range map[string]string{"admin": "<pool-admin>", "members": "<pool-member>"} {
		origin := "https://" + site + ".fleet.test:" + in.https
		page, policy := in.page(origin + "/payouts")
		if !strings.Contains(page, element) || !strings.Contains(policy, "connect-src 'self' "+pool+";") {
			t.Errorf("%s: want the site's page and a policy naming the pool; got policy %q and\n%s", origin, policy, page)
		}
		var config struct {
			Regions []struct{ ID, Name, API string }
		}
		raw, _ := in.page(origin + "/config.json")
		if err := json.Unmarshal([]byte(raw), &config); err != nil || len(config.Regions) != 1 || config.Regions[0].ID != "us-east" ||
			config.Regions[0].API != pool {
			t.Errorf("%s/config.json: want the region at the pool's public address, got %s, %v", origin, raw, err)
		}
	}
	public := "https://www.fleet.test:" + in.https
	join, policy := in.page(public + "/join/")
	if !strings.Contains(join, `href="https://`+memberSite+`/apply"`) || !strings.Contains(join, `<link rel="canonical" href="`+public+`/join/"`) ||
		!strings.Contains(policy, "connect-src 'self' "+pool+";") {
		t.Errorf("the public site's join page: want a link to the member site, its own address, and a policy naming the pool; got policy %q and\n%s",
			policy, join)
	}
}

// installedPool is a region installed from deploy/, and how a test reaches it.
type installedPool struct {
	t                *testing.T
	dir              string // the copy of deploy/ it runs from
	project, version string
	https            string // the public port, which Caddy listens on inside too
	controlPort      string
	poolPort         string
	mailPort         string
	app              string // the app's image, pinned by digest in the stack's registry
	fleet            string // the fleet CLI
	cli              string // the openpool CLI
	fleetToken       string // fleet control's operator token
	poolToken        string // the pool's operator token
	payoutAddress    string
	socket           string // the Docker socket the agent drives
	client           *http.Client
}

// installPool copies deploy/ to a folder of its own, fills in .env and the
// secrets as deploy/README.md and deploy/POOL.md say, builds this checkout's
// images under the release's names, and starts the stack: the node first, so
// that its payments database is there with a redeemed ticket in it when the
// reader starts, as it is beside a node that charges.
func installPool(t *testing.T) *installedPool {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("the contract tests need Docker with Compose; make test runs the others")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	in := &installedPool{t: t, dir: t.TempDir(), project: "lfm-pin-" + randomName(t), fleetToken: randomName(t) + randomName(t) + randomName(t) + randomName(t),
		poolToken: randomName(t) + randomName(t) + randomName(t) + randomName(t), https: fmt.Sprint(freePort(t)), controlPort: fmt.Sprint(freePort(t)),
		poolPort: fmt.Sprint(freePort(t)), mailPort: fmt.Sprint(freePort(t))}
	in.version = "ct-" + strings.TrimPrefix(in.project, "lfm-pin-")
	in.socket = "/var/run/docker.sock"
	if host, ok := strings.CutPrefix(os.Getenv("DOCKER_HOST"), "unix://"); ok {
		in.socket = host
	}
	for _, f := range []string{"compose.yaml", "pool.yaml", "sites.yaml", "Caddyfile"} {
		copyTo(t, filepath.Join(root, "deploy", f), filepath.Join(in.dir, f))
	}
	copyTo(t, filepath.Join(root, "deploy", "node.env.example"), filepath.Join(in.dir, "node.env"))
	registry, quic := freePort(t), freePort(t)
	in.file(".env", strings.Join([]string{
		// The Fleet Manager's settings, as deploy/README.md has them.
		"NODE_HOST=node.fleet.test", "RELAY_HOST=relay.fleet.test", "RELAY_QUIC_HOST=relay-quic.fleet.test", "ACME_EMAIL=ops@fleet.test",
		"CERT_ISSUER=internal", "HTTPS_PORT=" + in.https, "HTTP_PORT=" + fmt.Sprint(freePort(t)),
		"QUIC_PORT=" + fmt.Sprint(quic), "CONTROL_PORT=" + in.controlPort, "CONSOLE_PORT=" + fmt.Sprint(freePort(t)),
		"FLEET_SUBNET=" + installSubnet(t),
		// The pool's, as deploy/POOL.md has them; test.yaml is the test's own layer.
		"COMPOSE_FILE=compose.yaml:pool.yaml:sites.yaml:test.yaml",
		"POOL_HOST=pool.fleet.test", "REGION_ID=us-east", "REGION_NAME=US East", "OPERATOR_EMAIL=ops@fleet.test",
		"MAIL_FROM=Open Pool <pool@fleet.test>", "MAIL_API=http://mail:8025", "POOL_COUNTS_FROM=" + time.Now().UTC().AddDate(0, 0, -7).Format(time.DateOnly),
		"PAYOUT_CHAIN_ID=" + strconv.Itoa(devChainID), "POOL_PORT=" + in.poolPort,
		"ADMIN_HOST=admin.fleet.test", "MEMBER_HOST=members.fleet.test", "SITE_HOST=www.fleet.test", "PUBLIC_PORT_SUFFIX=:" + in.https,
		`POOL_REGIONS='[{"id":"us-east","name":"US East","api":"https://pool.fleet.test:` + in.https + `"}]'`, ""}, "\n")+
		// The release's images.env ends .env, as the guide has it: here for this
		// checkout's images, which the stack builds, so by tag; only a push
		// gives a digest.
		imagesEnv(in.version))

	secrets := filepath.Join(in.dir, "secrets")
	if err := os.Mkdir(secrets, 0o700); err != nil {
		t.Fatal(err)
	}
	wallet, err := crypto.HexToECDSA(walletKey)
	if err != nil {
		t.Fatal(err)
	}
	in.payoutAddress = crypto.PubkeyToAddress(wallet.PublicKey).Hex()
	ks, err := keystore.EncryptKey(&keystore.Key{Address: crypto.PubkeyToAddress(wallet.PublicKey), PrivateKey: wallet}, "wallet password",
		keystore.LightScryptN, keystore.LightScryptP)
	if err != nil {
		t.Fatal(err)
	}
	cert, certKey := selfSignedFor(t, "relay-quic.fleet.test")
	for name, content := range map[string]string{
		"node_bootstrap": randomName(t) + randomName(t), // no newline: the node reads it byte for byte
		"api_token":      in.fleetToken + "\n", "relay_token": randomName(t) + randomName(t) + "\n",
		"relay-quic.crt": cert, "relay-quic.key": certKey,
		"pool_api_token": in.poolToken + "\n", "reader_token": randomName(t) + randomName(t) + "\n",
		"session_secret": strings.Repeat(randomName(t), 8) + "\n", "mail_api_key": "re_test_key\n",
		"payout-keystore.json": string(ks), "payout-password": "wallet password\n", "payout-rpc": "http://chain:8545\n",
	} {
		in.file(filepath.Join("secrets", name), content)
	}
	in.file("test.yaml", poolTestLayer(root, in.dir, registry, in.mailPort))

	t.Cleanup(func() {
		if t.Failed() {
			out, _ := in.compose(time.Minute, "logs", "--no-color")
			t.Logf("logs of %s:\n%s", in.project, out)
			t.Logf("the daemon's networks:\n%s", networks())
		}
		_, _ = in.compose(3*time.Minute, "down", "--volumes", "--remove-orphans")
		for _, image := range releaseImages {
			_ = exec.Command("docker", "image", "rm", "registry.livepeer.tools/livepeer-open-pool/"+image+":"+in.version).Run()
		}
	})
	// The agent's image is not a service of the host's: the release builds it
	// from the same Dockerfile.
	if out, err := exec.Command("docker", "build", "--quiet", "--file", filepath.Join(root, "dev", "agent.Dockerfile"),
		"--tag", "registry.livepeer.tools/livepeer-open-pool/fleet-agent:"+in.version, root).CombinedOutput(); err != nil {
		t.Fatalf("building the agent's image: %v\n%s", err, out)
	}

	in.must(10*time.Minute, "up", "--detach", "--build", "--wait", "--wait-timeout", "120", "caddy", "registry", "node")
	// Caddy's authority, which every container trusts as they would Let's
	// Encrypt, exists once Caddy has started. Caddy keeps the certificate
	// readable by its owner alone; the relay, which runs as another user,
	// reaches the node through Caddy and must read it too.
	waitUntil(t, "Caddy's authority", time.Minute, func() bool {
		authority := filepath.Join(in.dir, "caddy-root.crt")
		if _, err := in.compose(time.Minute, "cp", "caddy:/data/caddy/pki/authorities/local/root.crt", authority); err != nil {
			return false
		}
		return os.Chmod(authority, 0o644) == nil
	})
	in.client = trustingClient(t, filepath.Join(in.dir, "caddy-root.crt"))

	// The node's payments database, made by the node's own command where a
	// node that charges keeps it, with one ticket redeemed for 0.005 ETH.
	const database = "/home/livepeer/.lpData/payments.sqlite"
	in.must(time.Minute, "exec", "-T", "node", "/bin/sh", "-c", `touch `+database+` && chmod 600 `+database+
		` && livepeer orchestrator redemptions --network offchain --config=`)
	local := filepath.Join(in.dir, "payments.sqlite")
	in.must(time.Minute, "cp", "node:"+database, local)
	win(t, local, 7, 5_000_000_000_000_000, time.Now().UTC())
	data, err := os.Open(local)
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	put := in.command("exec", "-T", "node", "/bin/sh", "-c", "cat > "+database)
	put.Stdin = data
	if out, err := put.CombinedOutput(); err != nil {
		t.Fatalf("putting the redeemed ticket in the node's database: %v\n%s", err, out)
	}

	in.must(20*time.Minute, "up", "--detach", "--build", "--wait", "--wait-timeout", "300")
	waitUntil(t, "the relay to register with the node", 2*time.Minute, func() bool {
		out, _ := in.compose(time.Minute, "logs", "--no-color", "--no-log-prefix", "relay")
		return strings.Contains(out, `"event":"registered"`)
	})
	in.app = pushFakeApp(t, root, fmt.Sprintf("127.0.0.1:%d", registry))
	for binary, module := range map[string]string{"fleet": "fleet", "openpool": "pool"} {
		build := exec.Command("go", "build", "-o", filepath.Join(in.dir, binary), "./cmd/"+binary)
		build.Dir = filepath.Join(root, module)
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("building the %s CLI: %v\n%s", binary, err, out)
		}
	}
	in.fleet, in.cli = filepath.Join(in.dir, "fleet"), filepath.Join(in.dir, "openpool")
	return in
}

// poolTestLayer lays over deploy's files what only a test needs: this
// checkout's images built under the release's names, Caddy's authority
// trusted, the internet network, a registry, a chain, and a mail API that
// keeps what it is sent and lists it.
func poolTestLayer(root, dir string, registry int, mailPort string) string {
	build := func(dockerfile, args string) string {
		return fmt.Sprintf("    build: {context: %s, dockerfile: dev/%s%s}\n", root, dockerfile, args)
	}
	const mail = `const sent = []; require("http").createServer((req, res) => { let body = ""; req.on("data", (d) => (body += d)); ` +
		`req.on("end", () => { if (req.method === "POST") { sent.push(JSON.parse(body)); res.end('{"id":"1"}'); } else res.end(JSON.stringify(sent)); }); }).listen(8025);`
	return "services:\n" +
		"  fleet-control:\n" + build("control.Dockerfile", "") +
		"  console:\n" + build("console.Dockerfile", "") +
		"  pool:\n" + build("pool.Dockerfile", "") +
		"  reader:\n" + build("pool.Dockerfile", "") +
		"  admin:\n" + build("site.Dockerfile", ", args: {SITE: admin}") +
		"  member:\n" + build("site.Dockerfile", ", args: {SITE: member}") +
		"  site:\n" + build("public-site.Dockerfile", "") +
		"  relay:\n" + build("relay.Dockerfile", "") + fmt.Sprintf(`    environment:
      SSL_CERT_FILE: /etc/fleet/test-root.crt
    volumes:
      - %s:/etc/fleet/test-root.crt:ro
    networks:
      default: {}
      internet:
        aliases: [relay-quic.fleet.test]
  caddy:
    networks:
      internet:
        aliases: [node.fleet.test, relay.fleet.test, pool.fleet.test, admin.fleet.test, members.fleet.test, www.fleet.test]
  registry:
    image: registry:2.8.3
    ports:
      - 127.0.0.1:%d:5000
  chain:
    image: %s
    entrypoint: ["anvil", "--host", "0.0.0.0", "--port", "8545", "--chain-id", "%d"]
  mail:
    image: node:24.22.1-alpine
    command: ["node", "-e", %s]
    ports:
      - 127.0.0.1:%s:8025
networks:
  internet: {}
`, filepath.Join(dir, "caddy-root.crt"), registry, anvilImage, devChainID, strconv.Quote(mail), mailPort)
}

// mail is one email the pool sent through the mail API.
type sentMail struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
}

// mailed lists what the pool has sent through the mail API.
func (in *installedPool) mailed() []sentMail {
	in.t.Helper()
	resp, err := http.Get("http://127.0.0.1:" + in.mailPort + "/")
	if err != nil {
		in.t.Fatal(err)
	}
	defer resp.Body.Close()
	var sent []sentMail
	if err := json.NewDecoder(resp.Body).Decode(&sent); err != nil {
		in.t.Fatal(err)
	}
	return sent
}

// call makes a request to the pool at its public address, from a page of
// origin when it names one, which must succeed and, from a page, be allowed
// to that origin; it decodes the answer into out.
func (in *installedPool) call(method, url, token, origin string, body, out any) {
	t := in.t
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = strings.NewReader(string(data))
	}
	req, _ := http.NewRequest(method, url, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	res, err := in.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode/100 != 2 {
		t.Fatalf("%s %s: %d %s", method, url, res.StatusCode, data)
	}
	if got := res.Header.Get("Access-Control-Allow-Origin"); origin != "" && got != origin {
		t.Fatalf("%s %s from a page of %s: the pool allows %q", method, url, origin, got)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, url, err, data)
		}
	}
}

// page fetches a page by one of the stack's public names, and answers it
// with its Content-Security-Policy.
func (in *installedPool) page(url string) (string, string) {
	in.t.Helper()
	resp, err := in.client.Get(url)
	if err != nil {
		in.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		in.t.Fatalf("GET %s: %d %s", url, resp.StatusCode, body)
	}
	return string(body), resp.Header.Get("Content-Security-Policy")
}

func (in *installedPool) get(url string) (string, error) {
	resp, err := in.client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return string(body), fmt.Errorf("GET %s: %d", url, resp.StatusCode)
	}
	return string(body), err
}

// fleetCLI runs the fleet CLI against the installed fleet control, and
// openpool the pool CLI against the installed pool, each as its guide says;
// either fails the test unless it succeeds.
func (in *installedPool) fleetCLI(args ...string) string {
	in.t.Helper()
	return in.run(in.fleet, args, "FLEET_API_URL=http://127.0.0.1:"+in.controlPort, "FLEET_TOKEN="+in.fleetToken)
}

func (in *installedPool) openpool(args ...string) string {
	in.t.Helper()
	return in.run(in.cli, args, "OPENPOOL_API_URL=http://127.0.0.1:"+in.poolPort, "OPENPOOL_TOKEN="+in.poolToken)
}

func (in *installedPool) run(binary string, args []string, env ...string) string {
	in.t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		in.t.Fatalf("%s %s: %v\n%s", filepath.Base(binary), strings.Join(args, " "), err, out)
	}
	return string(out)
}

// file writes a file in the install's folder, and answers its path.
func (in *installedPool) file(name, content string) string {
	path := filepath.Join(in.dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		in.t.Fatal(err)
	}
	return path
}

// command is docker compose in the install's folder, which reads .env there,
// COMPOSE_FILE included, as the operator's does.
func (in *installedPool) command(args ...string) *exec.Cmd {
	cmd := exec.Command("docker", append([]string{"compose", "-p", in.project}, args...)...)
	cmd.Dir = in.dir
	return cmd
}

func (in *installedPool) compose(timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", append([]string{"compose", "-p", in.project}, args...)...)
	cmd.Dir = in.dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (in *installedPool) must(timeout time.Duration, args ...string) {
	in.t.Helper()
	if out, err := in.compose(timeout, args...); err != nil {
		in.t.Fatalf("docker compose %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// agent runs the command a server's credential came with, as its owner
// would, on the internet network, trusting Caddy's authority as it would
// Let's Encrypt. The names the command gives its container, volume and
// Compose project become this test's own, so that two tests' agents do not
// meet on one Docker.
// serverLogins is where a server keeps the registry logins its agent's
// command mounts.
const serverLogins = "/etc/fleet-agent/docker"

func (in *installedPool) agent(server, command string) {
	t := in.t
	t.Helper()
	args := strings.Fields(command)
	if len(args) < 3 || args[0] != "docker" || args[1] != "run" {
		t.Fatalf("not a docker run: %q", command)
	}
	name := in.project + "-" + server
	for i, a := range args {
		switch {
		case a == "fleet-agent" && args[i-1] == "--name":
			args[i] = name
		case a == "/var/run/docker.sock:/var/run/docker.sock":
			args[i] = in.socket + ":/var/run/docker.sock"
		case strings.HasPrefix(a, serverLogins+":"): // the server's, not this machine's
			args[i] = t.TempDir() + strings.TrimPrefix(a, serverLogins)
		case strings.HasPrefix(a, "fleet-agent:"):
			args[i] = name + ":" + strings.TrimPrefix(a, "fleet-agent:")
		}
	}
	root := filepath.Join(in.dir, "caddy-root.crt")
	run := []string{"run", "--network", in.project + "_internet", "-e", "FLEET_AGENT_CONTAINER=" + name, "-e", "FLEET_COMPOSE_PROJECT=" + name,
		"-e", "SSL_CERT_FILE=/etc/fleet/test-root.crt", "-v", root + ":/etc/fleet/test-root.crt:ro"}
	t.Cleanup(func() {
		if t.Failed() {
			out, _ := exec.Command("docker", "logs", name).CombinedOutput()
			t.Logf("the log of agent %s:\n%s", name, out)
		}
		_ = exec.Command("docker", "rm", "--force", name).Run()
		_ = exec.Command("docker", "compose", "-p", name, "down", "--volumes", "--remove-orphans").Run()
		_ = exec.Command("docker", "volume", "rm", name).Run()
	})
	if out, err := exec.Command("docker", append(run, args[2:]...)...).CombinedOutput(); err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// pushFakeApp builds the fake app and pushes it to the registry, answering
// its reference pinned by digest, as a deployment names an image.
func pushFakeApp(t *testing.T, root, registry string) string {
	t.Helper()
	ref := registry + "/fakeapp:pool-install"
	for _, args := range [][]string{
		{"build", "--quiet", "--file", filepath.Join(root, "dev", "fakeapp.Dockerfile"), "--tag", ref, root},
		{"push", "--quiet", ref},
	} {
		if out, err := exec.Command("docker", args...).CombinedOutput(); err != nil {
			t.Fatalf("docker %s: %v\n%s", args[0], err, out)
		}
	}
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", ref).Run() })
	out, err := exec.Command("docker", "image", "inspect", "--format", `{{range .RepoDigests}}{{println .}}{{end}}`, ref).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, digest := range strings.Fields(string(out)) {
		if strings.HasPrefix(digest, registry+"/fakeapp@") {
			return digest
		}
	}
	t.Fatalf("the pushed app has no digest from %s: %s", registry, out)
	return ""
}

// trustingClient is a client that trusts the certificates in caFile, and
// reaches every name under fleet.test at this host.
func trustingClient(t *testing.T, caFile string) *http.Client {
	t.Helper()
	ca, err := os.ReadFile(caFile)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		t.Fatalf("%s holds no certificate", caFile)
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	return &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err == nil && strings.HasSuffix(host, ".fleet.test") {
				addr = net.JoinHostPort("127.0.0.1", port)
			}
			return dialer.DialContext(ctx, network, addr)
		},
	}}
}

// selfSignedFor makes a certificate for name, signed by its own key, as the
// guide's openssl command does, and answers both as PEM.
func selfSignedFor(t *testing.T, name string) (cert, key string) {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &private.PublicKey, private)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
}

func copyTo(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// releaseImages are the images the release's images.env names: the Fleet
// Manager's and Open Pool's.
var releaseImages = []string{"fleet-agent", "fleet-console", "fleet-control", "fleet-relay", "pool", "pool-admin", "pool-member", "pool-site"}

// imagesEnv is the release's images.env for this checkout's images of version,
// each by its tag: as the release writes it, but that only a push gives a
// digest (lfm-2z5).
func imagesEnv(version string) string {
	lines := []string{"# images.env of " + version + ": its images.", "FLEET_VERSION=" + version}
	for _, image := range releaseImages {
		lines = append(lines, strings.ToUpper(strings.ReplaceAll(image, "-", "_"))+"_IMAGE=registry.livepeer.tools/livepeer-open-pool/"+image+":"+version)
	}
	return strings.Join(append(lines, "# end of images.env"), "\n") + "\n"
}
