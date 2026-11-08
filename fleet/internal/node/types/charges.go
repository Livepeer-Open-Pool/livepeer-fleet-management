package types

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// The node's charges, as its metrics name them
// (docs/references/livepeer-node/metrics.md): the seconds of live work and
// the fixed-price requests it charged, each labelled with the app's id and
// its runner's.
const (
	billedSeconds = "livepeer_payment_billed_seconds_total"
	fixedCharges  = "livepeer_payment_fixed_charges_total"
)

// AppCharges is what the node charged for one app since it started.
type AppCharges struct {
	BilledSeconds float64 // seconds of live work
	FixedCharges  float64 // fixed-price requests
}

// Charges is what the node charged, by app id.
type Charges map[string]AppCharges

// ParseCharges reads what the node charged for runnerID's apps from its
// metrics, in Prometheus's text format. Apps it has charged nothing for are
// absent; a charge it cannot read is an error.
func ParseCharges(r io.Reader, runnerID string) (Charges, error) {
	out := Charges{}
	scan := bufio.NewScanner(r)
	scan.Buffer(make([]byte, 64<<10), 1<<20)
	for n := 1; scan.Scan(); n++ {
		line := scan.Text()
		name, rest, ok := strings.Cut(line, "{")
		if !ok || (name != billedSeconds && name != fixedCharges) {
			continue
		}
		labels, value, err := sample(rest)
		if err != nil {
			return nil, fmt.Errorf("the node's metrics, line %d: %w", n, err)
		}
		if labels["runner_id"] != runnerID || labels["app_id"] == "" {
			continue
		}
		c := out[labels["app_id"]]
		if name == billedSeconds {
			c.BilledSeconds += value
		} else {
			c.FixedCharges += value
		}
		out[labels["app_id"]] = c
	}
	if err := scan.Err(); err != nil {
		return nil, fmt.Errorf("the node's metrics: %w", err)
	}
	return out, nil
}

// sample reads what follows a metric's name and its "{": its labels, then its
// value, which a counter never has below zero, and perhaps a timestamp.
func sample(s string) (map[string]string, float64, error) {
	labels := map[string]string{}
	for {
		s = strings.TrimLeft(s, " ,")
		if strings.HasPrefix(s, "}") {
			s = s[1:]
			break
		}
		key, rest, ok := strings.Cut(s, `="`)
		if !ok {
			return nil, 0, fmt.Errorf("labels that do not close")
		}
		var value strings.Builder
		closed := false
		for i := 0; i < len(rest); i++ {
			switch c := rest[i]; {
			case c == '\\' && i+1 < len(rest):
				i++
				if rest[i] == 'n' {
					value.WriteByte('\n')
				} else {
					value.WriteByte(rest[i])
				}
			case c == '"':
				labels[strings.TrimSpace(key)], s, closed = value.String(), rest[i+1:], true
			default:
				value.WriteByte(c)
			}
			if closed {
				break
			}
		}
		if !closed {
			return nil, 0, fmt.Errorf("label %s does not close", key)
		}
	}
	fields := strings.Fields(s)
	if len(fields) == 0 || len(fields) > 2 {
		return nil, 0, fmt.Errorf("want a value after the labels")
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, 0, fmt.Errorf("a counter's value %q is not a count", fields[0])
	}
	return labels, value, nil
}
