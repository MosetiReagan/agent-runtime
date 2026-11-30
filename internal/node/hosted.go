package node

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/MosetiReagan/runstead/internal/controlplane"
	"github.com/MosetiReagan/runstead/internal/machine"
	rt "github.com/MosetiReagan/runstead/internal/runtime"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
)

type HostedConfig struct {
	URL       string        `json:"url"`
	NodeID    string        `json:"node_id"`
	TokenFile string        `json:"token_file"`
	Images    *HostedImages `json:"images,omitempty"`
}

type hostedWorker struct {
	images *imageCache
	engine *rt.Engine
	client *http.Client
	base   string
	token  string
}

func newHostedWorker(config HostedConfig, engine *rt.Engine) (*hostedWorker, error) {
	address, err := url.Parse(config.URL)
	if err != nil || address.Scheme != "https" || address.Hostname() == "" || address.User != nil ||
		address.RawQuery != "" || address.ForceQuery || address.Fragment != "" || address.RawPath != "" ||
		(address.Path != "" && address.Path != "/") || !security.ID(config.NodeID) || !filepath.IsAbs(config.TokenFile) {
		return nil, errors.New("invalid hosted node configuration")
	}
	fd, err := syscall.Open(config.TokenFile, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errors.New("cannot open hosted node token")
	}
	file := os.NewFile(uintptr(fd), "hosted node token")
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 ||
		info.Sys().(*syscall.Stat_t).Uid != 0 || info.Size() > 257 {
		return nil, errors.New("hosted node token must be in a root-only regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(file, 257))
	token := strings.TrimSpace(string(raw))
	if err != nil || len(token) < 32 || len(token) > 256 {
		return nil, errors.New("invalid hosted node token")
	}
	return &hostedWorker{
		engine: engine,
		client: &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		base:  strings.TrimSuffix(address.String(), "/") + "/internal/v1/nodes/" + config.NodeID,
		token: token,
	}, nil
}

func (w *hostedWorker) post(ctx context.Context, path string, value any, result any) (int, error) {
	var body io.Reader
	if value != nil {
		data, err := json.Marshal(value)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.base+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+w.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return resp.StatusCode, nil
	}
	if resp.StatusCode != http.StatusOK || result == nil {
		return resp.StatusCode, fmt.Errorf("control plane returned HTTP %d", resp.StatusCode)
	}
	d := json.NewDecoder(io.LimitReader(resp.Body, 64<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(result); err != nil {
		return resp.StatusCode, err
	}
	if d.Decode(new(any)) != io.EOF {
		return resp.StatusCode, errors.New("control plane returned trailing job data")
	}
	return resp.StatusCode, nil
}

func (w *hostedWorker) heartbeat(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := w.report(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("hosted node heartbeat", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *hostedWorker) report(ctx context.Context) error {
	if _, err := w.post(ctx, "/heartbeat", nil, nil); err != nil {
		return err
	}
	machines, err := w.engine.Store.List(ctx, "")
	if err != nil {
		return err
	}
	batch := make([]controlplane.Observation, 0, 64)
	for _, m := range machines {
		if m.IdempotencyKey != "hosted-"+m.ID {
			continue
		}
		switch m.State {
		case api.Running, api.Stopped, api.Failed, api.Destroyed:
			batch = append(batch, controlplane.Observation{
				MachineID: m.ID, Generation: m.Generation, State: m.State,
				RuntimeMilliseconds: m.RuntimeAt(time.Now().UTC()),
				DiskConfirmedGB:     confirmedDisk(m), DiskResizePending: m.DiskResizePending,
			})
		}
		if len(batch) == cap(batch) {
			if _, err := w.post(ctx, "/observations", batch, nil); err != nil {
				return err
			}
			batch = batch[:0]
		}
	}
	if len(batch) == 0 {
		return nil
	}
	_, err = w.post(ctx, "/observations", batch, nil)
	return err
}

func (w *hostedWorker) run(ctx context.Context) {
	defer w.client.CloseIdleConnections()
	go w.heartbeat(ctx)
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		var job controlplane.Job
		status, err := w.post(ctx, "/jobs/claim", nil, &job)
		if err != nil && ctx.Err() == nil {
			slog.Warn("claim hosted job", "error", err)
		}
		if err == nil && status == http.StatusOK {
			w.handle(ctx, job)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *hostedWorker) handle(ctx context.Context, job controlplane.Job) {
	if !security.ID(job.ID) || !security.ID(job.Lease) || !security.ID(job.MachineID) || !security.ID(job.Tenant) {
		slog.Error("control plane returned an invalid hosted job")
		return
	}
	// Leave time before the PostgreSQL lease expires to send the final result.
	leaseTimeout, operationTimeout := 155*time.Second, 115*time.Second
	if job.Action == "recover" || (job.Action == "create" && w.images != nil) {
		leaseTimeout, operationTimeout = 57*time.Minute, 55*time.Minute
	}
	lease, end := context.WithTimeout(ctx, leaseTimeout)
	defer end()
	operation, cancel := context.WithTimeout(lease, operationTimeout)
	result, err := w.execute(operation, job)
	cancel()
	if err != nil && ctx.Err() == nil {
		slog.Error("hosted machine operation", "id", job.MachineID, "action", job.Action, "error", err)
	}
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for lease.Err() == nil {
		status, err := w.post(lease, "/jobs/"+job.ID+"/complete", result, nil)
		if err == nil || status == http.StatusConflict {
			return
		}
		if status >= 400 && status < 500 {
			slog.Warn("control plane rejected hosted result", "job", job.ID, "status", status)
			return
		}
		select {
		case <-lease.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *hostedWorker) execute(ctx context.Context, job controlplane.Job) (controlplane.JobResult, error) {
	var current api.Machine
	var err error
	result := controlplane.JobResult{Lease: job.Lease, State: api.Failed}
	if job.Action == "create" || job.Action == "recover" {
		if err := w.fetchImage(ctx, job.Request.Template, job.Tenant); err != nil {
			return result, err
		}
	}
	switch job.Action {
	case "resize":
		current, err = w.engine.ResizeDisk(ctx, job.MachineID, job.Tenant, job.DiskGB)
	case "recover":
		current, err = w.engine.RecoverAssigned(ctx, job.Tenant, job.MachineID, job.ID, job.BackupID, job.Request)
	case "create":
		current, err = w.engine.CreateAssigned(ctx, job.Tenant, job.MachineID, job.Request)
	case "start", "stop", "restart", "delete":
		current, err = w.engine.ActionKey(ctx, job.MachineID, job.Tenant, job.Action, job.ID)
		if job.Action == "delete" && errors.Is(err, machine.ErrNotFound) {
			// A host writes its machine record before allocating resources.
			current, err = api.Machine{State: api.Destroyed}, nil
		}
	default:
		return result, errors.New("unsupported hosted action")
	}
	result.Generation = current.Generation
	result.DiskConfirmedGB, result.DiskResizePending = confirmedDisk(current), current.DiskResizePending
	if err == nil {
		switch {
		case (job.Action == "create" || job.Action == "start" || job.Action == "restart" || job.Action == "recover") && current.State == api.Running,
			job.Action == "stop" && current.State == api.Stopped,
			job.Action == "resize" && (current.State == api.Running || current.State == api.Stopped),
			job.Action == "delete" && current.State == api.Destroyed:
			result.State = current.State
		default:
			err = fmt.Errorf("machine operation ended in state %s", current.State)
		}
	}
	return result, err
}

func confirmedDisk(m api.Machine) int {
	if m.DiskConfirmedGB == 0 && !m.DiskResizePending && m.State != api.Destroyed {
		return m.Resources.DiskGB
	}
	return m.DiskConfirmedGB
}
