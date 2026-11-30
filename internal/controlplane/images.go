package controlplane

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/MosetiReagan/runstead/internal/artifacts"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

type ImageConfig struct {
	Directory string `json:"directory"`
	Publisher string `json:"publisher_key"`
}

type Images struct {
	root string
	key  ed25519.PublicKey
}

func NewImages(config ImageConfig) (*Images, error) {
	if !filepath.IsAbs(config.Directory) || filepath.Clean(config.Directory) != config.Directory {
		return nil, errors.New("image directory must be clean and absolute")
	}
	info, err := os.Lstat(config.Directory)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0022 != 0 {
		return nil, errors.New("image directory must be protected")
	}
	key, err := security.ReadEd25519Public(config.Publisher)
	if err != nil {
		return nil, err
	}
	return &Images{root: config.Directory, key: key}, nil
}

func (i *Images) file(m artifacts.Image) (*os.File, error) {
	if err := m.Verify(i.key); err != nil {
		return nil, err
	}
	path := filepath.Join(i.root, m.SHA256+".ext4")
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "published image")
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() != m.Size {
		file.Close()
		return nil, errors.New("image file unavailable or changed")
	}
	return file, nil
}

func (s Server) publishImage(w http.ResponseWriter, r *http.Request) {
	if s.Images == nil {
		fail(w, http.StatusServiceUnavailable, "IMAGES_UNAVAILABLE")
		return
	}
	var image artifacts.Image
	if protocol.Decode(w, r, &image) != nil || image.Verify(s.Images.key) != nil {
		fail(w, http.StatusBadRequest, "INVALID_IMAGE_DESCRIPTOR")
		return
	}
	blob, err := s.Images.file(image)
	if err != nil {
		fail(w, http.StatusConflict, "IMAGE_BLOB_UNAVAILABLE")
		return
	}
	defer blob.Close()
	if err := image.CopyVerified(io.Discard, blob); err != nil {
		fail(w, http.StatusConflict, "IMAGE_BLOB_MISMATCH")
		return
	}
	record, err := json.Marshal(image)
	if err != nil {
		fail(w, http.StatusInternalServerError, "IMAGE_RECORD_FAILED")
		return
	}
	raw, err := s.DB.Query(r.Context(), `WITH inserted AS (
 INSERT INTO images(id,organization_id,digest,source,version,signature_reference,descriptor)
 VALUES(:'id',NULLIF(:'tenant',''),:'digest','hosted-content',:'version',:'signature',:'record'::jsonb)
 ON CONFLICT DO NOTHING RETURNING id,organization_id,descriptor
 ), audit AS (
 INSERT INTO audit_events(organization_id,actor_id,action,resource_id,request_id)
 SELECT organization_id,'admin','image-publish',id,:'request' FROM inserted
 ) SELECT descriptor FROM inserted;`, map[string]string{"id": image.ID, "tenant": image.Organization,
		"digest": image.SHA256, "version": image.Version, "signature": image.Signature, "record": string(record),
		"request": w.Header().Get("X-Request-ID")})
	if err == nil && string(raw) == "null" {
		fail(w, http.StatusConflict, "IMAGE_ALREADY_PUBLISHED")
		return
	}
	output(w, raw, err, http.StatusCreated)
}

func (s Server) imageRepository(ctx context.Context, tenant string) (json.RawMessage, error) {
	return s.DB.Query(ctx, `SELECT COALESCE(jsonb_agg(descriptor ORDER BY id), '[]'::jsonb) FROM images
 WHERE descriptor IS NOT NULL AND (organization_id IS NULL OR organization_id=:'tenant');`, map[string]string{"tenant": tenant})
}

func (s Server) imageRoutes(w http.ResponseWriter, r *http.Request, parts []string, tenant string) {
	if r.Method != http.MethodGet {
		fail(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
		return
	}
	if s.Images == nil {
		fail(w, http.StatusServiceUnavailable, "IMAGES_UNAVAILABLE")
		return
	}
	if len(parts) == 2 {
		result, err := s.imageRepository(r.Context(), tenant)
		output(w, result, err, http.StatusOK)
		return
	}
	if len(parts) < 3 || !security.ID(parts[2]) || (len(parts) != 3 && !(len(parts) == 4 && parts[3] == "data")) {
		fail(w, http.StatusNotFound, "NOT_FOUND")
		return
	}
	raw, err := s.DB.Query(r.Context(), `SELECT descriptor FROM images WHERE id=:'id'
 AND (organization_id IS NULL OR organization_id=:'tenant');`, map[string]string{"id": parts[2], "tenant": tenant})
	if err != nil || string(raw) == "null" {
		output(w, raw, err, http.StatusOK)
		return
	}
	if len(parts) == 3 {
		output(w, raw, nil, http.StatusOK)
		return
	}
	s.serveImageBlob(w, r, raw)
}

func (s Server) serveImageBlob(w http.ResponseWriter, r *http.Request, raw json.RawMessage) {
	var image artifacts.Image
	if err := json.Unmarshal(raw, &image); err != nil {
		fail(w, http.StatusInternalServerError, "IMAGE_RECORD_FAILED")
		return
	}
	file, err := s.Images.file(image)
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "IMAGE_BLOB_UNAVAILABLE")
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("ETag", "\"sha256-"+image.SHA256+"\"")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+image.ID+".ext4\"")
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
	http.ServeContent(w, r, image.ID+".ext4", imagePublishedTime(file), file)
}

func imagePublishedTime(f *os.File) (modified time.Time) {
	if info, err := f.Stat(); err == nil {
		modified = info.ModTime()
	}
	return modified
}

func (s Server) nodeImage(w http.ResponseWriter, r *http.Request, node, digest, id string, content bool) {
	if s.Images == nil {
		fail(w, http.StatusServiceUnavailable, "IMAGES_UNAVAILABLE")
		return
	}
	raw, err := s.DB.Query(r.Context(), `SELECT i.descriptor FROM images i WHERE i.id=:'image'
 AND EXISTS (SELECT 1 FROM nodes n WHERE n.id=:'node' AND n.enabled AND n.token_sha256=:'digest')
 AND EXISTS (SELECT 1 FROM machines m WHERE m.node_id=:'node' AND m.state <> 'DESTROYED'
 AND m.metadata->>'template'=i.id AND (i.organization_id IS NULL OR i.organization_id=m.organization_id));`,
		map[string]string{"node": node, "digest": digest, "image": id})
	if err != nil || string(raw) == "null" {
		output(w, raw, err, http.StatusOK)
		return
	}
	if !content {
		output(w, raw, nil, http.StatusOK)
		return
	}
	s.serveImageBlob(w, r, raw)
}
