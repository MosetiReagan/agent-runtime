package main

import (
	"bytes"
	"testing"
)

func TestArtifactsUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"unknown"}, {"verify"}, {"verify", "--manifest", "x", "extra"}} {
		var out, err bytes.Buffer
		if runArtifacts(args, &out, &err) != 2 {
			t.Fatalf("accepted %v", args)
		}
	}
}
func TestArtifactsMissingManifest(t *testing.T) {
	var out, err bytes.Buffer
	if runArtifacts([]string{"verify", "--manifest", "/does-not-exist-agent-runtime"}, &out, &err) != 1 {
		t.Fatal("missing manifest accepted")
	}
}
