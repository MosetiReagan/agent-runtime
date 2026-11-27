// Package execution implements guest-only command and file RPC. It must never
// run in the host provisioning boundary. Commands intentionally control the guest.
package execution

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"example.org/agent-runtime/internal/security"
	"example.org/agent-runtime/pkg/api"
	"example.org/agent-runtime/pkg/protocol"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type job struct {
	out    *capBuffer
	errOut *capBuffer
	mu     sync.Mutex
	value  api.Execution
	cancel context.CancelFunc
}
type Guest struct {
	Token string
	Root  string
	mu    sync.Mutex
	jobs  map[string]*job
	slots chan struct{}
}

func NewGuest(token, root string) *Guest {
	return &Guest{Token: token, Root: root, jobs: map[string]*job{}, slots: make(chan struct{}, 16)}
}
func (g *Guest) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !protocol.Authenticate(w, r, g.Token) {
		return
	}
	switch {
	case r.URL.Path == "/health" && r.Method == "GET":
		protocol.JSON(w, 200, map[string]string{"status": "ready", "protocol": protocol.Version})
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
	if len(g.jobs) >= 1024 {
		g.mu.Unlock()
		cancel()
		<-g.slots
		http.Error(w, "execution history capacity reached", 429)
		return
	}
	g.jobs[id] = j
	g.mu.Unlock()
	go func() {
		defer func() { <-g.slots; cancel() }()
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
			if strings.ContainsAny(k, "=\x00") || strings.ContainsRune(v, 0) {
				j.mu.Lock()
				j.value.State = "FAILED"
				j.value.Error = "invalid environment"
				j.mu.Unlock()
				return
			}
			cmd.Env = append(cmd.Env, k+"="+v)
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
func (g *Guest) safePath(path string) (string, error) {
	p, e := security.GuestPath(g.Root, path)
	if e != nil {
		return "", e
	}
	relative, e := filepath.Rel(g.Root, p)
	if e != nil {
		return "", e
	}
	current := g.Root
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		if part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, e := os.Lstat(current)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return "", e
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("symlink not allowed")
		}
	}
	return p, nil
}
func (g *Guest) files(w http.ResponseWriter, r *http.Request) {
	p, e := g.safePath(r.URL.Query().Get("path"))
	if e != nil {
		http.Error(w, "invalid file path", 400)
		return
	}
	switch r.Method {
	case "GET":
		info, e := os.Stat(p)
		if e != nil {
			http.NotFound(w, r)
			return
		}
		if info.IsDir() {
			entries, e := os.ReadDir(p)
			if e != nil {
				http.Error(w, "directory read failed", 500)
				return
			}
			files := []api.File{}
			for _, entry := range entries {
				if len(files) >= 10000 {
					http.Error(w, "directory too large", 413)
					return
				}
				i, e := entry.Info()
				if e != nil {
					continue
				}
				files = append(files, api.File{Name: entry.Name(), Size: i.Size(), Directory: i.IsDir()})
			}
			protocol.JSON(w, 200, map[string]any{"files": files})
			return
		}
		if !info.Mode().IsRegular() || info.Size() > protocol.MaxFile {
			http.Error(w, "file exceeds limit", 413)
			return
		}
		f, e := os.Open(p)
		if e != nil {
			http.Error(w, "open failed", 500)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "application/octet-stream")
		io.Copy(w, io.LimitReader(f, protocol.MaxFile))
	case "POST":
		var payload struct {
			Content string `json:"content_base64"`
		}
		if protocol.Decode(w, r, &payload) != nil {
			http.Error(w, "invalid upload", 400)
			return
		}
		data, e := base64.StdEncoding.DecodeString(payload.Content)
		if e != nil || len(data) > protocol.MaxFile {
			http.Error(w, "upload exceeds limit", 413)
			return
		}
		if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			http.Error(w, "directory failed", 500)
			return
		}
		f, e := os.CreateTemp(filepath.Dir(p), ".upload-")
		if e != nil {
			http.Error(w, "upload failed", 500)
			return
		}
		defer os.Remove(f.Name())
		_, e = f.Write(data)
		if e == nil {
			e = f.Sync()
		}
		closeErr := f.Close()
		if e == nil {
			e = closeErr
		}
		if e == nil {
			e = os.Rename(f.Name(), p)
		}
		if e != nil {
			http.Error(w, "upload failed", 500)
			return
		}
		protocol.JSON(w, 201, map[string]string{"status": "written"})
	case "DELETE":
		if p == g.Root {
			http.Error(w, "cannot remove root", 400)
			return
		}
		if e = os.Remove(p); e != nil {
			http.Error(w, "delete failed", 400)
			return
		}
		protocol.JSON(w, 200, map[string]string{"status": "deleted"})
	default:
		http.Error(w, "method not allowed", 405)
	}
}
