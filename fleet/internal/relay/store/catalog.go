package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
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
		var e contracts.Error
		if json.Unmarshal(data, &e) == nil {
			return types.Catalog{}, fmt.Errorf("fleet control refused (%d): %s", resp.StatusCode, e.Error)
		}
		return types.Catalog{}, fmt.Errorf("fleet control answered %d", resp.StatusCode)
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
			PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit, EventsPath: d.EventsPath}
		if err := dep.Validate(); err != nil {
			return types.Catalog{}, fmt.Errorf("fleet control's catalog: %w", err)
		}
		cat.Deployments = append(cat.Deployments, dep)
	}
	if err := attachTests(&cat, cfg.Tests); err != nil {
		return types.Catalog{}, fmt.Errorf("fleet control's catalog: %w", err)
	}
	for _, s := range cfg.Servers {
		srv := types.Server{ID: s.ID, CredentialSHA256: s.CredentialSHA256, Deployments: s.Deployments}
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
		test, err := fromTest(rt.Test).Normalize()
		if err != nil {
			return fmt.Errorf("deployment %s: %w", rt.DeploymentID, err)
		}
		cat.Deployments[i].Test = test
	}
	return nil
}

func fromTest(t contracts.DeploymentTest) apptest.Test {
	out := apptest.Test{Method: t.Method, Path: t.Path, BodyKind: t.BodyKind, Body: t.Body, ExpectStatus: int(t.ExpectStatus),
		ExpectContentType: t.ExpectContentType, ExpectContains: t.ExpectContains, ExpectMinBytes: t.ExpectMinBytes,
		TimeoutMs:    int(t.TimeoutMs),
		ExpectStream: apptest.StreamCheck{MinEvents: int(t.ExpectStream.MinEvents), LastContains: t.ExpectStream.LastContains}}
	for _, h := range t.Headers {
		out.Headers = append(out.Headers, apptest.Header{Name: h.Name, Value: h.Value})
	}
	for _, c := range t.ExpectJSON {
		out.ExpectJSON = append(out.ExpectJSON, apptest.ValueCheck{Path: c.Path, Is: c.Is, Value: c.Value})
	}
	return out
}

func toTest(t apptest.Test) contracts.DeploymentTest {
	out := contracts.DeploymentTest{Method: t.Method, Path: t.Path, Headers: make([]contracts.TestHeader, 0, len(t.Headers)),
		BodyKind: t.BodyKind, Body: t.Body, ExpectStatus: int64(t.ExpectStatus), ExpectContentType: t.ExpectContentType,
		ExpectContains: append([]string{}, t.ExpectContains...), ExpectJSON: make([]contracts.ValueCheck, 0, len(t.ExpectJSON)),
		ExpectMinBytes: t.ExpectMinBytes, TimeoutMs: int64(t.TimeoutMs),
		ExpectStream: contracts.StreamCheck{MinEvents: int64(t.ExpectStream.MinEvents), LastContains: t.ExpectStream.LastContains}}
	for _, h := range t.Headers {
		out.Headers = append(out.Headers, contracts.TestHeader{Name: h.Name, Value: h.Value})
	}
	for _, c := range t.ExpectJSON {
		out.ExpectJSON = append(out.ExpectJSON, contracts.ValueCheck{Path: c.Path, Is: c.Is, Value: c.Value})
	}
	return out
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
			Capacity: int64(d.Capacity), PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit, EventsPath: d.EventsPath})
		if d.Test.Defined() {
			out.Tests = append(out.Tests, contracts.RelayTest{DeploymentID: d.ID, Test: toTest(d.Test)})
		}
	}
	for _, s := range cat.Servers {
		deployments := s.Deployments
		if deployments == nil {
			deployments = []string{}
		}
		out.Servers = append(out.Servers, contracts.RelayServer{ID: s.ID, CredentialSHA256: s.CredentialSHA256, Deployments: deployments})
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
