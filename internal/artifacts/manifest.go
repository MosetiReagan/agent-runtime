// Package artifacts validates explicit, local artifact manifests. It does not
// download images, establish publisher trust, or run privileged commands.
package artifacts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const MaxManifestBytes = 1024 * 1024

var versionPattern = regexp.MustCompile(`^[v]?[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$`)
var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

// RequiredArtifacts is the complete M0 boot input set, not a runtime image API.
var RequiredArtifacts = []string{"firecracker", "jailer", "kernel", "rootfs"}

type Artifact struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Version string `json:"version"`
	Source  string `json:"source"`
}

type Manifest struct {
	SchemaVersion int                 `json:"schema_version"`
	Architecture  string              `json:"architecture"`
	Artifacts     map[string]Artifact `json:"artifacts"`
	// These are operator assertions for audit, not machine-verified signatures.
	ProvenanceReference       string `json:"provenance_reference"`
	OperatorTrustAcknowledged bool   `json:"operator_trust_acknowledged"`
}

type FileResult struct {
	Name           string `json:"name"`
	Path           string `json:"path"`
	Version        string `json:"version"`
	ExpectedSHA256 string `json:"expected_sha256"`
	ActualSHA256   string `json:"actual_sha256,omitempty"`
	SizeBytes      int64  `json:"size_bytes,omitempty"`
	Status         string `json:"status"`
	Error          string `json:"error,omitempty"`
}

type Verification struct {
	SchemaVersion           int          `json:"schema_version"`
	Status                  string       `json:"status"`
	ContentIntegrity        string       `json:"content_integrity"`
	PublisherAuthentication string       `json:"publisher_authentication"`
	Files                   []FileResult `json:"files"`
}

func Read(path string) (Manifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return Manifest{}, err
	}
	if !stat.Mode().IsRegular() {
		return Manifest{}, errors.New("manifest must be a regular file")
	}
	if stat.Size() > MaxManifestBytes {
		return Manifest{}, errors.New("manifest exceeds 1 MiB")
	}
	return Decode(io.LimitReader(f, MaxManifestBytes+1))
}

func Decode(reader io.Reader) (Manifest, error) {
	data, err := io.ReadAll(io.LimitReader(reader, MaxManifestBytes+1))
	if err != nil {
		return Manifest{}, err
	}
	if len(data) > MaxManifestBytes {
		return Manifest{}, errors.New("manifest exceeds 1 MiB")
	}
	// Reject duplicate object keys as well as unknown schema fields. Ambiguous
	// manifests must not have parser-dependent authorization/integrity meaning.
	if err := rejectDuplicateKeys(data); err != nil {
		return Manifest{}, err
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	var m Manifest
	if err := decoder.Decode(&m); err != nil {
		return m, fmt.Errorf("decode manifest: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return m, errors.New("manifest must contain exactly one JSON value")
	}
	return m, m.Validate()
}

func rejectDuplicateKeys(data []byte) error {
	d := json.NewDecoder(strings.NewReader(string(data)))
	var value func() error
	value = func() error {
		token, err := d.Token()
		if err != nil {
			return err
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				key, err := d.Token()
				if err != nil {
					return err
				}
				name, ok := key.(string)
				if !ok {
					return errors.New("non-string JSON key")
				}
				if seen[name] {
					return fmt.Errorf("duplicate JSON key %q", name)
				}
				seen[name] = true
				if err := value(); err != nil {
					return err
				}
			}
		case '[':
			for d.More() {
				if err := value(); err != nil {
					return err
				}
			}
		default:
			return errors.New("unexpected JSON delimiter")
		}
		_, err = d.Token()
		return err
	}
	if err := value(); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("trailing JSON content")
	}
	return nil
}

