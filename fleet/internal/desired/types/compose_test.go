package types_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

const appImage = "vllm/vllm-openai@sha256:" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func spec() desired.Spec {
	return desired.Spec{Apps: []desired.App{{
		Deployment: "chat-qwen", CacheID: "vllm", Image: appImage,
		Command: []string{"--model", "Qwen/Qwen2.5-7B-Instruct"}, Env: map[string]string{"HF_HOME": "/cache", "PROMPT": "cost: $5"},
		Port: 8000, ShmSize: "8g", CachePath: "/cache",
	}}}
}

func generate(t *testing.T, s desired.Spec) []byte {
	t.Helper()
	data, err := desired.Generate(s)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func parse(t *testing.T, data []byte) *desired.File {
	t.Helper()
	file, err := desired.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// Ported from the fork's TestGeneratedFileIsWhatAMachineRuns; the agent
// holds the tunnel, so there is no tunnel container.
func TestTheGeneratedFileIsWhatAServerRuns(t *testing.T) {
	data := generate(t, spec())
	if again := generate(t, spec()); string(again) != string(data) {
		t.Fatal("the same spec must give the same bytes")
	}
	file := parse(t, data)
	if len(file.Services) != 1 {
		t.Fatalf("one container per app, and nothing else: %v", file.Services)
	}
	app := file.Services["app-chat-qwen"]
	for what, ok := range map[string]bool{
		"its image":                        app.Image == appImage,
		"its command":                      reflect.DeepEqual(app.Command, []string{"--model", "Qwen/Qwen2.5-7B-Instruct"}),
		"a $ of the operator's, literally": app.Environment["PROMPT"] == "cost: $$5",
		"its cache":                        reflect.DeepEqual(app.Volumes, []string{"cache-vllm:/cache"}),
		"every GPU":                        app.Deploy != nil && app.Deploy.Resources.Reservations.Devices[0].Count == "all",
		"a network of its own":             reflect.DeepEqual(app.Networks, []string{"net-chat-qwen"}),
		"labels the agent routes by":       app.Labels[desired.DeploymentLabel] == "chat-qwen" && app.Labels[desired.PortLabel] == "8000",
	} {
		if !ok {
			t.Errorf("the app's container lacks %s: %+v", what, app)
		}
	}
	if strings.Contains(string(data), "ports") {
		t.Error("no port is published on the host")
	}
}

func TestTheAgentFindsEachDeploymentsContainer(t *testing.T) {
	routes := parse(t, generate(t, spec())).Routes()
	want := map[string]desired.Route{"chat-qwen": {Service: "app-chat-qwen", Network: "net-chat-qwen", Port: 8000}}
	if !reflect.DeepEqual(routes, want) {
		t.Fatalf("want %+v, got %+v", want, routes)
	}
}

func TestGPUCountAndNoGPU(t *testing.T) {
	s := spec()
	s.Apps[0].GPUs = 2
	file := parse(t, generate(t, s))
	if got := file.Services["app-chat-qwen"].Deploy.Resources.Reservations.Devices[0].Count; got != float64(2) {
		t.Fatalf("two GPUs: got %v", got)
	}
	s.Apps[0].GPUs, s.Apps[0].NoGPU = 0, true
	if file := parse(t, generate(t, s)); file.Services["app-chat-qwen"].Deploy != nil {
		t.Fatal("no GPU reserved")
	}
}

func TestAServerWithNothingAssignedGetsAnEmptyFile(t *testing.T) {
	if file := parse(t, generate(t, desired.Spec{})); len(file.Services) != 0 {
		t.Fatalf("got %v", file.Services)
	}
}

func TestGenerateRefusesWhatAgentsWouldRefuse(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*desired.Spec)
		want   string
	}{
		"an unpinned image": {func(s *desired.Spec) { s.Apps[0].Image = "vllm/vllm-openai:latest" }, "not pinned by digest"},
		"two of one":        {func(s *desired.Spec) { s.Apps = append(s.Apps, s.Apps[0]) }, "share the deployment"},
		"no port":           {func(s *desired.Spec) { s.Apps[0].Port = 0 }, "port"},
	} {
		t.Run(name, func(t *testing.T) {
			s := spec()
			c.change(&s)
			if _, err := desired.Generate(s); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error saying %q, got %v", c.want, err)
			}
		})
	}
}

