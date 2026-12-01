package security

import (
	"path/filepath"
	"strings"
)

// UnixSocketPath validates pathname sockets on the supported Linux target.
// sockaddr_un has a 108-byte pathname array, including its terminating NUL.
func UnixSocketPath(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path && len(path) <= 107 && !strings.ContainsRune(path, 0)
}
