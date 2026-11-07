package config_test

import (
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/config"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/types"
)

func TestReadsTheSettingsFirstValues(t *testing.T) {
	for section, want := range map[string]types.Settings{
		``:   {Commission: "0.15", BatchesNeedApproval: true},
		`{}`: {Commission: "0.15", BatchesNeedApproval: true},
		`{"commission":"0.2","batches_need_approval":false}`: {Commission: "0.2", BatchesNeedApproval: false},
	} {
		got, err := config.Parse([]byte(section))
		if err != nil || got != want {
			t.Errorf("%s: got %+v, %v; want %+v", section, got, err, want)
		}
	}
	for name, section := range map[string]string{
		"a commission of 100%": `{"commission":"1"}`,
		"a percentage":         `{"commission":"15"}`,
		"an unknown field":     `{"comission":"0.2"}`,
	} {
		if _, err := config.Parse([]byte(section)); err == nil {
			t.Errorf("%s: took it", name)
		}
	}
}