func (m Manifest) Validate() error {
	if m.SchemaVersion != 1 {
		return errors.New("unsupported manifest schema_version")
	}
	if m.Architecture != "linux/amd64" {
		return errors.New("only linux/amd64 artifacts are supported")
	}
	if !m.OperatorTrustAcknowledged {
		return errors.New("trusted provenance review must be explicitly acknowledged")
	}
	if strings.TrimSpace(m.ProvenanceReference) == "" || len(m.ProvenanceReference) > 2048 {
		return errors.New("bounded provenance_reference is required")
	}
	if len(m.Artifacts) != len(RequiredArtifacts) {
		return errors.New("exactly firecracker, jailer, kernel and rootfs artifacts are required")
	}
	for _, name := range RequiredArtifacts {
		a, ok := m.Artifacts[name]
		if !ok {
			return fmt.Errorf("missing artifact %s", name)
		}
		if !namePattern.MatchString(name) {
			return errors.New("invalid artifact name")
		}
		if !filepath.IsAbs(a.Path) || filepath.Clean(a.Path) != a.Path || len(a.Path) > 4096 {
			return fmt.Errorf("%s path must be clean and absolute", name)
		}
		digest, err := hex.DecodeString(a.SHA256)
		if err != nil || len(digest) != sha256.Size {
			return fmt.Errorf("%s requires an exact SHA256 hex digest", name)
		}
		if len(a.Version) > 128 || !versionPattern.MatchString(a.Version) {
			return fmt.Errorf("%s requires an explicit semantic version", name)
		}
		if strings.TrimSpace(a.Source) == "" || len(a.Source) > 2048 {
			return fmt.Errorf("%s requires bounded source provenance", name)
		}
	}
	if strings.TrimPrefix(m.Artifacts["firecracker"].Version, "v") != strings.TrimPrefix(m.Artifacts["jailer"].Version, "v") {
		return errors.New("Firecracker and Jailer versions must match")
	}
	return nil
}

func Verify(m Manifest) Verification {
	r := Verification{SchemaVersion: 1, Status: "VERIFIED", ContentIntegrity: "VERIFIED", PublisherAuthentication: "NOT_IMPLEMENTED"}
	if err := m.Validate(); err != nil {
		return Verification{SchemaVersion: 1, Status: "FAILED", ContentIntegrity: "FAILED", PublisherAuthentication: "NOT_IMPLEMENTED", Files: []FileResult{{Status: "FAILED", Error: err.Error()}}}
	}
	for _, name := range RequiredArtifacts {
		a := m.Artifacts[name]
		result := FileResult{Name: name, Path: a.Path, Version: a.Version, ExpectedSHA256: strings.ToLower(a.SHA256), Status: "VERIFIED"}
		err := verifyFile(a, &result)
		if err != nil {
			result.Status = "FAILED"
			result.Error = err.Error()
			r.Status = "FAILED"
			r.ContentIntegrity = "FAILED"
		}
		r.Files = append(r.Files, result)
	}
	return r
}

func verifyFile(a Artifact, result *FileResult) error {
	// Local trusted-operator tool only. Walk all path components to refuse
	// symlinks; this is not a race-resistant privileged provisioning primitive.
	current := string(filepath.Separator)
	for _, part := range strings.Split(strings.TrimPrefix(a.Path, string(filepath.Separator)), string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("symlink artifact path component rejected")
		}
	}
	f, err := os.Open(a.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil {
		return err
	}
	if !before.Mode().IsRegular() || before.Size() == 0 {
		return errors.New("artifact must be nonempty regular file")
	}
	hash := sha256.New()
	size, err := io.Copy(hash, f)
	if err != nil {
		return err
	}
	result.SizeBytes = size
	result.ActualSHA256 = hex.EncodeToString(hash.Sum(nil))
	after, err := f.Stat()
	if err != nil {
		return err
	}
	if before.Size() != after.Size() || before.ModTime() != after.ModTime() || size != before.Size() {
		return errors.New("artifact changed during verification")
	}
	if !strings.EqualFold(result.ActualSHA256, a.SHA256) {
		return errors.New("SHA256 mismatch")
	}
	return nil
}
