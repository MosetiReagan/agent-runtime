package artifacts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) Manifest {
	t.Helper()
	dir := t.TempDir()
	m := Manifest{SchemaVersion: 1, Architecture: "linux/amd64", ProvenanceReference: "unit-test fixture only", OperatorTrustAcknowledged: true, Artifacts: map[string]Artifact{}}
	for _, name := range RequiredArtifacts {
		data := []byte("test fixture " + name)
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(data)
		m.Artifacts[name] = Artifact{Path: p, SHA256: hex.EncodeToString(digest[:]), Version: "1.0.0", Source: "fixture"}
	}
	return m
}
func TestManifestRoundTrip(t *testing.T) {
	m := fixture(t)
	b, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	decoded, e := Decode(strings.NewReader(string(b)))
	if e != nil {
		t.Fatal(e)
	}
	if got := Verify(decoded); got.Status != "VERIFIED" || got.PublisherAuthentication != "NOT_IMPLEMENTED" {
		t.Fatalf("%+v", got)
	}
}
func TestInvalidManifest(t *testing.T) {
	for _, name := range []string{"schema", "architecture", "trust", "extra", "missing", "relative", "traversal", "digest", "version", "pair"} {
		t.Run(name, func(t *testing.T) {
			m := fixture(t)
			a := m.Artifacts["kernel"]
			switch name {
			case "schema":
				m.SchemaVersion = 2
			case "architecture":
				m.Architecture = "linux/arm64"
			case "trust":
				m.OperatorTrustAcknowledged = false
			case "extra":
				m.Artifacts["other"] = a
			case "missing":
				delete(m.Artifacts, "kernel")
			case "relative":
				a.Path = "kernel"
				m.Artifacts["kernel"] = a
			case "traversal":
				a.Path = "/tmp/../kernel"
				m.Artifacts["kernel"] = a
			case "digest":
				a.SHA256 = "00"
				m.Artifacts["kernel"] = a
			case "version":
				a.Version = "latest"
				m.Artifacts["kernel"] = a
			case "pair":
				a = m.Artifacts["jailer"]
				a.Version = "2.0.0"
				m.Artifacts["jailer"] = a
			}
			if m.Validate() == nil {
				t.Fatal("invalid manifest accepted")
			}
		})
	}
}
func TestDuplicateAndUnknownFields(t *testing.T) {
	for _, input := range []string{`{"schema_version":1,"schema_version":2}`, `{} {}`, `{"unknown":true}`, `{"artifacts":{"kernel":{},"kernel":{}}}`} {
		if _, err := Decode(strings.NewReader(input)); err == nil {
			t.Fatalf("accepted %s", input)
		}
	}
}
func TestCorruptedArtifact(t *testing.T) {
	m := fixture(t)
	if err := os.WriteFile(m.Artifacts["kernel"].Path, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if Verify(m).Status != "FAILED" {
		t.Fatal("corrupt artifact accepted")
	}
}
func TestSymlinkArtifact(t *testing.T) {
	m := fixture(t)
	a := m.Artifacts["kernel"]
	link := a.Path + "-link"
	if err := os.Symlink(a.Path, link); err != nil {
		t.Skip(err)
	}
	a.Path = link
	m.Artifacts["kernel"] = a
	if Verify(m).Status != "FAILED" {
		t.Fatal("symlink accepted")
	}
}
func TestOversizedManifest(t *testing.T) {
	if _, err := Decode(strings.NewReader(strings.Repeat(" ", MaxManifestBytes+1))); err == nil {
		t.Fatal("oversized manifest accepted")
	}
}
