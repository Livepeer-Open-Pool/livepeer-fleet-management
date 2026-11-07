// Package config reads the "settings" section of the pool service's config:
// the first values of the settings the operator then changes through the
// API. Once the pool's database holds settings, these are not read again.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/types"
)

// Parse reads the section, which may be absent: the commission is then
// 0.15 and batches need approval. Unknown fields are refused.
func Parse(section []byte) (types.Settings, error) {
	raw := struct {
		Commission          string `json:"commission"`
		BatchesNeedApproval *bool  `json:"batches_need_approval"`
	}{Commission: "0.15"}
	if len(bytes.TrimSpace(section)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(section))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&raw); err != nil {
			return types.Settings{}, fmt.Errorf("pool config: settings: %w", err)
		}
	}
	s := types.Settings{Commission: raw.Commission, BatchesNeedApproval: raw.BatchesNeedApproval == nil || *raw.BatchesNeedApproval}
	if err := types.Check(s); err != nil {
		return types.Settings{}, fmt.Errorf("pool config: settings: %w", err)
	}
	return s, nil
}
