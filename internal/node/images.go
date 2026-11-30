package node

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MosetiReagan/runstead/internal/artifacts"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/internal/storage"
	"github.com/MosetiReagan/runstead/internal/virtualization/firecracker"
)

type HostedImages struct {
	Cache     string `json:"cache"`
	Publisher string `json:"publisher_key"`
}

type imageCache struct {
	config  HostedImages
	key     ed25519.PublicKey
	backend *firecracker.Backend
}

func newImageCache(config HostedImages, backend *firecracker.Backend) (*imageCache, error) {
	if !filepath.IsAbs(config.Cache) || filepath.Clean(config.Cache) != config.Cache {
		return nil, errors.New("hosted image cache must use a clean absolute path")
	}
	key, err := security.ReadEd25519Public(config.Publisher)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(config.Cache, 0700); err != nil {
		return nil, err
	}
	if err := backend.ValidateImageCache(config.Cache); err != nil {
		return nil, err
	}
	cache := &imageCache{config: config, key: key, backend: backend}
	entries, err := os.ReadDir(config.Cache)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".image.json")
		if !ok {
			continue
		}
		if !security.ID(name) || !entry.Type().IsRegular() {
			return nil, errors.New("invalid image index entry")
		}
		bytes, err := os.ReadFile(filepath.Join(config.Cache, entry.Name()))
		if err != nil {
			return nil, err
		}
		var image artifacts.Image
		if err := json.Unmarshal(bytes, &image); err != nil {
			return nil, err
		}
		if image.ID != name || image.Verify(key) != nil {
			return nil, errors.New("cached image publisher identity differs from its index")
		}
		if err := backend.RegisterHostedImage(image, cache.blob(image), key, nil); err != nil {
			return nil, err
		}
	}
	return cache, nil
}

func (c *imageCache) blob(image artifacts.Image) string {
	return filepath.Join(c.config.Cache, image.SHA256+".ext4")
}

func (w *hostedWorker) fetchImage(ctx context.Context, id, tenant string) error {
	if w.images == nil || w.images.backend.HasTemplate(tenant, id) {
		return nil
	}
	if !security.ID(id) {
		return errors.New("invalid hosted image name")
	}
	route := "/images/" + id
	metadata, err := w.imageGET(ctx, route, w.client)
	if err != nil {
		return err
	}
	var image artifacts.Image
	err = json.NewDecoder(io.LimitReader(metadata.Body, 1<<16)).Decode(&image)
	metadata.Body.Close()
	if err != nil {
		return err
	}
	if image.ID != id || (image.Organization != "" && image.Organization != tenant) || image.Verify(w.images.key) != nil {
		return errors.New("hosted image is outside the requested publisher or tenant scope")
	}
	path := w.images.blob(image)
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		ctx, done := context.WithTimeout(ctx, 10*time.Minute)
		defer done()
		if err := w.downloadImage(ctx, route+"/data", path, image); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	data, err := json.Marshal(image)
	if err != nil {
		return err
	}
	return w.images.backend.RegisterHostedImage(image, path, w.images.key, func() error {
		return storage.WritePrivateFile(filepath.Join(w.images.config.Cache, image.ID+".image.json"), data)
	})
}

func (w *hostedWorker) imageGET(ctx context.Context, route string, client *http.Client) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, w.base+route, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+w.token)
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, errors.New("authorized hosted image unavailable")
	}
	return response, nil
}

func (w *hostedWorker) downloadImage(ctx context.Context, route, path string, image artifacts.Image) error {
	client := *w.client
	client.Timeout = 0
	response, err := w.imageGET(ctx, route, &client)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	staged, err := os.CreateTemp(w.images.config.Cache, ".download-*")
	if err != nil {
		return err
	}
	defer staged.Close()
	defer os.Remove(staged.Name())
	if err := image.CopyVerified(staged, response.Body); err != nil {
		return err
	}
	if err := staged.Sync(); err != nil {
		return err
	}
	if err := staged.Close(); err != nil {
		return err
	}
	if err := os.Link(staged.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return storage.SyncDirectory(w.images.config.Cache)
}
