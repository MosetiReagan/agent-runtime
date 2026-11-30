package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/MosetiReagan/runstead/internal/artifacts"
	"github.com/MosetiReagan/runstead/internal/security"
)

func runImageSign(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("artifacts image-sign", flag.ContinueOnError)
	flags.SetOutput(errOut)
	id := flags.String("id", "", "image ID")
	organization := flags.String("organization", "", "organization ID for a private image")
	version := flags.String("version", "", "image version")
	source := flags.String("file", "", "root filesystem image")
	privateKey := flags.String("private-key", "", "Ed25519 private key")
	if err := flags.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil || flags.NArg() != 0 || *source == "" || *privateKey == "" || !security.ID(*id) {
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(errOut, err); return 1 }
	key, err := security.ReadEd25519Private(*privateKey)
	if err != nil {
		return fail(err)
	}
	file, err := os.Open(*source)
	if err != nil {
		return fail(err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 1<<40 {
		return fail(fmt.Errorf("invalid filesystem image"))
	}
	hash := sha256.New()
	size, err := io.Copy(hash, io.LimitReader(file, info.Size()+1))
	if err != nil {
		return fail(err)
	}
	if size != info.Size() {
		return fail(fmt.Errorf("filesystem image changed while signing"))
	}
	image := artifacts.Image{ID: *id, Organization: *organization, Version: *version,
		Architecture: "linux/amd64", SHA256: hex.EncodeToString(hash.Sum(nil)), Size: size}
	if err := image.Sign(key); err != nil {
		return fail(err)
	}
	if err := json.NewEncoder(out).Encode(image); err != nil {
		return fail(err)
	}
	return 0
}

func runImageFetch(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("artifacts image-fetch", flag.ContinueOnError)
	flags.SetOutput(errOut)
	id := flags.String("id", "", "hosted image ID")
	publicKey := flags.String("public-key", "", "trusted Ed25519 public key")
	destination := flags.String("output", "", "new local filesystem image")
	if err := flags.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil || flags.NArg() != 0 || !security.ID(*id) || *destination == "" || *publicKey == "" {
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(errOut, err); return 1 }
	key, err := security.ReadEd25519Public(*publicKey)
	if err != nil {
		return fail(err)
	}
	path := "/v1/images/" + *id
	metadata, err := remoteRequest("GET", path, nil, "")
	if err != nil {
		return fail(err)
	}
	var descriptor artifacts.Image
	err = json.NewDecoder(io.LimitReader(metadata.Body, 1<<20)).Decode(&descriptor)
	metadata.Body.Close()
	if err != nil {
		return fail(err)
	}
	if descriptor.ID != *id {
		return fail(fmt.Errorf("served image identity differs from request"))
	}
	if err := descriptor.Verify(key); err != nil {
		return fail(err)
	}
	image, err := remoteRequest("GET", path+"/data", nil, "")
	if err != nil {
		return fail(err)
	}
	defer image.Body.Close()
	stage, err := os.CreateTemp(filepath.Dir(*destination), ".download-image-*")
	if err != nil {
		return fail(err)
	}
	defer stage.Close()
	defer os.Remove(stage.Name())
	if err := descriptor.CopyVerified(stage, image.Body); err != nil {
		return fail(err)
	}
	if err := stage.Sync(); err != nil {
		return fail(err)
	}
	if err := stage.Close(); err != nil {
		return fail(err)
	}
	if err := os.Link(stage.Name(), *destination); err != nil {
		return fail(err)
	}
	fmt.Fprintf(out, "%s  %s\n", descriptor.SHA256, *destination)
	return 0
}