// edit returns the generated file with one change made to its JSON.
func edit(t *testing.T, change func(file, app map[string]any)) []byte {
	t.Helper()
	var file map[string]any
	if err := json.Unmarshal(generate(t, spec()), &file); err != nil {
		t.Fatal(err)
	}
	change(file, file["services"].(map[string]any)["app-chat-qwen"].(map[string]any))
	out, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Ported from the fork's TestAgentRefusesWhatReachesOutsideTheContainers.
func TestTheAgentRefusesWhatReachesOutsideTheContainers(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(file, app map[string]any)
		want   string
	}{
		"privileged":        {func(_, app map[string]any) { app["privileged"] = true }, `unknown field "privileged"`},
		"host network":      {func(_, app map[string]any) { app["network_mode"] = "host" }, `unknown field "network_mode"`},
		"host pid":          {func(_, app map[string]any) { app["pid"] = "host" }, `unknown field "pid"`},
		"added capability":  {func(_, app map[string]any) { app["cap_add"] = []string{"SYS_ADMIN"} }, `unknown field "cap_add"`},
		"device":            {func(_, app map[string]any) { app["devices"] = []string{"/dev/sda:/dev/sda"} }, `unknown field "devices"`},
		"published port":    {func(_, app map[string]any) { app["ports"] = []string{"8000:8000"} }, `unknown field "ports"`},
		"host path":         {func(_, app map[string]any) { app["volumes"] = []string{"/:/host"} }, "does not mount a volume declared in the file"},
		"docker socket":     {func(_, app map[string]any) { app["volumes"] = []string{"/var/run/docker.sock:/var/run/docker.sock"} }, "does not mount a volume declared in the file"},
		"relative path":     {func(_, app map[string]any) { app["volumes"] = []string{"./x:/x"} }, "does not mount a volume declared in the file"},
		"undeclared volume": {func(_, app map[string]any) { app["volumes"] = []string{"other:/x"} }, "does not mount a volume declared in the file"},
		"volume options":    {func(_, app map[string]any) { app["volumes"] = []string{"cache-vllm:/cache:shared"} }, "with no options"},
		"bind through a volume driver": {func(file, _ map[string]any) {
			file["volumes"].(map[string]any)["cache-vllm"] = map[string]any{"driver_opts": map[string]string{"type": "none", "o": "bind", "device": "/"}}
		}, `unknown field "driver_opts"`},
		"external network": {func(file, _ map[string]any) {
			file["networks"].(map[string]any)["net-chat-qwen"] = map[string]any{"external": true}
		}, `unknown field "external"`},
		"undeclared network": {func(_, app map[string]any) { app["networks"] = []string{"host"} }, `network "host" is not declared`},
		"unpinned image":     {func(_, app map[string]any) { app["image"] = "ubuntu:latest" }, "not pinned by digest"},
		"another project":    {func(file, _ map[string]any) { file["name"] = "other" }, "must be named"},
		"other device driver": {func(_, app map[string]any) {
			app["deploy"] = map[string]any{"resources": map[string]any{"reservations": map[string]any{"devices": []any{map[string]any{"driver": "cdi", "count": "all", "capabilities": []string{"gpu"}}}}}}
		}, "only NVIDIA GPUs"},
		"top-level include": {func(file, _ map[string]any) { file["include"] = []string{"/etc/other.yml"} }, `unknown field "include"`},
		"secrets": {func(file, _ map[string]any) {
			file["secrets"] = map[string]any{"s": map[string]string{"file": "/etc/shadow"}}
		}, `unknown field "secrets"`},
		"a route with no port": {func(_, app map[string]any) {
			app["labels"].(map[string]any)["fleet.port"] = "http"
		}, "a port from 1 to 65535"},
		"a route to port 0": {func(_, app map[string]any) {
			app["labels"].(map[string]any)["fleet.port"] = "0"
		}, "a port from 1 to 65535"},
		"a route to no deployment": {func(_, app map[string]any) {
			delete(app["labels"].(map[string]any), "fleet.deployment")
		}, "must name its deployment"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := desired.Parse(edit(t, tc.change)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error saying %q, got %v", tc.want, err)
			}
		})
	}
}

