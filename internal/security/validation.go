package security

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"example.org/agent-runtime/pkg/api"
	"path/filepath"
	"regexp"
	"strings"
)

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

func ID(s string) bool { return idRE.MatchString(s) }
func RandomID() (string, error) {
	b := make([]byte, 16)
	_, e := rand.Read(b)
	return hex.EncodeToString(b), e
}
func ValidateCreate(c api.CreateRequest) error {
	if !ID(c.Template) {
		return errors.New("invalid template")
	}
	if c.Resources.CPU < 1 || c.Resources.CPU > 32 || c.Resources.MemoryMB < 128 || c.Resources.MemoryMB > 65536 || c.Resources.DiskGB < 1 || c.Resources.DiskGB > 1024 {
		return errors.New("resource limits out of range")
	}
	return nil
}
func GuestPath(root, path string) (string, error) {
	if path == "" || strings.ContainsRune(path, 0) {
		return "", errors.New("invalid path")
	}
	p := filepath.Join(root, filepath.Clean("/"+path))
	rel, e := filepath.Rel(root, p)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("path escapes root")
	}
	return p, nil
}
