package firecracker

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/MosetiReagan/runstead/internal/artifacts"
	"github.com/MosetiReagan/runstead/internal/security"
)

type ImageConfig struct {
	Manifest  string `json:"manifest"`
	Signature string `json:"signature,omitempty"`
}

func loadImage(image ImageConfig, key ed25519.PublicKey) (artifacts.Manifest, error) {
	var manifest artifacts.Manifest
	var err error
	if len(key) != 0 {
		if err := protectArtifact(image.Manifest); err != nil {
			return manifest, err
		}
		if err := protectArtifact(image.Signature); err != nil {
			return manifest, err
		}
		signature, err := security.ReadKey(image.Signature, ed25519.SignatureSize, false)
		if err != nil {
			return manifest, err
		}
		manifest, err = artifacts.ReadSigned(image.Manifest, signature, key)
		if err != nil {
			return manifest, err
		}
		for _, asset := range manifest.Artifacts {
			if err := protectArtifact(asset.Path); err != nil {
				return manifest, err
			}
		}
	} else {
		if image.Signature != "" {
			return manifest, errors.New("a manifest signature requires the configured publisher key")
		}
		manifest, err = artifacts.Read(image.Manifest)
	}
	if err != nil {
		return manifest, err
	}
	if artifacts.Verify(manifest).Status != "VERIFIED" {
		return manifest, errors.New("artifact content integrity verification failed")
	}
	return manifest, nil
}

func protectArtifact(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return errors.New("publisher-authenticated files must use clean absolute paths")
	}
	if err := trustedDirectory(filepath.Dir(path)); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != 0 {
		return fmt.Errorf("published artifact %s must be a protected root-owned file", path)
	}
	return nil
}

func imageID(m artifacts.Manifest) string {
	value := strings.ToLower(m.Artifacts["kernel"].SHA256 + ":" + m.Artifacts["rootfs"].SHA256)
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func loadTemplates(config Config) (artifacts.Manifest, map[string]string, map[string]artifacts.Manifest, error) {
	var key ed25519.PublicKey
	var err error
	if config.ArtifactPublisher != "" {
		if err = protectArtifact(config.ArtifactPublisher); err != nil {
			return artifacts.Manifest{}, nil, nil, err
		}
		key, err = security.ReadEd25519Public(config.ArtifactPublisher)
		if err != nil {
			return artifacts.Manifest{}, nil, nil, err
		}
	}
	base, err := loadImage(ImageConfig{Manifest: config.Manifest, Signature: config.ManifestSignature}, key)
	if err != nil {
		return base, nil, nil, err
	}
	digest := imageID(base)
	templates := map[string]string{"default": digest}
	images := map[string]artifacts.Manifest{digest: base}
	for name, input := range config.Templates {
		if !security.ID(name) || name == "default" {
			return base, nil, nil, errors.New("invalid named template")
		}
		image, err := loadImage(input, key)
		if err != nil {
			return base, nil, nil, fmt.Errorf("template %s: %w", name, err)
		}
		for _, required := range []string{"firecracker", "jailer"} {
			target, source := image.Artifacts[required], base.Artifacts[required]
			if target.Path != source.Path || !strings.EqualFold(target.SHA256, source.SHA256) {
				return base, nil, nil, errors.New("templates must share the configured Firecracker and Jailer artifacts")
			}
		}
		digest := imageID(image)
		templates[name], images[digest] = digest, image
	}
	return base, templates, images, nil
}

func (b *Backend) selectImage(tenant, template, pinned string, existing bool) (string, artifacts.Manifest, error) {
	b.imagesMu.RLock()
	defer b.imagesMu.RUnlock()
	if pinned != "" {
		image, found := b.images[pinned]
		if !found {
			return "", image, errors.New("the machine's pinned image is missing from the configured templates")
		}
		return pinned, image, nil
	}
	digest := b.templates[template]
	if digest == "" {
		digest = b.published[publishedKey(tenant, template)]
	}
	if digest == "" {
		digest = b.published[publishedKey("", template)]
	}
	found := digest != ""
	if !found && (len(b.cfg.Templates) == 0 || existing) {
		digest, found = b.templates["default"]
	}
	if !found {
		return "", artifacts.Manifest{}, errors.New("unknown machine template")
	}
	return digest, b.images[digest], nil
}

func (b *Backend) ValidateImageCache(path string) error { return trustedDirectory(path) }

func publishedKey(tenant, template string) string { return tenant + "/" + template }

func (b *Backend) HasTemplate(tenant, name string) bool {
	b.imagesMu.RLock()
	defer b.imagesMu.RUnlock()
	return b.templates[name] != "" || b.published[publishedKey(tenant, name)] != "" || b.published[publishedKey("", name)] != ""
}

func (b *Backend) RegisterHostedImage(image artifacts.Image, filename string, key ed25519.PublicKey, publish func() error) error {
	if err := image.Verify(key); err != nil {
		return err
	}
	if err := protectArtifact(filename); err != nil {
		return err
	}
	blob, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer blob.Close()
	if err := image.CopyVerified(io.Discard, blob); err != nil {
		return err
	}
	if publish != nil {
		if err := publish(); err != nil {
			return err
		}
	}
	manifest := b.manifest
	manifest.Artifacts = make(map[string]artifacts.Artifact, len(b.manifest.Artifacts))
	for name, asset := range b.manifest.Artifacts {
		manifest.Artifacts[name] = asset
	}
	manifest.Artifacts["rootfs"] = artifacts.Artifact{Path: filename, SHA256: image.SHA256,
		Version: image.Version, Source: "hosted publisher: " + image.ID}
	b.imagesMu.Lock()
	defer b.imagesMu.Unlock()
	digest := imageID(manifest)
	b.images[digest] = manifest
	b.published[publishedKey(image.Organization, image.ID)] = digest
	return nil
}
