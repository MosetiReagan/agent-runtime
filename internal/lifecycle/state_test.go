package lifecycle

import (
	"testing"

	"github.com/MosetiReagan/runstead/pkg/api"
)

func TestTerminalAndReadinessTransitions(t *testing.T) {
	for _, pair := range [][2]api.State{{api.Creating, api.Starting}, {api.Starting, api.Running},
		{api.Running, api.Recovering}, {api.Stopping, api.Stopped}, {api.Destroying, api.Destroyed}} {
		if err := Validate(pair[0], pair[1]); err != nil {
			t.Error(err)
		}
	}
	for _, pair := range [][2]api.State{{api.Creating, api.Running}, {api.Destroyed, api.Starting},
		{api.Running, api.Stopped}, {"UNKNOWN", api.Running}} {
		if err := Validate(pair[0], pair[1]); err == nil {
			t.Errorf("invalid transition accepted %s -> %s", pair[0], pair[1])
		}
	}
}
