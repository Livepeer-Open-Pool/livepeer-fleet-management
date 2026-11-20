// Package types holds a server's desired state: the Docker Compose file that
// says which app containers it runs. Fleet control generates and signs it;
// the fleet agent verifies the signature and then checks the file against an
// allowlist of its own, so that even a correctly signed file cannot ask for
// more than app containers on private networks. Ported from the go-livepeer
// pool's compose package, without its tunnel containers: here the agent
// holds the server's one tunnel, and routes to each app over its network.
package types

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Project is the name every generated file carries. An agent applies the
// file under this project name.
const Project = "fleet"

// The labels by which the agent finds the container of each deployment.
const (
	DeploymentLabel = "fleet.deployment"
	PortLabel       = "fleet.port" // the port the app serves HTTP on
)

// App is one deployment a server runs: the container that serves it.
type App struct {
	Deployment string // names the container and its network; unique on the server
	// CacheID names the volume its model files are kept in. It stays the same
	// across versions, so a new version does not download them again.
	CacheID   string
	Image     string
	Command   []string
	Env       map[string]string
	Port      int
	GPUs      int  // how many GPUs it gets; 0 means all of them, unless NoGPU
	NoGPU     bool // it needs none
	ShmSize   string
	CachePath string // where the cache volume is mounted; empty for none
}

// Spec is everything one server runs.
type Spec struct {
	Apps []App
	// AgentImage is the image the server's fleet agent should run; empty to
	// leave the agent as it is.
	AgentImage string
	// NodeAddress is the node's public address, host:port, where a live
	// app makes its session's channels; empty when fleet control names none.
	NodeAddress string
}

// File is a Compose file restricted to what fleet control may ask of a
// server. Decoding is strict: a key that is not here is refused.
type File struct {
	Name     string              `json:"name"`
	Services map[string]Service  `json:"services"`
	Networks map[string]struct{} `json:"networks,omitempty"`
	Volumes  map[string]struct{} `json:"volumes,omitempty"`
	// AgentImage is the image the server's fleet agent should run, which an
	// agent that runs another replaces itself with; empty to leave the agent
	// as it is. Compose reads the key as an extension, and does nothing
	// with it.
	AgentImage string `json:"x-fleet-agent-image,omitempty"`
	// NodeAddress is the node's public address, host:port. An agent that
	// cannot reach it answers for its name on its apps' networks, and
	// carries what they send there through its tunnel. Empty, the agent
	// does neither. An extension to Compose, as the image is.
	NodeAddress string `json:"x-fleet-node-address,omitempty"`
}

// Service is one container.
type Service struct {
	Image       string            `json:"image"`
	Command     []string          `json:"command,omitempty"`
	Environment map[string]string `json:"environment,omitempty"`
	Labels      map[string]string `json:"labels"`
	Restart     string            `json:"restart"`
	ShmSize     string            `json:"shm_size,omitempty"`
	Volumes     []string          `json:"volumes,omitempty"`
	Networks    []string          `json:"networks"`
	Deploy      *Deploy           `json:"deploy,omitempty"`
}

// Deploy carries the one thing a service may reserve: GPUs.
type Deploy struct {
	Resources Resources `json:"resources"`
}

// Resources are a service's reservations.
type Resources struct {
	Reservations Reservations `json:"reservations"`
}

// Reservations are the devices a service reserves.
type Reservations struct {
	Devices []Device `json:"devices"`
}

// Device is a GPU reservation. Count is a number or "all".
type Device struct {
	Driver       string   `json:"driver"`
	Count        any      `json:"count"`
	Capabilities []string `json:"capabilities"`
}

// Route is where the agent sends a deployment's requests.
type Route struct {
	Service, Network string
	Port             int
}

