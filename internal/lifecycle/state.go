package lifecycle

import (
	"fmt"
	"github.com/MosetiReagan/runstead/pkg/api"
)

var transitions = map[api.State][]api.State{
	api.Creating:   {api.Starting, api.Stopped, api.Failed, api.Destroying},
	api.Starting:   {api.Running, api.Stopping, api.Failed, api.Destroying},
	api.Running:    {api.Stopping, api.Failed, api.Recovering, api.Destroying},
	api.Stopping:   {api.Stopped, api.Failed, api.Destroying},
	api.Stopped:    {api.Starting, api.Destroying},
	api.Suspended:  {api.Starting, api.Failed, api.Destroying},
	api.Failed:     {api.Starting, api.Stopping, api.Recovering, api.Destroying},
	api.Recovering: {api.Running, api.Stopped, api.Failed, api.Destroying},
	api.Destroying: {api.Destroyed, api.Failed},
	api.Destroyed:  {},
}

func Validate(from, to api.State) error {
	for _, s := range transitions[from] {
		if s == to {
			return nil
		}
	}
	return fmt.Errorf("invalid transition %s -> %s", from, to)
}
