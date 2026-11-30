//go:build linux

package execution

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

const (
	openPath       = 0x200000 // Linux O_PATH
	removeDir      = 0x200    // Linux AT_REMOVEDIR
	directoryFlags = syscall.O_RDONLY | syscall.O_DIRECTORY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC
	entryFlags     = openPath | syscall.O_NOFOLLOW | syscall.O_CLOEXEC
	maxListEntries = 10000
)

func openWorkspace(path string) (*os.File, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("workspace root must be a clean absolute path")
	}
	fd, err := syscall.Open(path, directoryFlags, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), "workspace"), nil
}

func guestPath(raw string) ([]string, error) {
	if raw == "" || len(raw) > 4096 || strings.ContainsRune(raw, 0) {
		return nil, errors.New("invalid file path")
	}
	var parts []string
	for _, part := range strings.Split(raw, "/") {
		switch part {
		case "", ".":
			continue
		case "..":
			return nil, errors.New("path escapes workspace")
		default:
			if len(part) > 255 {
				return nil, errors.New("file name too long")
			}
			parts = append(parts, part)
		}
	}
	return parts, nil
}

// Each child is resolved relative to a pinned parent, with symlinks disabled.
// Create operations keep the resulting parent descriptor through publication.
func (g *Guest) directory(parts []string, create bool) (*os.File, error) {
	parent, err := openAt(g.root, ".", directoryFlags, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range parts {
		child, err := openAt(parent, part, directoryFlags, 0)
		if create && errors.Is(err, syscall.ENOENT) {
			err = syscall.Mkdirat(int(parent.Fd()), part, 0700)
			created := err == nil
			if created || errors.Is(err, syscall.EEXIST) {
				child, err = openAt(parent, part, directoryFlags, 0)
			}
			if err == nil && created && g.identity != nil {
				err = child.Chown(int(g.identity.UID), int(g.identity.GID))
				if err != nil {
					child.Close()
				}
			}
		}
		parent.Close()
		if err != nil {
			return nil, err
		}
		parent = child
	}
	return parent, nil
}

func openAt(parent *os.File, name string, flags int, mode uint32) (*os.File, error) {
	fd, err := syscall.Openat(int(parent.Fd()), name, flags, mode)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

func entryInfo(parent *os.File, name string) (os.FileInfo, error) {
	file, err := openAt(parent, name, entryFlags, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return file.Stat()
}

func workspaceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, syscall.ENOENT):
		http.Error(w, "file not found", http.StatusNotFound)
	case errors.Is(err, syscall.ELOOP), errors.Is(err, syscall.ENOTDIR), errors.Is(err, syscall.EINVAL):
		http.Error(w, "invalid workspace path", http.StatusBadRequest)
	case errors.Is(err, syscall.EISDIR), errors.Is(err, syscall.ENOTEMPTY), errors.Is(err, syscall.EEXIST):
		http.Error(w, "file conflicts with existing workspace entry", http.StatusConflict)
	default:
		http.Error(w, "workspace operation failed", http.StatusInternalServerError)
	}
}

