package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.org/agent-runtime/internal/qualification"
	"example.org/agent-runtime/pkg/api"
)

func neverCollect(string) qualification.Report { panic("unexpected probe") }
func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"unknown"}, {"doctor", "--unknown"}, {"doctor", "extra"}} {
		var out, err bytes.Buffer
		if got := run(args, &out, &err, neverCollect); got != 2 {
			t.Fatalf("%v: %d", args, got)
		}
	}
}

func TestRemoteDownloadRejectsOversizedFileAndRemovesPartialOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/machines/machine/files" || r.URL.Query().Get("path") != "large.bin" {
			t.Fatalf("request = %s %s", r.Method, r.URL.String())
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = fmt.Fprint(w, strings.Repeat("x", (8<<20)+1))
	}))
	defer server.Close()
	t.Setenv("AGENT_RUNTIME_URL", server.URL)
	t.Setenv("AGENT_RUNTIME_API_KEY", strings.Repeat("k", 40))
	destination := filepath.Join(t.TempDir(), "download.bin")
	var out, errOut bytes.Buffer
	code := run([]string{"files", "download", "machine", "large.bin", destination}, &out, &errOut, neverCollect)
	if code != 1 || !strings.Contains(errOut.String(), "download exceeds 8 MiB") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("partial file remains after rejection: %v", err)
	}
}
func TestHelp(t *testing.T) {
	var out, err bytes.Buffer
	if run([]string{"doctor", "--help"}, &out, &err, neverCollect) != 0 {
		t.Fatal(err.String())
	}
}
func TestVersion(t *testing.T) {
	var out, err bytes.Buffer
	if run([]string{"version"}, &out, &err, neverCollect) != 0 || out.String() != api.Version+"\n" {
		t.Fatal(out.String(), err.String())
	}
}
func TestDoctorJSON(t *testing.T) {
	for _, classification := range []string{qualification.Supported, qualification.Limited, qualification.Unsupported} {
		t.Run(classification, func(t *testing.T) {
			var out, err bytes.Buffer
			collect := func(path string) qualification.Report {
				if path != "/scratch" {
					t.Fatalf("path %q", path)
				}
				return qualification.Report{SchemaVersion: "1", Classification: classification, Checks: []qualification.Check{{Name: "unit_fixture", Result: "PASS"}}}
			}
			code := run([]string{"doctor", "--json", "--storage-path", "/scratch"}, &out, &err, collect)
			want := 0
			if classification == qualification.Unsupported {
				want = 1
			}
			if code != want {
				t.Fatalf("code %d want %d", code, want)
			}
			var report qualification.Report
			if e := json.Unmarshal(out.Bytes(), &report); e != nil {
				t.Fatal(e)
			}
			if report.Classification != classification {
				t.Fatal(report)
			}
		})
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("writer failed") }
func TestWriteFailure(t *testing.T) {
	var err bytes.Buffer
	collect := func(string) qualification.Report {
		return qualification.Report{Classification: qualification.Unsupported}
	}
	for _, args := range [][]string{{"doctor", "--json"}, {"doctor"}, {"version"}} {
		if run(args, failingWriter{}, &err, collect) != 1 {
			t.Fatalf("did not propagate write error: %v", args)
		}
	}
}
