//go:build linux

package audit

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/MosetiReagan/runstead/internal/storage"
)

type Log struct {
	file *os.File
	mu   sync.Mutex
}

type Event struct {
	At        time.Time `json:"at"`
	RequestID string    `json:"request_id"`
	Tenant    string    `json:"tenant"`
	Method    string    `json:"method"`
	Path      string    `json:"path"`
	Stage     string    `json:"stage"`
	Status    int       `json:"status,omitempty"`
}

func Open(path string) (*Log, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("audit log path must be clean and absolute")
	}
	fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_APPEND|syscall.O_CREAT|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "audit log")
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 ||
		int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		file.Close()
		return nil, errors.New("audit log must be protected and owned by the supervisor")
	}
	if err := storage.SyncDirectory(filepath.Dir(path)); err != nil {
		file.Close()
		return nil, err
	}
	return &Log{file: file}, nil
}

func (l *Log) Close() error { return l.file.Close() }

func (l *Log) Append(e Event) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	e.At = time.Now().UTC()
	if len(e.Path) > 4096 {
		e.Path = e.Path[:4096]
	}
	if err := json.NewEncoder(l.file).Encode(e); err != nil {
		return err
	}
	return l.file.Sync()
}
