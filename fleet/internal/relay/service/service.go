// Package service is what a relay does: register its deployments with the node
// and follow the sessions the node opens on them.
package service

import (
	"context"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
)

// Node is what a relay needs from livepeer/node.
type Node interface {
	Heartbeat(ctx context.Context, credential string, req nodetypes.HeartbeatRequest) (nodetypes.HeartbeatResponse, error)
	Subscribe(ctx context.Context, channelURL string, handle func(nodetypes.SessionEvent)) error
	Unregister(ctx context.Context, runnerID, credential string) error
	StopSession(ctx context.Context, appID, sessionID, token string) error
}

// Credentials keeps the runner credential the node issued, so a restarted
// relay re-attaches to its registration.
type Credentials interface {
	Load() (string, error)
	Save(secret string) error // an empty secret forgets the saved one
}