func (g *Guest) files(w http.ResponseWriter, r *http.Request) {
	parts, err := guestPath(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, "invalid file path", http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		g.readFile(w, parts)
	case http.MethodPost:
		if len(parts) == 0 {
			http.Error(w, "cannot replace workspace root", http.StatusBadRequest)
			return
		}
		g.writeFile(w, r, parts)
	case http.MethodDelete:
		if len(parts) == 0 {
			http.Error(w, "cannot remove workspace root", http.StatusBadRequest)
			return
		}
		if err := g.deleteFile(parts); err != nil {
			workspaceError(w, err)
			return
		}
		protocol.JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (g *Guest) readFile(w http.ResponseWriter, parts []string) {
	name := "."
	if len(parts) > 0 {
		name, parts = parts[len(parts)-1], parts[:len(parts)-1]
	}
	parent, err := g.directory(parts, false)
	if err != nil {
		workspaceError(w, err)
		return
	}
	defer parent.Close()
	entry, err := openAt(parent, name, entryFlags, 0)
	if err != nil {
		workspaceError(w, err)
		return
	}
	defer entry.Close()
	info, err := entry.Stat()
	if err != nil {
		workspaceError(w, err)
		return
	}
	if info.Mode()&os.ModeSymlink != 0 {
		workspaceError(w, syscall.ELOOP)
		return
	}
	if !info.IsDir() && (!info.Mode().IsRegular() || info.Size() > protocol.MaxFile) {
		http.Error(w, "file exceeds limit or is not regular", http.StatusRequestEntityTooLarge)
		return
	}
	// Reopen the inspected object by descriptor rather than resolving a path
	// that guest code could swap after type and size checks.
	file, err := os.Open(fmt.Sprintf("/proc/self/fd/%d", entry.Fd()))
	if err != nil {
		workspaceError(w, err)
		return
	}
	defer file.Close()
	if info.IsDir() {
		listDirectory(w, file)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = io.Copy(w, io.LimitReader(file, protocol.MaxFile))
}

func listDirectory(w http.ResponseWriter, dir *os.File) {
	names, err := dir.Readdirnames(maxListEntries + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		workspaceError(w, err)
		return
	}
	if len(names) > maxListEntries {
		http.Error(w, "directory too large", http.StatusRequestEntityTooLarge)
		return
	}
	sort.Strings(names)
	files := make([]api.File, 0, len(names))
	for _, name := range names {
		info, err := entryInfo(dir, name)
		if errors.Is(err, syscall.ENOENT) {
			continue
		}
		if err != nil {
			workspaceError(w, err)
			return
		}
		files = append(files, api.File{Name: name, Size: info.Size(), Directory: info.IsDir()})
	}
	protocol.JSON(w, http.StatusOK, map[string]any{"files": files})
}

func (g *Guest) writeFile(w http.ResponseWriter, r *http.Request, parts []string) {
	var upload struct {
		Content string `json:"content_base64"`
	}
	if protocol.Decode(w, r, &upload) != nil {
		http.Error(w, "invalid upload", http.StatusBadRequest)
		return
	}
	data, err := base64.StdEncoding.DecodeString(upload.Content)
	if err != nil {
		http.Error(w, "invalid upload encoding", http.StatusBadRequest)
		return
	}
	if len(data) > protocol.MaxFile {
		http.Error(w, "upload exceeds limit", http.StatusRequestEntityTooLarge)
		return
	}
	parent, err := g.directory(parts[:len(parts)-1], true)
	if err != nil {
		workspaceError(w, err)
		return
	}
	defer parent.Close()
	target := parts[len(parts)-1]
	if info, err := entryInfo(parent, target); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			workspaceError(w, syscall.ELOOP)
			return
		}
		if !info.Mode().IsRegular() {
			workspaceError(w, syscall.EISDIR)
			return
		}
	} else if !errors.Is(err, syscall.ENOENT) {
		workspaceError(w, err)
		return
	}
	if err := writeAt(parent, target, data, g.identity); err != nil {
		workspaceError(w, err)
		return
	}
	protocol.JSON(w, http.StatusCreated, map[string]string{"status": "written"})
}

func writeAt(parent *os.File, target string, data []byte, identity *Identity) error {
	id, err := security.RandomID()
	if err != nil {
		return err
	}
	scratch := ".upload-" + id
	file, err := openAt(parent, scratch, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	defer syscall.Unlinkat(int(parent.Fd()), scratch)
	if identity != nil {
		if err := file.Chown(int(identity.UID), int(identity.GID)); err != nil {
			return err
		}
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := syscall.Renameat(int(parent.Fd()), scratch, int(parent.Fd()), target); err != nil {
		return err
	}
	return parent.Sync()
}

func (g *Guest) deleteFile(parts []string) error {
	parent, err := g.directory(parts[:len(parts)-1], false)
	if err != nil {
		return err
	}
	defer parent.Close()
	target := parts[len(parts)-1]
	info, err := entryInfo(parent, target)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return syscall.ELOOP
	}
	if !info.IsDir() {
		return syscall.Unlinkat(int(parent.Fd()), target)
	}
	name, err := syscall.BytePtrFromString(target)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall(syscall.SYS_UNLINKAT, parent.Fd(), uintptr(unsafe.Pointer(name)), removeDir)
	if errno != 0 {
		return errno
	}
	return nil
}
