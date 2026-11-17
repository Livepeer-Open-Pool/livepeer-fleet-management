package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// catalogTimeout bounds one request for the catalog, which fleet control may
// hold for up to 30 s waiting for a change.
const catalogTimeout = 45 * time.Second

// Control is how a relay asks fleet control what it serves.
type Control struct {
	base  *url.URL
	token string
	http  *http.Client
}

// NewControl returns a client for fleet control at baseURL, presenting the
// relays' token.
func NewControl(baseURL, token string, client *http.Client) (*Control, error) {
	base, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, fmt.Errorf("fleet control's URL %q must be an absolute http or https URL", baseURL)
	}
	return &Control{base: base, token: token, http: client}, nil
}

// Catalog asks for the relay's catalog. Asked after a revision (after >= 0),
// fleet control answers once its state is past it, or after about 30 s with
// the same revision. The answer is held to its contract, and then to the
// relay's own rules, before it is used.
func (c *Control) Catalog(ctx context.Context, after int64) (types.Catalog, error) {
	ctx, cancel := context.WithTimeout(ctx, catalogTimeout)
	defer cancel()
	target := c.base.String() + "/v1/relay/config"
	if after >= 0 {
		target += "?after=" + strconv.FormatInt(after, 10)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return types.Catalog{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return types.Catalog{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return types.Catalog{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return types.Catalog{}, refusal(resp.StatusCode, data)
	}
	return parseCatalog(data)
}

// parseCatalog reads a RelayConfig and holds it to the relay's rules.
func parseCatalog(data []byte) (types.Catalog, error) {
	var cfg contracts.RelayConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return types.Catalog{}, fmt.Errorf("fleet control's catalog: %w", err)
	}
	cat := types.Catalog{Revision: cfg.Revision}
	for _, d := range cfg.Deployments {
		dep := types.Deployment{ID: d.ID, Capability: d.Capability, Mode: d.Mode, Capacity: int(d.Capacity),
			PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit, EventsPath: d.EventsPath, Metadata: d.Envelope}
		if err := dep.Validate(); err != nil {
			return types.Catalog{}, fmt.Errorf("fleet control's catalog: %w", err)
		}
		cat.Deployments = append(cat.Deployments, dep)
	}
	if err := attachTests(&cat, cfg.Tests); err != nil {
		return types.Catalog{}, fmt.Errorf("fleet control's catalog: %w", err)
	}
	for _, s := range cfg.Servers {
		d := s.DesiredState
		var capacities map[string]int // none: each instance takes its deployment's
		for _, c := range s.Capacities {
			if capacities == nil {
				capacities = map[string]int{}
			}
			capacities[c.DeploymentID] = int(c.Capacity)
		}
		srv := types.Server{ID: s.ID, OwnerID: s.OwnerID, CredentialSHA256: s.CredentialSHA256, Deployments: s.Deployments, InRotation: s.InRotation,
			Capacities: capacities, DesiredState: desired.Signed{ServerID: d.ServerID, IssuedAt: d.IssuedAt, Generation: d.Generation,
				Compose: d.Compose, Signature: d.Signature}}
		if err := srv.Validate(); err != nil {
			return types.Catalog{}, fmt.Errorf("fleet control's catalog: %w", err)
		}
		cat.Servers = append(cat.Servers, srv)
	}
	return cat, nil
}

// attachTests gives each deployment its test, held to the relay's rules: one
// test at most, of a deployment the catalog has.
func attachTests(cat *types.Catalog, tests []contracts.RelayTest) error {
	index := make(map[string]int, len(cat.Deployments))
	for i, d := range cat.Deployments {
		index[d.ID] = i
	}
	for _, rt := range tests {
		i, ok := index[rt.DeploymentID]
		if !ok {
			return fmt.Errorf("a test of deployment %s, which the catalog does not have", rt.DeploymentID)
		}
		if cat.Deployments[i].Test.Defined() {
			return fmt.Errorf("two tests of deployment %s", rt.DeploymentID)
		}
		test, err := apptest.FromContract(rt.Test).Normalize()
		if err != nil {
			return fmt.Errorf("deployment %s: %w", rt.DeploymentID, err)
		}
		cat.Deployments[i].Test = test
	}
	return nil
}

// CatalogCache keeps the last catalog in the relay's state directory, so a
// relay that restarts while fleet control is down serves what it served.
type CatalogCache struct{ path string }

// NewCatalogCache keeps the catalog in dir.
func NewCatalogCache(dir string) *CatalogCache {
	return &CatalogCache{path: filepath.Join(dir, "catalog.json")}
}

// Save keeps cat, replacing the last one in a single rename.
func (c *CatalogCache) Save(cat types.Catalog) error {
	out := contracts.RelayConfig{Revision: cat.Revision, Deployments: []contracts.RelayDeployment{},
		Tests: []contracts.RelayTest{}, Servers: []contracts.RelayServer{}}
	for _, d := range cat.Deployments {
		out.Deployments = append(out.Deployments, contracts.RelayDeployment{ID: d.ID, Capability: d.Capability, Mode: d.Mode,
			Capacity: int64(d.Capacity), PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit, EventsPath: d.EventsPath, Envelope: d.Metadata})
		if d.Test.Defined() {
			out.Tests = append(out.Tests, contracts.RelayTest{DeploymentID: d.ID, Test: d.Test.Contract()})
		}
	}
	for _, s := range cat.Servers {
		d := s.DesiredState
		capacities := []contracts.RelayCapacity{}
		for _, deployment := range s.Deployments {
			if c := s.Capacities[deployment]; c > 0 {
				capacities = append(capacities, contracts.RelayCapacity{DeploymentID: deployment, Capacity: int64(c)})
			}
		}
		out.Servers = append(out.Servers, contracts.RelayServer{ID: s.ID, OwnerID: s.Owner(), CredentialSHA256: s.CredentialSHA256,
			Deployments: orEmpty(s.Deployments), InRotation: orEmpty(s.InRotation), Capacities: capacities, DesiredState: contracts.DesiredState{
				ServerID: d.ServerID, IssuedAt: d.IssuedAt, Generation: d.Generation, Compose: d.Compose, Signature: d.Signature}})
	}
	data, err := json.Marshal(out)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(c.path), "catalog.*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), c.path)
}

func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// Load returns the last catalog kept, if there is one.
func (c *CatalogCache) Load() (types.Catalog, bool, error) {
	data, err := os.ReadFile(c.path)
	if errors.Is(err, os.ErrNotExist) {
		return types.Catalog{}, false, nil
	}
	if err != nil {
		return types.Catalog{}, false, err
	}
	cat, err := parseCatalog(data)
	return cat, err == nil, err
}

// TestFile fetches a file a deployment's test uploads: what to call it, its
// type, and what is in it.
func (c *Control) TestFile(ctx context.Context, id string) (types.TestFile, error) {
	target := c.base.JoinPath("/v1/relay/test-files", id).String()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return types.TestFile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return types.TestFile{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 6<<20))
	if err != nil {
		return types.TestFile{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return types.TestFile{}, refusal(resp.StatusCode, data)
	}
	_, params, _ := mime.ParseMediaType(resp.Header.Get("Content-Disposition"))
	return types.TestFile{Name: params["filename"], ContentType: resp.Header.Get("Content-Type"), Data: data}, nil
}
