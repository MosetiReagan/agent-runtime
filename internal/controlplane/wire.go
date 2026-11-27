package controlplane

import (
	"encoding/json"

	"example.org/agent-runtime/pkg/api"
)

type Job struct {
	ID        string            `json:"id"`
	Lease     string            `json:"lease"`
	Action    string            `json:"action"`
	MachineID string            `json:"machine_id"`
	Tenant    string            `json:"tenant"`
	Request   api.CreateRequest `json:"request"`
}

type JobResult struct {
	Lease      string    `json:"lease"`
	State      api.State `json:"state"`
	Generation uint64    `json:"generation"`
}

type placement struct {
	Result  string          `json:"result"`
	Machine json.RawMessage `json:"machine"`
}
