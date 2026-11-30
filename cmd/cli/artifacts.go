package main

import (
	"crypto/ed25519"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/MosetiReagan/runstead/internal/artifacts"
	"github.com/MosetiReagan/runstead/internal/security"
)

func runArtifacts(args []string, out, errOut io.Writer) int {
	if len(args) > 0 && args[0] == "image-sign" {
		return runImageSign(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "image-fetch" {
		return runImageFetch(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "sign" {
		return signArtifacts(args[1:], out, errOut)
	}
	if len(args) == 0 || args[0] != "verify" {
		fmt.Fprintln(errOut, "usage: runstead artifacts verify --manifest PATH [--json]")
		return 2
	}
	flags := flag.NewFlagSet("artifacts verify", flag.ContinueOnError)
	flags.SetOutput(errOut)
	path := flags.String("manifest", "", "trusted local artifact manifest")
	asJSON := flags.Bool("json", false, "JSON output")
	public := flags.String("public-key", "", "trusted Ed25519 publisher public key")
	signature := flags.String("signature", "", "detached manifest signature")
	releaseLock := flags.String("release-lock", "", "reviewed Firecracker release lock")
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *path == "" || flags.NArg() != 0 || (*public == "") != (*signature == "") {
		fmt.Fprintln(errOut, "--manifest is required; positional arguments are not accepted")
		return 2
	}
	var m artifacts.Manifest
	var err error
	if *public == "" {
		m, err = artifacts.Read(*path)
	} else {
		var key ed25519.PublicKey
		key, err = security.ReadEd25519Public(*public)
		if err == nil {
			var sig []byte
			sig, err = security.ReadKey(*signature, ed25519.SignatureSize, false)
			if err == nil {
				m, err = artifacts.ReadSigned(*path, sig, key)
			}
		}
	}
	if err != nil {
		fmt.Fprintln(errOut, "manifest:", err)
		return 1
	}
	if *releaseLock != "" {
		lock, err := artifacts.ReadReleaseLock(*releaseLock)
		if err == nil {
			err = lock.Verify(m, time.Now())
		}
		if err != nil {
			fmt.Fprintln(errOut, "release lock:", err)
			return 1
		}
	}
	result := artifacts.Verify(m)
	if *public != "" {
		result.PublisherAuthentication = "VERIFIED"
	}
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

func signArtifacts(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("artifacts sign", flag.ContinueOnError)
	flags.SetOutput(errOut)
	manifest := flags.String("manifest", "", "artifact manifest")
	keyFile := flags.String("private-key", "", "protected Ed25519 publisher key")
	signature := flags.String("output", "", "new detached signature file")
	if err := flags.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil || flags.NArg() != 0 || *manifest == "" || *keyFile == "" || *signature == "" {
		return 2
	}
	key, err := security.ReadEd25519Private(*keyFile)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	data, err := artifacts.Sign(*manifest, key)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	file, err := os.OpenFile(*signature, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		_ = os.Remove(*signature)
		fmt.Fprintln(errOut, err)
		return 1
	}
	if err := file.Sync(); err != nil {
		file.Close()
		_ = os.Remove(*signature)
		fmt.Fprintln(errOut, err)
		return 1
	}
	if err := file.Close(); err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	fmt.Fprintln(out, *signature)
	return 0
}
