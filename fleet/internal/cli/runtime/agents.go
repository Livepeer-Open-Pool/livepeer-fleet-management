package runtime

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// agents lists each server's fleet agent: the image it runs, and where it
// is on the way to the one fleet control wants.
func (c *command) agents(args []string) error {
	if err := want(args, 0, "agents"); err != nil {
		return err
	}
	var list contracts.AgentList
	if err := c.call(http.MethodGet, "/v1/agents", nil, &list); err != nil {
		return err
	}
	return c.show(list, func(w io.Writer) {
		if list.Wanted == "" {
			fmt.Fprintln(w, "wanted: none; fleet control's config names no agent image")
		} else {
			fmt.Fprintf(w, "wanted: %s\n", list.Wanted)
		}
		rows := [][]string{}
		for _, a := range list.Agents {
			image := a.Image
			if image == "" {
				image = "-"
			}
			rows = append(rows, []string{a.ServerID, image, strings.ReplaceAll(a.State, "_", " ")})
		}
		table(w, []string{"SERVER", "IMAGE", "STATE"}, rows)
	})
}
