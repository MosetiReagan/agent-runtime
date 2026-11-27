package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"example.org/agent-runtime/internal/artifacts"
)

func runArtifacts(args []string, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] != "verify" {
		fmt.Fprintln(errOut, "usage: agent-runtime artifacts verify --manifest PATH [--json]")
		return 2
	}
	flags := flag.NewFlagSet("artifacts verify", flag.ContinueOnError)
	flags.SetOutput(errOut)
	path := flags.String("manifest", "", "trusted local artifact manifest")
	asJSON := flags.Bool("json", false, "JSON output")
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *path == "" || flags.NArg() != 0 {
		fmt.Fprintln(errOut, "--manifest is required; positional arguments are not accepted")
		return 2
	}
	m, err := artifacts.Read(*path)
	if err != nil {
		fmt.Fprintln(errOut, "manifest:", err)
		return 1
	}
	result := artifacts.Verify(m)
	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			return 1
		}
	} else {
		if _, err := fmt.Fprintf(out, "Content integrity: %s\nPublisher authentication: %s\n", result.ContentIntegrity, result.PublisherAuthentication); err != nil {
			return 1
		}
		for _, f := range result.Files {
			if _, err := fmt.Fprintf(out, "%-12s %-8s %s %s\n", f.Name, f.Status, f.Path, f.Error); err != nil {
				return 1
			}
		}
	}
	if result.Status != "VERIFIED" {
		return 1
	}
	return 0
}
