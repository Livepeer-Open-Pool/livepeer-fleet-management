package config_test

import (
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/config"
)

func TestReadsThePeopleSection(t *testing.T) {
	cfg, err := config.Parse([]byte(`{"region":"us-east","region_name":"US East","admin_site":"https://admin.open-pool.com/"}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := (config.Config{Region: "us-east", RegionName: "US East", AdminSite: "https://admin.open-pool.com"}); cfg != want {
		t.Fatalf("got  %+v\nwant %+v", cfg, want)
	}
}

func TestRefusesAPeopleSectionItCannotUse(t *testing.T) {
	for name, section := range map[string]string{
		"no section":                   ``,
		"no region":                    `{"region_name":"US East","admin_site":"https://admin.open-pool.com"}`,
		"a region with a space":        `{"region":"us east","region_name":"US East","admin_site":"https://admin.open-pool.com"}`,
		"no region name":               `{"region":"us-east","admin_site":"https://admin.open-pool.com"}`,
		"no admin site":                `{"region":"us-east","region_name":"US East"}`,
		"an admin site with no scheme": `{"region":"us-east","region_name":"US East","admin_site":"admin.open-pool.com"}`,
		"an admin site with a query":   `{"region":"us-east","region_name":"US East","admin_site":"https://admin.open-pool.com/?a=b"}`,
		"an unknown field":             `{"region":"us-east","region_name":"US East","admin_site":"https://admin.open-pool.com","regions":[]}`,
	} {
		if _, err := config.Parse([]byte(section)); err == nil {
			t.Errorf("%s: took it", name)
		}
	}
}
