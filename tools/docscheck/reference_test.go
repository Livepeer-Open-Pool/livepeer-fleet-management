package docscheck_test

import (
	"slices"
	"strings"
	"testing"
)

// withCode is validTree with a service that logs and a binary that is
// configured, and the two references that say so.
func withCode() map[string]string {
	f := validTree()
	f["fleet/internal/relay/service/sync.go"] = "package service\n\nfunc run() {\n" +
		"\tlog.Info(\"got the catalog\", \"event\", \"catalog\", \"revision\", 1)\n" +
		"\tlog.Warn(\"could not get the catalog\", \"event\", \"catalog_failed\", \"error\", err)\n" +
		"\tlog.Error(\"could not keep usage\",\n\t\t\"event\", \"usage_unkept\")\n" +
		"\tlog.Info(\"a rollout moved\", \"event\", \"rollout_\"+action)\n}\n"
	f["fleet/internal/relay/service/sync_test.go"] = "package service\n\nfunc t() { log.Warn(\"x\", \"event\", \"only_in_a_test\") }\n"
	f["fleet/internal/relay/config/config.go"] = "package config\n\ntype Config struct {\n" +
		"\tListen string `json:\"listen\"`\n\tSecret string `json:\"-\"`\n}\n\nvar _ = or(\"FLEET_RELAY_URL\", \"\")\n"
	f["docs/EVENTS.md"] = "# Events\n\n| Event | From | Means |\n| --- | --- | --- |\n" +
		"| `catalog_failed` | relay | It could not get the catalog. |\n| `usage_unkept` | relay | It could not keep usage. |\n"
	f["deploy/CONFIG.md"] = "# Settings\n\n| Setting | Says |\n| --- | --- |\n| `listen` | Where it listens. |\n| `FLEET_RELAY_URL` | The relay. |\n"
	return f
}

func TestTheReferencesMatchTheCode(t *testing.T) {
	if problems := check(t, withCode()); len(problems) != 0 {
		t.Fatalf("want no problems, got:\n%s", strings.Join(problems, "\n"))
	}
}

func TestAReferenceThatPartsFromTheCodeIsReported(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(f map[string]string)
		want   string
	}{
		{"a warning no row names", func(f map[string]string) {
			f["fleet/internal/relay/service/sync.go"] += "\nfunc more() { log.Warn(\"no heartbeat\", \"event\", \"heartbeat_failed\") }\n"
		}, "docs/EVENTS.md:1: events: fleet/internal/relay/service/sync.go logs `heartbeat_failed` as a warning or an error, and docs/EVENTS.md has no row for it"},
		{"a row for an event nothing logs", func(f map[string]string) {
			f["docs/EVENTS.md"] += "| `catalog_lost` | relay | Gone. |\n"
		}, "docs/EVENTS.md:7: events: no code logs `catalog_lost`"},
		{"no events doc at all", func(f map[string]string) { delete(f, "docs/EVENTS.md") },
			"docs/EVENTS.md:1: events: fleet/internal/relay/service/sync.go logs `catalog_failed` as a warning or an error, and docs/EVENTS.md has no row for it"},
		{"a setting no row names", func(f map[string]string) {
			f["fleet/internal/relay/config/config.go"] += "\ntype more struct {\n\tNodeURL string `json:\"node_url\"`\n}\n"
		}, "deploy/CONFIG.md:1: config: fleet/internal/relay/config/config.go reads `node_url`, and deploy/CONFIG.md has no row for it"},
		{"an environment variable no row names", func(f map[string]string) {
			f["fleet/internal/relay/config/config.go"] += "\nvar _ = or(\"FLEET_STATE_DIR\", \"\")\n"
		}, "deploy/CONFIG.md:1: config: fleet/internal/relay/config/config.go reads `FLEET_STATE_DIR`, and deploy/CONFIG.md has no row for it"},
		{"a row for a setting nothing reads", func(f map[string]string) {
			f["deploy/CONFIG.md"] += "| `listen_also` | Nothing. |\n"
		}, "deploy/CONFIG.md:7: config: no config reads `listen_also`"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := withCode()
			c.change(f)
			problems := check(t, f)
			if !slices.ContainsFunc(problems, func(p string) bool { return strings.HasPrefix(p, c.want) }) {
				t.Fatalf("want a problem starting %q, got:\n%s", c.want, strings.Join(problems, "\n"))
			}
		})
	}
}

// What is logged for information, what a test logs, and an event whose name
// is put together as it is logged, need no row; and a row may name one of a
// family of events made that way.
func TestOnlyWarningsAndErrorsNeedARow(t *testing.T) {
	f := withCode()
	f["docs/EVENTS.md"] += "| `rollout_failed` | control | A pass failed. |\n"
	if problems := check(t, f); len(problems) != 0 {
		t.Fatalf("want no problems, got:\n%s", strings.Join(problems, "\n"))
	}
}
