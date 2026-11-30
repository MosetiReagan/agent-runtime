package api

import "time"

var Version = "0.1.0-dev.6"

type State string

const (
	Creating   State = "CREATING"
	Starting   State = "STARTING"
	Running    State = "RUNNING"
	Stopping   State = "STOPPING"
	Stopped    State = "STOPPED"
	Suspended  State = "SUSPENDED"
	Failed     State = "FAILED"
	Recovering State = "RECOVERING"
	Destroying State = "DESTROYING"
	Destroyed  State = "DESTROYED"
)

type Resources struct {
	CPU      int `json:"cpu"`
	MemoryMB int `json:"memory_mb"`
	DiskGB   int `json:"disk_gb"`
}
type CreateRequest struct {
	Template          string          `json:"template"`
	Resources         Resources       `json:"resources"`
	Persistence       bool            `json:"persistence"`
	Ports             []PublishedPort `json:"ports,omitempty"`
	DiscardDiskOnStop bool            `json:"discard_disk_on_stop,omitempty"`
}
type Machine struct {
	ID                  string          `json:"id"`
	Tenant              string          `json:"tenant"`
	Template            string          `json:"template"`
	Resources           Resources       `json:"resources"`
	Persistence         bool            `json:"persistence"`
	DiscardDiskOnStop   bool            `json:"discard_disk_on_stop,omitempty"`
	State               State           `json:"state"`
	Generation          uint64          `json:"generation"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
	LastError           string          `json:"last_error,omitempty"`
	IdempotencyKey      string          `json:"idempotency_key,omitempty"`
	RequestDigest       string          `json:"request_digest,omitempty"`
	ActiveOperation     *Operation      `json:"active_operation,omitempty"`
	RunStartedAt        *time.Time      `json:"run_started_at,omitempty"`
	RuntimeMilliseconds int64           `json:"runtime_milliseconds,omitempty"`
	DiskResizePending   bool            `json:"disk_resize_pending,omitempty"`
	DiskConfirmedGB     int             `json:"disk_confirmed_gb,omitempty"`
	DiskResizeState     string          `json:"disk_resize_state,omitempty"`
	Disk                *DiskAllocation `json:"disk,omitempty"`
	Ports               []PublishedPort `json:"ports,omitempty"`
}

func (m Machine) RuntimeAt(now time.Time) int64 {
	if m.State != Running {
		return m.RuntimeMilliseconds
	}
	start := m.UpdatedAt
	if m.RunStartedAt != nil {
		start = *m.RunStartedAt
	}
	return m.RuntimeMilliseconds + max(int64(0), now.Sub(start).Milliseconds())
}

func (m Machine) Public() Machine {
	m.IdempotencyKey, m.RequestDigest = "", ""
	m.ActiveOperation = nil
	confirmed := m.DiskConfirmedGB
	if confirmed == 0 && !m.DiskResizePending && m.State != Destroyed {
		confirmed = m.Resources.DiskGB
	}
	m.Disk = &DiskAllocation{RequestedGB: m.Resources.DiskGB, ReservedGB: m.Resources.DiskGB, ResizeState: "IDLE"}
	if confirmed > 0 {
		m.Disk.ConfirmedGB = &confirmed
	}
	if m.DiskResizePending {
		m.Disk.ResizeState = m.DiskResizeState
		if m.Disk.ResizeState == "" {
			m.Disk.ResizeState = "PENDING"
		}
	}
	if m.State == Destroyed {
		m.Disk.ReservedGB, m.Disk.ConfirmedGB = 0, nil
	}
	return m
}

type DiskAllocation struct {
	RequestedGB int    `json:"requested_gb"`
	ConfirmedGB *int   `json:"confirmed_gb"`
	ReservedGB  int    `json:"reserved_gb"`
	ResizeState string `json:"resize_state"`
}

type Operation struct {
	ID        string    `json:"id"`
	KeyHash   string    `json:"key_hash,omitempty"`
	Action    string    `json:"action"`
	Phase     string    `json:"phase,omitempty"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	BackupID  string    `json:"backup_id,omitempty"`
}
type Error struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	MachineID string `json:"machine_id,omitempty"`
}
type ExecRequest struct {
	Command          string            `json:"command"`
	TimeoutSeconds   int               `json:"timeout_seconds"`
	Env              map[string]string `json:"env,omitempty"`
	WorkingDirectory string            `json:"working_directory,omitempty"`
}
type Execution struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
	ExitCode  int    `json:"exit_code"`
	Truncated bool   `json:"truncated"`
	Error     string `json:"error,omitempty"`
}
type File struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Directory bool   `json:"directory"`
}
type Checkpoint struct {
	ID        string    `json:"id"`
	MachineID string    `json:"machine_id"`
	SHA256    string    `json:"sha256"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
	Kind      string    `json:"kind"`
}

type Backup struct {
	ID        string    `json:"id"`
	MachineID string    `json:"machine_id"`
	Size      int64     `json:"size_bytes"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

type ResizeDiskRequest struct {
	DiskGB int `json:"disk_gb"`
}

type PublishedPort struct {
	Protocol  string `json:"protocol"`
	HostPort  int    `json:"host_port"`
	GuestPort int    `json:"guest_port"`
}
