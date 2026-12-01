package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/MosetiReagan/runstead/internal/qualification"
	"github.com/MosetiReagan/runstead/pkg/api"
)

func run(args []string, out, errOut io.Writer, collect func(string, string) qualification.Report) int {
	if len(args) > 0 {
		switch args[0] {
		case "machines", "exec", "files", "checkpoints", "backups", "nodes", "images", "usage":
			return runRemote(args, out, errOut)
		}
	}
	if len(args) > 0 && args[0] == "artifacts" {
		return runArtifacts(args[1:], out, errOut)
	}
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		if _, err := fmt.Fprintln(out, api.Version); err != nil {
			return 1
		}
		return 0
	}
	if len(args) == 0 || args[0] != "doctor" {
		fmt.Fprintln(errOut, "usage: runstead doctor [--json] [--storage-path PATH] [--host-config PATH] | artifacts verify --manifest PATH [--json] | version")
		return 2
	}
	flags := flag.NewFlagSet("doctor", flag.ContinueOnError)
	flags.SetOutput(errOut)
	asJSON := flags.Bool("json", false, "emit machine-readable host qualification")
	storage := flags.String("storage-path", ".", "existing storage filesystem to inspect")
	hostConfig := flags.String("host-config", "", "validate a protected host-agent configuration and its startup requirements")
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(errOut, "doctor accepts flags only")
		return 2
	}
	r := collect(*storage, *hostConfig)
	if *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(r); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	} else {
		if _, err := fmt.Fprintf(out, "Compatibility: %s\nObserved: %s\n", r.Classification, r.ObservedAt); err != nil {
			return 1
		}
		for _, c := range r.Checks {
			if _, err := fmt.Fprintf(out, "%-24s %-5s %s\n", c.Name, c.Result, c.Detail); err != nil {
				return 1
			}
		}
		if _, err := fmt.Fprintln(out, "Preflight only: guest boot, isolation and production readiness require separate evidence."); err != nil {
			return 1
		}
	}
	if r.Classification == qualification.Unsupported {
		return 1
	}
	return 0
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, qualification.CollectConfigured)) }
