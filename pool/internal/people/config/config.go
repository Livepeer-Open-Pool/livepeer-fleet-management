// Package config reads the "people" section of the pool service's config:
// the region this pool serves, which every application's signed text names,
// and the admin site, which mail to the operator links to.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Config is the region and the sites the pool's people part names.
type Config struct {
	Region     string // the region's id, such as us-east
	RegionName string // its name, for people to read, such as US East
	AdminSite  string // the admin site's address, without a trailing slash
}

var region = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// Parse reads the section. Unknown fields are refused.
func Parse(section []byte) (Config, error) {
	var raw struct {
		Region     string `json:"region"`
		RegionName string `json:"region_name"`
		AdminSite  string `json:"admin_site"`
	}
	if len(bytes.TrimSpace(section)) == 0 {
		return Config{}, errors.New("pool config: people is missing")
	}
	dec := json.NewDecoder(bytes.NewReader(section))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("pool config: people: %w", err)
	}
	if !region.MatchString(raw.Region) {
		return Config{}, errors.New("pool config: people: region must be the region's id, such as us-east")
	}
	name := strings.TrimSpace(raw.RegionName)
	if n := utf8.RuneCountInString(name); n < 1 || n > 40 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return Config{}, errors.New("pool config: people: region_name must be the region's name, such as US East")
	}
	site, err := url.Parse(raw.AdminSite)
	if err != nil || (site.Scheme != "https" && site.Scheme != "http") || site.Host == "" || site.RawQuery != "" || site.Fragment != "" {
		return Config{}, errors.New("pool config: people: admin_site must be the admin site's address, such as https://admin.open-pool.com")
	}
	return Config{Region: raw.Region, RegionName: name, AdminSite: strings.TrimRight(raw.AdminSite, "/")}, nil
}
