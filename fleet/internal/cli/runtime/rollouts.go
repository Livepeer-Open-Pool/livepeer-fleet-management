package runtime

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// rollouts lists each deployment with how many of its instances run its
// current spec and are back in rotation, and where each of the others is.
func (c *command) rollouts(args []string) error {
	if err := want(args, 0, "rollouts"); err != nil {
		return err
	}
	var list contracts.RolloutList
	if err := c.call(http.MethodGet, "/v1/rollouts", nil, &list); err != nil {
		return err
	}
	return c.show(list, func(w io.Writer) {
		rows := [][]string{}
		for _, r := range list.Rollouts {
			if len(r.Instances) == 0 {
				rows = append(rows, []string{r.DeploymentID, "no instances", ""})
				continue
			}
			done, rest := 0, []string{}
			for _, in := range r.Instances {
				if in.State == "done" {
					done++
					continue
				}
				rest = append(rest, RolloutPlace(in))
			}
			rows = append(rows, []string{r.DeploymentID, fmt.Sprintf("%d of %d", done, len(r.Instances)), strings.Join(rest, "; ")})
		}
		table(w, []string{"DEPLOYMENT", "DONE", "THE REST"}, rows)
	})
}

// RolloutPlace words where a rollout has an instance that is not done.
func RolloutPlace(in contracts.RolloutInstance) string {
	minutes := in.MovingMs / 60_000
	switch in.State {
	case "draining":
		sessions := "sessions"
		if in.Sessions == 1 {
			sessions = "session"
		}
		return fmt.Sprintf("%s finishing %d %s (%dm)", in.ServerID, in.Sessions, sessions, minutes)
	case "testing":
		return fmt.Sprintf("%s waiting for its test (%dm)", in.ServerID, minutes)
	case "not_in_rotation":
		return fmt.Sprintf("%s not in rotation (%s)", in.ServerID, in.Rotation)
	}
	return in.ServerID + " " + in.State
}
