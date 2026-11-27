// Package execution implements guest-only command and file RPC. It must never
// run in the host provisioning boundary. Commands intentionally control the guest.
package execution

import (
	"bytes"
	"context"
	"example.org/agent-runtime/internal/security"
	"example.org/agent-runtime/pkg/api"
	"example.org/agent-runtime/pkg/protocol"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

type job struct {
	out      *capBuffer
	errOut   *capBuffer
	mu       sync.Mutex
	value    api.Execution
	cancel   context.CancelFunc
	finished time.Time
}
type Guest struct {
	Token     string
	rotating  bool
	workspace string
	identity  *Identity
	root      *os.File
	mu        sync.Mutex
	jobs      map[string]*job
	slots     chan struct{}
	workers   sync.WaitGroup
	closed    bool
}

func NewGuest(token, root string, rotating bool, identity *Identity) (*Guest, error) {
	workspace, err := openWorkspace(root)
	if err != nil {
		return nil, err
	}
	if identity != nil {
		if err := workspace.Chown(int(identity.UID), int(identity.GID)); err != nil {
			workspace.Close()
			return nil, err
		}
	}
	return &Guest{Token: token, rotating: rotating, workspace: root, identity: identity, root: workspace, jobs: map[string]*job{}, slots: make(chan struct{}, 16)}, nil
}

func (g *Guest) Close() error {
	g.mu.Lock()
	g.closed = true
	for _, j := range g.jobs {
		j.cancel()
	}
	g.mu.Unlock()
	g.workers.Wait()
	return g.root.Close()
}
func (g *Guest) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !protocol.AuthenticateGuest(w, r, g.Token, g.rotating) {
		return
	}
	switch {
	case r.URL.Path == "/health" && r.Method == "GET":
		protocol.JSON(w, 200, map[string]string{"status": "ready", "protocol": protocol.Version})
	case r.URL.Path == "/disk/grow" && r.Method == "POST":
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		if err := exec.CommandContext(ctx, "resize2fs", "/dev/vda").Run(); err != nil {
			http.Error(w, "guest filesystem resize failed", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == "/shutdown" && r.Method == "POST":
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := exec.CommandContext(ctx, "systemctl", "--no-block", "poweroff").Run(); err != nil {
			http.Error(w, "guest shutdown unavailable", http.StatusServiceUnavailable)
			return
		}
		protocol.JSON(w, http.StatusAccepted, map[string]string{"status": "shutting-down"})
	case r.URL.Path == "/exec" && r.Method == "POST":
		g.execute(w, r)
	case strings.HasPrefix(r.URL.Path, "/executions/"):
		g.execution(w, r)
	case r.URL.Path == "/files":
		g.files(w, r)
	default:
		http.NotFound(w, r)
	}
}

type capBuffer struct {
	mu        sync.Mutex
	b         bytes.Buffer
	truncated bool
}

func (b *capBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	left := (2 << 20) - b.b.Len()
	if len(p) > left {
		b.truncated = true
		p = p[:left]
	}
	b.b.Write(p)
	return n, nil
}
func (g *Guest) execute(w http.ResponseWriter, r *http.Request) {
	var req api.ExecRequest
	if e := protocol.Decode(w, r, &req); e != nil || req.Command == "" || len(req.Command) > 65536 || len(req.Env) > 64 {
		http.Error(w, "invalid execution", 400)
		return
	}
	if req.TimeoutSeconds == 0 {
		req.TimeoutSeconds = 60
	}
	if req.TimeoutSeconds < 1 || req.TimeoutSeconds > 300 {
		http.Error(w, "timeout out of bounds", 400)
		return
	}
	if strings.ContainsRune(req.Command, 0) || strings.ContainsRune(req.WorkingDirectory, 0) {
		http.Error(w, "invalid execution", http.StatusBadRequest)
		return
	}
	for key, value := range req.Env {
		if key == "" || strings.ContainsAny(key, "=\x00") || strings.ContainsRune(value, 0) {
			http.Error(w, "invalid environment", http.StatusBadRequest)
			return
		}
	}
	select {
	case g.slots <- struct{}{}:
	default:
		http.Error(w, "execution capacity reached", 429)
		return
	}
	id, e := security.RandomID()
	if e != nil {
		<-g.slots
		http.Error(w, "random identifier failed", 500)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(req.TimeoutSeconds)*time.Second)
	j := &job{value: api.Execution{ID: id, State: "RUNNING", ExitCode: -1}, cancel: cancel}
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		cancel()
		<-g.slots
		http.Error(w, "guest is shutting down", http.StatusServiceUnavailable)
		return
	}
	g.expireJobs(time.Now(), 127)
	if len(g.jobs) >= 128 {
		g.mu.Unlock()
		cancel()
		<-g.slots
		http.Error(w, "execution history capacity reached", 429)
		return
	}
	g.jobs[id] = j
	g.workers.Add(1)
	g.mu.Unlock()
	go func() {
		defer g.workers.Done()
		defer func() {
			<-g.slots
			cancel()
			j.mu.Lock()
			j.finished = time.Now()
			j.mu.Unlock()
			g.mu.Lock()
			g.expireJobs(time.Now(), 128)
			g.mu.Unlock()
		}()
		out, errOut := &capBuffer{}, &capBuffer{}
		j.mu.Lock()
		j.out = out
		j.errOut = errOut
		j.mu.Unlock()
		cmd := exec.CommandContext(ctx, "/bin/sh", "-lc", req.Command)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error {
			if cmd.Process != nil {
				return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
			return nil
		}
		cmd.WaitDelay = 2 * time.Second
		cmd.Stdout = out
		cmd.Stderr = errOut
		cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/root", "LANG=C.UTF-8"}
		for k, v := range req.Env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
		if g.identity != nil {
			cmd.SysProcAttr.Credential = &syscall.Credential{Uid: g.identity.UID, Gid: g.identity.GID}
			cmd.Dir = g.workspace
			cmd.Env[1] = "HOME=" + g.identity.Home
		}
		if req.WorkingDirectory != "" {
			cmd.Dir = req.WorkingDirectory
		}
		err := cmd.Run()
		j.mu.Lock()
		defer j.mu.Unlock()
		j.value.State = "COMPLETED"
		if cmd.ProcessState != nil {
			j.value.ExitCode = cmd.ProcessState.ExitCode()
		}
		j.value.Stdout = out.b.String()
		j.value.Stderr = errOut.b.String()
		j.value.Truncated = out.truncated || errOut.truncated
		j.out, j.errOut = nil, nil
		if err != nil {
			j.value.Error = err.Error()
		}
		if ctx.Err() != nil {
			j.value.State = "CANCELLED"
		}
	}()
	j.mu.Lock()
	initial := j.value
	j.mu.Unlock()
	protocol.JSON(w, 202, initial)
}
func (g *Guest) execution(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/executions/"), "/")
	if len(parts) == 2 && parts[1] == "stream" && r.Method == "GET" {
		g.stream(w, r, parts[0])
		return
	}
	g.mu.Lock()
	g.expireJobs(time.Now(), 128)
	j := g.jobs[parts[0]]
	g.mu.Unlock()
	if j == nil {
		http.NotFound(w, r)
		return
	}
	if len(parts) == 2 && parts[1] == "cancel" && r.Method == "POST" {
		j.cancel()
		protocol.JSON(w, 202, map[string]string{"status": "cancelling"})
		return
	}
	if len(parts) != 1 || r.Method != "GET" {
		http.Error(w, "method not allowed", 405)
		return
	}
	j.mu.Lock()
	value := j.value
	j.mu.Unlock()
	protocol.JSON(w, 200, value)
}

func (g *Guest) expireJobs(now time.Time, limit int) {
	type ended struct {
		id   string
		at   time.Time
		size int
	}
	var completed []ended
	var retained int
	for id, j := range g.jobs {
		j.mu.Lock()
		finished, size := j.finished, len(j.value.Stdout)+len(j.value.Stderr)
		j.mu.Unlock()
		if finished.IsZero() {
			continue
		}
		if now.Sub(finished) >= 15*time.Minute {
			delete(g.jobs, id)
			continue
		}
		completed = append(completed, ended{id, finished, size})
		retained += size
	}
	slices.SortFunc(completed, func(a, b ended) int { return a.at.Compare(b.at) })
	for _, old := range completed {
		if len(g.jobs) <= limit && retained <= 32<<20 {
			break
		}
		delete(g.jobs, old.id)
		retained -= old.size
	}
}
