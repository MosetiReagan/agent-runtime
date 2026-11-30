package controlplane

import (
	"encoding/json"

	"github.com/MosetiReagan/runstead/pkg/api"
)

type Job struct {
	ID        string            `json:"id"`
	Lease     string            `json:"lease"`
	Action    string            `json:"action"`
	MachineID string            `json:"machine_id"`
	Tenant    string            `json:"tenant"`
	Request   api.CreateRequest `json:"request"`
	BackupID  string            `json:"backup_id,omitempty"`
	DiskGB    int               `json:"disk_gb,omitempty"`
}

type JobResult struct {
	Lease             string    `json:"lease"`
	State             api.State `json:"state"`
	Generation        uint64    `json:"generation"`
	DiskConfirmedGB   int       `json:"disk_confirmed_gb,omitempty"`
	DiskResizePending bool      `json:"disk_resize_pending"`
}

type Observation struct {
	MachineID           string    `json:"machine_id"`
	Generation          uint64    `json:"generation"`
	State               api.State `json:"state"`
	RuntimeMilliseconds int64     `json:"runtime_milliseconds"`
	DiskConfirmedGB     int       `json:"disk_confirmed_gb,omitempty"`
	DiskResizePending   bool      `json:"disk_resize_pending"`
}

type placement struct {
	Result  string          `json:"result"`
	Machine json.RawMessage `json:"machine"`
}
