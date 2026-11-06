// Package types holds the fleet agent's values: the apps it serves for its
// relay.
package types

import (
	"fmt"
	"net/url"
	"regexp"
)

var routeID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// App is a deployment's app on this server, as the agent reaches it.
type App struct {
	Deployment string `json:"deployment"` // the relay's deployment id
	URL        string `json:"url"`        // the app's local address
}

// Validate reports the first way a cannot be served.
func (a App) Validate() error {
	if !routeID.MatchString(a.Deployment) {
		return fmt.Errorf("deployment %q must be lower-case letters, digits, '-' or '_'", a.Deployment)
	}
	u, err := url.Parse(a.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("app %s has url %q; give an absolute http or https URL", a.Deployment, a.URL)
	}
	return nil
}
