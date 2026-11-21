package types

import "strings"

// AgentSetup is how a server's owner starts the fleet agent: the image to
// run, and the relay addresses it dials. Fleet control's config names it.
type AgentSetup struct {
	Image     string // such as registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0
	RelayURL  string // the relay's tunnel endpoint, ws:// or wss://
	RelayQUIC string // the relay's QUIC address, host:port; empty when it takes none
	// RelayCA is the certificates the agent trusts the relay's QUIC by, each
	// base64 DER, separated by commas; empty for the system's roots.
	RelayCA string
}

// AgentLogins is the folder on a server where the agent finds its registry
// logins, a Docker client's config.json: what it pulls apps' images with. The
// server's owner writes it; nothing of it leaves the server. A folder of its
// own, and not root's ~/.docker, since a login kept by a credential helper the
// agent's image has not would stop every pull, public images' too.
const AgentLogins = "/etc/fleet-agent/docker"

// AgentCommand is the one command that starts the fleet agent on a server:
// the image, run as root with the Docker socket, so it can run the server's
// apps, a volume for the desired state it keeps, and the server's registry
// logins, read-only (AgentLogins), which Docker makes empty if there are
// none; its credential, the
// relay's addresses, the certificates to trust its QUIC by when it names any,
// and the operator's public key in its environment. Every part is checked
// where it enters, so none needs quoting. Without an image there is no
// command.
func AgentCommand(s AgentSetup, serverID, credential, operatorKey string) string {
	if s.Image == "" {
		return ""
	}
	parts := []string{"docker run -d --name fleet-agent --restart unless-stopped --user 0",
		"-v /var/run/docker.sock:/var/run/docker.sock -v fleet-agent:/var/lib/fleet-agent -v " + AgentLogins + ":/root/.docker:ro",
		"-e FLEET_SERVER_ID=" + serverID, "-e FLEET_CREDENTIAL=" + credential, "-e FLEET_RELAY_URL=" + s.RelayURL}
	if s.RelayQUIC != "" {
		parts = append(parts, "-e FLEET_RELAY_QUIC="+s.RelayQUIC)
	}
	if s.RelayCA != "" {
		parts = append(parts, "-e FLEET_RELAY_CA="+s.RelayCA)
	}
	parts = append(parts, "-e FLEET_OPERATOR_KEY="+operatorKey, s.Image)
	return strings.Join(parts, " ")
}
