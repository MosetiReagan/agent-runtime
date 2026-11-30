package controlplane

import (
	"context"
	"encoding/json"
	"math"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
)

func validObservations(observations []Observation) bool {
	if len(observations) < 1 || len(observations) > 64 {
		return false
	}
	for _, entry := range observations {
		if !security.ID(entry.MachineID) || entry.Generation == 0 || entry.Generation > math.MaxInt64 ||
			entry.RuntimeMilliseconds < 0 || entry.RuntimeMilliseconds > math.MaxInt64/(128*1024) || entry.DiskConfirmedGB < 0 || entry.DiskConfirmedGB > 1024 {
			return false
		}
		switch entry.State {
		case api.Running, api.Stopped, api.Failed, api.Destroyed:
		default:
			return false
		}
	}
	return true
}

func (p Postgres) Observe(ctx context.Context, node, digest string, entries []Observation) (bool, error) {
	data, err := json.Marshal(entries)
	if err != nil {
		return false, err
	}
	result, err := p.Query(ctx, `SELECT to_json(hosted_observe(@node, @digest, @observations::jsonb));`,
		map[string]string{"node": node, "digest": digest, "observations": string(data)})
	return string(result) == "true", err
}
