package types

import "strings"

// AgentSetup is how a server's owner starts the fleet agent: the image to
// run, and the relay addresses it dials. Fleet control's config names it.
type AgentSetup struct {
	Image     string // such as ghcr.io/livepeer-open-pool/fleet-agent:v0.1.0
	RelayURL  string // the relay's tunnel endpoint, ws:// or wss://
	RelayQUIC string // the relay's QUIC address, host:port; empty when it takes none
}

// AgentCommand is the one command that starts the fleet agent on a server:
// the image, run as root with the Docker socket, so it can run the server's
// apps, and a volume for the desired state it keeps; its credential, the
// relay's addresses and the operator's public key in its environment. Every
// part is checked where it enters, so none needs quoting. Without an image
// there is no command.
func AgentCommand(s AgentSetup, serverID, credential, operatorKey string) string {
	if s.Image == "" {
		return ""
	}
	parts := []string{"docker run -d --name fleet-agent --restart unless-stopped --user 0",
		"-v /var/run/docker.sock:/var/run/docker.sock -v fleet-agent:/var/lib/fleet-agent",
		"-e FLEET_SERVER_ID=" + serverID, "-e FLEET_CREDENTIAL=" + credential, "-e FLEET_RELAY_URL=" + s.RelayURL}
	if s.RelayQUIC != "" {
		parts = append(parts, "-e FLEET_RELAY_QUIC="+s.RelayQUIC)
	}
	parts = append(parts, "-e FLEET_OPERATOR_KEY="+operatorKey, s.Image)
	return strings.Join(parts, " ")
}