// Ported from the fork's TestSignatureCoversTheFileTheMachineAndTheTime.
func TestTheSignatureCoversTheFileTheServerAndTheTime(t *testing.T) {
	public, key, _ := ed25519.GenerateKey(rand.Reader)
	signed := desired.Sign(key, "gpu-1", time.Unix(1_800_000_000, 0), generate(t, spec()))
	file, err := desired.Verify(public, signed)
	if err != nil || len(file.Services) != 1 {
		t.Fatalf("got %+v, %v", file, err)
	}
	for name, tamper := range map[string]func(*desired.Signed){
		"file":      func(s *desired.Signed) { s.Compose = strings.Replace(s.Compose, "8000", "8001", 1) },
		"server":    func(s *desired.Signed) { s.ServerID = "gpu-2" },
		"time":      func(s *desired.Signed) { s.IssuedAt++ },
		"signature": func(s *desired.Signed) { s.Signature = "AAAA" },
	} {
		t.Run(name, func(t *testing.T) {
			tampered := signed
			tamper(&tampered)
			if _, err := desired.Verify(public, tampered); err == nil || !strings.Contains(err.Error(), "not signed by the operator's key") {
				t.Fatalf("got %v", err)
			}
		})
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if _, err := desired.Verify(other, signed); err == nil || !strings.Contains(err.Error(), "not signed by the operator's key") {
		t.Fatalf("another key: got %v", err)
	}
}

func TestASignedFileIsStillCheckedAgainstTheAllowlist(t *testing.T) {
	public, key, _ := ed25519.GenerateKey(rand.Reader)
	bad := edit(t, func(_, app map[string]any) { app["privileged"] = true })
	if _, err := desired.Verify(public, desired.Sign(key, "gpu-1", time.Now(), bad)); err == nil || !strings.Contains(err.Error(), `unknown field "privileged"`) {
		t.Fatalf("got %v", err)
	}
}

func TestAPublicKeyIsWrittenInOneLine(t *testing.T) {
	public, _, _ := ed25519.GenerateKey(rand.Reader)
	encoded := desired.EncodePublicKey(public)
	if len(encoded) != 43 {
		t.Fatalf("want 43 characters, got %q", encoded)
	}
	decoded, err := desired.ParsePublicKey(" " + encoded + "\n")
	if err != nil || !decoded.Equal(public) {
		t.Fatalf("got %v, %v", decoded, err)
	}
	if _, err := desired.ParsePublicKey("short"); err == nil {
		t.Fatal("a short key must be refused")
	}
}

// The signed file names the image the server's agent should run, when fleet
// control wants it to move; Docker Compose reads the key as an extension and
// does nothing with it.
func TestTheFileNamesTheAgentsImageWhenItShouldMove(t *testing.T) {
	const agent = "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.1"
	data, err := desired.Generate(desired.Spec{AgentImage: agent})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"x-fleet-agent-image": "`+agent+`"`) {
		t.Fatalf("the file: %s", data)
	}
	file, err := desired.Parse(data)
	if err != nil || file.AgentImage != agent {
		t.Fatalf("the agent reads it back: %+v, %v", file, err)
	}

	stay, _ := desired.Generate(desired.Spec{})
	if strings.Contains(string(stay), "x-fleet-agent-image") {
		t.Fatalf("a file that asks no move names no image: %s", stay)
	}
	if file, err := desired.Parse(stay); err != nil || file.AgentImage != "" {
		t.Fatalf("no move: %+v, %v", file, err)
	}

	pinned := "registry.example.com/agent@sha256:" + strings.Repeat("a", 64)
	for image, ok := range map[string]bool{pinned: true, "agent": true, "-v /:/host agent": false, "--privileged": false,
		"Agent:Latest": false, "agent:v1 extra": false, strings.Repeat("a", 300): false} {
		_, genErr := desired.Generate(desired.Spec{AgentImage: image})
		_, parseErr := desired.Parse([]byte(`{"name":"fleet","services":{},"x-fleet-agent-image":"` + image + `"}`))
		if (genErr == nil) != ok || (parseErr == nil) != ok {
			t.Errorf("the agent image %q: generated %v, parsed %v; want accepted %t", image, genErr, parseErr, ok)
		}
	}
}

// The signed file names the node's public address, when fleet control knows
// it: an agent that cannot reach it answers for its name on its apps'
// networks. Compose reads the key as an extension and does nothing with it.
func TestTheFileNamesTheNodesAddress(t *testing.T) {
	const node = "node.example.com:443"
	data, err := desired.Generate(desired.Spec{NodeAddress: node})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"x-fleet-node-address": "`+node+`"`) {
		t.Fatalf("the file: %s", data)
	}
	if file, err := desired.Parse(data); err != nil || file.NodeAddress != node {
		t.Fatalf("the agent reads it back: %+v, %v", file, err)
	}
	none, _ := desired.Generate(desired.Spec{})
	if strings.Contains(string(none), "x-fleet-node-address") {
		t.Fatalf("a file with no address names none: %s", none)
	}
	// A name and a port, and nothing an agent would pass to Docker as more.
	// A name, since an agent answers for the node by name: an app that
	// asks for an IP address asks no one where it is.
	for address, ok := range map[string]bool{"node.example.com:443": true, "node-public:8443": true, "10.0.0.7:8935": false,
		"node.example.com": false, "node.example.com:0": false, "node.example.com:70000": false, "https://node.example.com:443": false,
		"node example.com:443": false, "--alias evil:443": false, "node.example.com:443 --privileged": false, ":443": false,
		"-node.example.com:443": false, strings.Repeat("a", 254) + ":443": false} {
		_, err := desired.Generate(desired.Spec{NodeAddress: address})
		if (err == nil) != ok {
			t.Errorf("fleet control signing %q: %v", address, err)
		}
		raw := strings.Replace(string(none), `"name": "fleet"`, `"name": "fleet", "x-fleet-node-address": `+strconv.Quote(address), 1)
		if _, err := desired.Parse([]byte(raw)); (err == nil) != ok {
			t.Errorf("an agent reading %q: %v", address, err)
		}
	}
}
