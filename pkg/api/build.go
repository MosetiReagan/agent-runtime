package api

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"runtime"
	"sync"
)

var SourceCommit = "unknown"
var SourceDirty = "unknown"
var executableOnce sync.Once
var executableSHA256 string

// BuildIdentity identifies the running executable, rather than a neighboring
// file which could have been replaced after the process started.
func BuildIdentity() map[string]string {
	executableOnce.Do(func() {
		file, err := os.Open("/proc/self/exe")
		if err != nil {
			return
		}
		defer file.Close()
		digest := sha256.New()
		if _, err := io.Copy(digest, file); err == nil {
			executableSHA256 = hex.EncodeToString(digest.Sum(nil))
		}
	})
	return map[string]string{"version": Version, "source_commit": SourceCommit, "source_dirty": SourceDirty,
		"executable_sha256": executableSHA256, "go_toolchain": runtime.Version()}
}
