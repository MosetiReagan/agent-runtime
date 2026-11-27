package artifacts

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"time"
)

type ReleaseLock struct {
	Version      string `json:"version"`
	Architecture string `json:"architecture"`
	Release      string `json:"release"`
	Archive      string `json:"archive_sha256"`
	Firecracker  string `json:"firecracker_sha256"`
	Jailer       string `json:"jailer_sha256"`
	ReviewedOn   string `json:"advisories_checked_on"`
	ReviewBy     string `json:"review_by"`
}

func ReadReleaseLock(path string) (ReleaseLock, error) {
	var lock ReleaseLock
	data, err := manifestBytes(path)
	if err != nil {
		return lock, err
	}
	if err := rejectDuplicateKeys(data); err != nil {
		return lock, err
	}
	reader := json.NewDecoder(strings.NewReader(string(data)))
	reader.DisallowUnknownFields()
	if err := reader.Decode(&lock); err != nil {
		return lock, err
	}
	if reader.Decode(new(any)) != io.EOF {
		return lock, errors.New("unexpected trailing release lock data")
	}
	return lock, nil
}

func (l ReleaseLock) Verify(m Manifest, now time.Time) error {
	source, err := url.Parse(l.Release)
	if err != nil || source.Scheme != "https" || source.Hostname() == "" || source.User != nil ||
		!versionPattern.MatchString(l.Version) || l.Architecture != m.Architecture {
		return errors.New("invalid Firecracker release lock")
	}
	for _, hash := range []string{l.Archive, l.Firecracker, l.Jailer} {
		digest, err := hex.DecodeString(hash)
		if err != nil || len(digest) != 32 {
			return errors.New("invalid Firecracker release digest")
		}
	}
	reviewed, err := time.Parse(time.DateOnly, l.ReviewedOn)
	if err != nil || reviewed.After(now.UTC()) {
		return errors.New("invalid Firecracker advisory review date")
	}
	reviewBy, err := time.Parse(time.DateOnly, l.ReviewBy)
	if err != nil || !now.UTC().Before(reviewBy) {
		return errors.New("Firecracker release and advisories require a new review")
	}
	version := strings.TrimPrefix(l.Version, "v")
	for artifact, hash := range map[string]string{"firecracker": l.Firecracker, "jailer": l.Jailer} {
		if item := m.Artifacts[artifact]; strings.TrimPrefix(item.Version, "v") != version || !strings.EqualFold(hash, item.SHA256) {
			return errors.New("Firecracker or Jailer differs from the release lock")
		}
	}
	return nil
}
