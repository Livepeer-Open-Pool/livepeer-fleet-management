package runtime

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/service"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// DesiredStatePath is where, over the tunnel, the relay hands the agent its
// desired state.
const DesiredStatePath = "/fleet/desired-state"

// AgentImageHeader is where the agent's answer says what image it runs, for
// its relay to report to fleet control.
const AgentImageHeader = "Fleet-Agent-Image"

// DesiredState takes the desired state the relay hands the agent: 204 when
// the agent runs it, 409 when it is older than the one it runs, and 400 when
// it is refused, saying why. Whatever it answers, it says what image the
// agent runs, when the agent knows: image is empty for one not run from an
// image.
func DesiredState(keeper *service.Keeper, image string, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT "+DesiredStatePath, func(w http.ResponseWriter, r *http.Request) {
		if image != "" {
			w.Header().Set(AgentImageHeader, image)
		}
		var body contracts.DesiredState
		data, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err == nil {
			err = json.Unmarshal(data, &body)
		}
		if err != nil {
			fail(w, http.StatusBadRequest, "not a desired state: "+err.Error())
			return
		}
		err = keeper.Accept(desired.Signed{ServerID: body.ServerID, IssuedAt: body.IssuedAt, Generation: body.Generation,
			Compose: body.Compose, Signature: body.Signature})
		switch {
		case errors.Is(err, service.ErrOlder):
			fail(w, http.StatusConflict, err.Error())
		case errors.Is(err, service.ErrRefused):
			log.Warn("refused a desired state", "event", "desired_state_refused", "generation", body.Generation, "error", err)
			fail(w, http.StatusBadRequest, err.Error())
		case err != nil:
			log.Error("could not keep a desired state", "event", "desired_state_unkept", "error", err)
			fail(w, http.StatusInternalServerError, "the agent could not keep the state")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	return mux
}