var (
	pinnedImage = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/-]*@sha256:[0-9a-f]{64}$`)
	// agentImage is an image reference by tag or digest: one word that
	// begins with a letter or digit, so that it is never read as a flag.
	agentImage = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/@-]{0,254}$`)
	identifier = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	// nodeHost is a DNS name: one word of at most 253 characters that
	// begins with a letter or digit, so that an agent never passes Docker a
	// flag in its place. An IP address is no name to answer for: it has no
	// letter, and is refused.
	nodeHost = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,252}$`)
	letter   = regexp.MustCompile(`[a-z]`)
	shmSize  = regexp.MustCompile(`^[0-9]+(b|k|m|g|kb|mb|gb)?$`)
)

// literal makes s safe from Compose's variable interpolation.
func literal(s string) string { return strings.ReplaceAll(s, "$", "$$") }

func literals(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = literal(s)
	}
	return out
}

// Generate returns the Compose file for spec. The same spec always gives the
// same bytes, so a file changes only when what the server runs does.
func Generate(spec Spec) ([]byte, error) {
	file := File{Name: Project, Services: map[string]Service{}, AgentImage: spec.AgentImage, NodeAddress: spec.NodeAddress}
	if _, _, err := SplitNodeAddress(spec.NodeAddress); spec.NodeAddress != "" && err != nil {
		return nil, fmt.Errorf("desired state: %w", err)
	}
	if spec.AgentImage != "" && !agentImage.MatchString(spec.AgentImage) {
		return nil, fmt.Errorf("desired state: %q is not an image for the agent", spec.AgentImage)
	}
	for _, app := range spec.Apps {
		if !identifier.MatchString(app.Deployment) || !identifier.MatchString(app.CacheID) {
			return nil, fmt.Errorf("desired state: %q and %q must be lower-case identifiers", app.Deployment, app.CacheID)
		}
		if app.Port < 1 || app.Port > 65535 {
			return nil, fmt.Errorf("desired state: %s's port %d must be from 1 to 65535", app.Deployment, app.Port)
		}
		name, network := "app-"+app.Deployment, "net-"+app.Deployment
		if _, taken := file.Services[name]; taken {
			return nil, fmt.Errorf("desired state: two apps share the deployment %q", app.Deployment)
		}
		if file.Networks == nil {
			file.Networks = map[string]struct{}{}
		}
		file.Networks[network] = struct{}{}
		service := Service{
			Image:    app.Image,
			Command:  literals(app.Command),
			Labels:   map[string]string{DeploymentLabel: app.Deployment, PortLabel: strconv.Itoa(app.Port)},
			Restart:  "unless-stopped",
			ShmSize:  app.ShmSize,
			Networks: []string{network},
		}
		if len(app.Env) > 0 {
			service.Environment = map[string]string{}
			for k, v := range app.Env {
				service.Environment[k] = literal(v)
			}
		}
		if app.CachePath != "" {
			volume := "cache-" + app.CacheID
			if file.Volumes == nil {
				file.Volumes = map[string]struct{}{}
			}
			file.Volumes[volume] = struct{}{}
			service.Volumes = []string{volume + ":" + app.CachePath}
		}
		if !app.NoGPU {
			var count any = "all"
			if app.GPUs > 0 {
				count = app.GPUs
			}
			service.Deploy = &Deploy{Resources{Reservations{[]Device{{Driver: "nvidia", Count: count, Capabilities: []string{"gpu"}}}}}}
		}
		file.Services[name] = service
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return nil, err
	}
	if _, err := Parse(data); err != nil {
		return nil, fmt.Errorf("desired state: the generated file would be refused by agents: %w", err)
	}
	return data, nil
}

// Routes are where each deployment's requests go, by deployment.
func (f *File) Routes() map[string]Route {
	out := map[string]Route{}
	for name, s := range f.Services {
		port, _ := strconv.Atoi(s.Labels[PortLabel]) // Parse checked it
		out[s.Labels[DeploymentLabel]] = Route{Service: name, Network: s.Networks[0], Port: port}
	}
	return out
}

// SplitNodeAddress reads the node's public address, host:port, as fleet
// control signs it and an agent accepts it: a DNS name, and a port from 1 to
// 65535.
func SplitNodeAddress(address string) (host string, port int, err error) {
	host, digits, found := strings.Cut(address, ":")
	port, convErr := strconv.Atoi(digits)
	if !found || !nodeHost.MatchString(host) || !letter.MatchString(host) || convErr != nil || port < 1 || port > 65535 || strconv.Itoa(port) != digits {
		return "", 0, fmt.Errorf("%q is not the node's address: want a name and a port, such as node.example.com:443", address)
	}
	return host, port, nil
}
