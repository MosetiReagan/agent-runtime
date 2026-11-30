package storage

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/api"
)

const backupMagic = "ARBAK001"

type BackupConfig struct {
	Root           string   `json:"root"`
	KeyFile        string   `json:"key_file"`
	PreviousKeys   []string `json:"previous_key_files,omitempty"`
	ReplicaRoot    string   `json:"replica_root,omitempty"`
	RetentionHours int      `json:"retention_hours"`
}

type Backups struct {
	root      string
	keys      [][]byte
	replica   string
	retention time.Duration
}

func OpenBackups(config BackupConfig) (*Backups, error) {
	if !filepath.IsAbs(config.Root) || filepath.Clean(config.Root) != config.Root ||
		!filepath.IsAbs(config.KeyFile) || config.RetentionHours < 1 || config.RetentionHours > 24*365 {
		return nil, errors.New("invalid backup configuration")
	}
	if len(config.PreviousKeys) > 16 {
		return nil, errors.New("too many retained backup keys")
	}
	if err := os.MkdirAll(config.Root, 0700); err != nil {
		return nil, err
	}
	if config.ReplicaRoot != "" {
		if !filepath.IsAbs(config.ReplicaRoot) || filepath.Clean(config.ReplicaRoot) != config.ReplicaRoot ||
			config.ReplicaRoot == config.Root || strings.HasPrefix(config.ReplicaRoot, config.Root+"/") ||
			strings.HasPrefix(config.Root, config.ReplicaRoot+"/") {
			return nil, errors.New("backup replica needs a separate absolute directory")
		}
		info, err := os.Lstat(config.ReplicaRoot)
		if err != nil || !info.IsDir() || info.Mode().Perm()&0022 != 0 {
			return nil, errors.New("backup replica must be an existing protected directory")
		}
	}
	b := &Backups{root: config.Root, replica: config.ReplicaRoot, retention: time.Duration(config.RetentionHours) * time.Hour}
	for _, path := range append([]string{config.KeyFile}, config.PreviousKeys...) {
		key, err := security.ReadKey(path, 32, true)
		if err != nil {
			return nil, fmt.Errorf("read backup key: %w", err)
		}
		b.keys = append(b.keys, key)
	}
	return b, nil
}

func backupCipher(key []byte, tenant, machine, id string) (cipher.AEAD, error) {
	derive := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(derive, "agent-runtime backup v1\x00%s\x00%s\x00%s", tenant, machine, id)
	block, err := aes.NewCipher(derive.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func nonce(index uint64) []byte {
	var value [12]byte
	binary.BigEndian.PutUint64(value[4:], index)
	return value[:]
}

func writeBackupHeader(w io.Writer, aead cipher.AEAD, meta api.Backup) ([32]byte, error) {
	var digest [32]byte
	encoded, err := json.Marshal(meta)
	if err != nil {
		return digest, err
	}
	var prefix [12]byte
	copy(prefix[:8], backupMagic)
	binary.BigEndian.PutUint32(prefix[8:], uint32(len(encoded)))
	if err := writeFull(w, prefix[:]); err != nil {
		return digest, err
	}
	if err := writeFull(w, encoded); err != nil {
		return digest, err
	}
	return sha256.Sum256(encoded), writeFull(w, aead.Seal(nil, nonce(0), nil, encoded))
}

func (b *Backups) read(tenant, machine, id string, r io.Reader) (api.Backup, [32]byte, cipher.AEAD, error) {
	var meta api.Backup
	var prefix [12]byte
	var digest [32]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return meta, digest, nil, err
	}
	length := binary.BigEndian.Uint32(prefix[8:])
	if string(prefix[:8]) != backupMagic || length == 0 || length > 2048 {
		return meta, digest, nil, errors.New("invalid backup header")
	}
	encoded := make([]byte, length)
	var tag [16]byte // cipher.NewGCM uses a 16-byte authentication tag.
	if _, err := io.ReadFull(r, encoded); err != nil {
		return meta, digest, nil, err
	}
	if _, err := io.ReadFull(r, tag[:]); err != nil {
		return meta, digest, nil, err
	}
	for _, key := range b.keys {
		aead, err := backupCipher(key, tenant, machine, id)
		if err != nil {
			return meta, digest, nil, err
		}
		if _, err := aead.Open(nil, nonce(0), tag[:], encoded); err != nil {
			continue
		}
		if err := json.Unmarshal(encoded, &meta); err != nil {
			return meta, digest, nil, err
		}
		if meta.MachineID != machine || meta.ID != id || meta.Size <= 0 ||
			meta.Size > 1<<40 || !meta.CreatedAt.Before(meta.ExpiresAt) {
			return meta, digest, nil, errors.New("invalid authenticated backup metadata")
		}
		return meta, sha256.Sum256(encoded), aead, nil
	}
	return meta, digest, nil, errors.New("backup header authentication failed")
}

func (b *Backups) Create(ctx context.Context, machine api.Machine, disk string) (api.Backup, error) {
	if machine.State != api.Stopped {
		return api.Backup{}, errors.New("backup requires a stopped machine")
	}
	dir, err := storageDirectory(b.root, machine.Tenant, machine.ID)
	if err != nil {
		return api.Backup{}, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return api.Backup{}, err
	}
	source, info, err := openDisk(disk)
	if err != nil {
		return api.Backup{}, err
	}
	defer source.Close()
	if info.Size() <= 0 || info.Size() > int64(machine.Resources.DiskGB)<<30 {
		return api.Backup{}, errors.New("disk exceeds machine allocation or is empty")
	}
	id, err := security.RandomID()
	if err != nil {
		return api.Backup{}, err
	}
	aead, err := backupCipher(b.keys[0], machine.Tenant, machine.ID, id)
	if err != nil {
		return api.Backup{}, err
	}
	now := time.Now().UTC()
	meta := api.Backup{ID: id, MachineID: machine.ID, Size: info.Size(), CreatedAt: now, ExpiresAt: now.Add(b.retention)}
	out, err := os.CreateTemp(dir, ".backup-*")
	if err != nil {
		return api.Backup{}, err
	}
	defer out.Close()
	defer os.Remove(out.Name())
	writer := bufio.NewWriterSize(out, 64<<10)
	digest, err := writeBackupHeader(writer, aead, meta)
	if err != nil {
		return api.Backup{}, err
	}
	if err := encryptDisk(ctx, writer, source, meta.Size, aead, digest); err != nil {
		return api.Backup{}, err
	}
	if err := writer.Flush(); err != nil {
		return api.Backup{}, err
	}
	if err := out.Sync(); err != nil {
		return api.Backup{}, err
	}
	if err := out.Close(); err != nil {
		return api.Backup{}, err
	}
	if err := os.Link(out.Name(), filepath.Join(dir, id+".arb")); err != nil {
		return api.Backup{}, err
	}
	return meta, SyncDirectory(dir)
}

func encryptDisk(ctx context.Context, out io.Writer, in *os.File, size int64, aead cipher.AEAD, header [32]byte) error {
	source := newDiskReader(in)
	plain := make([]byte, diskBlock)
	ciphertext := make([]byte, 1+diskBlock+aead.Overhead())
	aad := make([]byte, len(header)+1)
	copy(aad, header[:])
	for offset, index := int64(0), uint64(1); offset < size; offset, index = offset+diskBlock, index+1 {
		if err := ctx.Err(); err != nil {
			return err
		}
		block := plain[:min(diskBlock, size-offset)]
		zero, err := source.read(offset, block)
		if err != nil {
			return err
		}
		flag := byte(1)
		if zero {
			flag, block = 0, nil
		}
		ciphertext[0], aad[len(header)] = flag, flag
		sealed := aead.Seal(ciphertext[:1], nonce(index), block, aad)
		if err := writeFull(out, sealed); err != nil {
			return err
		}
	}
	return nil
}

func decryptDisk(ctx context.Context, out *os.File, in *bufio.Reader, size int64, aead cipher.AEAD, header [32]byte) error {
	ciphertext := make([]byte, diskBlock+aead.Overhead())
	plain := make([]byte, diskBlock)
	aad := make([]byte, len(header)+1)
	copy(aad, header[:])
	for offset, index := int64(0), uint64(1); offset < size; offset, index = offset+diskBlock, index+1 {
		if err := ctx.Err(); err != nil {
			return err
		}
		flag, err := in.ReadByte()
		if err != nil {
			return err
		}
		length := int64(aead.Overhead())
		switch flag {
		case 0:
		case 1:
			length += min(diskBlock, size-offset)
		default:
			return errors.New("invalid backup record")
		}
		if _, err := io.ReadFull(in, ciphertext[:length]); err != nil {
			return err
		}
		aad[len(header)] = flag
		data, err := aead.Open(plain[:0], nonce(index), ciphertext[:length], aad)
		if err != nil {
			return errors.New("backup data authentication failed")
		}
		if flag == 1 {
			if _, err := out.WriteAt(data, offset); err != nil {
				return err
			}
		}
	}
	if _, err := in.ReadByte(); err != io.EOF {
		return errors.New("backup did not end at the expected size")
	}
	return out.Truncate(size)
}

func (b *Backups) Restore(ctx context.Context, machine api.Machine, fromMachine, id, disk string) error {
	if machine.State != api.Stopped || !security.ID(id) {
		return errors.New("restore requires a stopped machine and valid backup")
	}
	dir, err := storageDirectory(b.root, machine.Tenant, fromMachine)
	if err != nil {
		return err
	}
	file, _, err := openDisk(filepath.Join(dir, id+".arb"))
	if errors.Is(err, os.ErrNotExist) && b.replica != "" {
		remote, pathErr := storageDirectory(b.replica, machine.Tenant, fromMachine)
		if pathErr != nil {
			return pathErr
		}
		file, _, err = openDisk(filepath.Join(remote, id+".arb"))
	}
	if err != nil {
		return err
	}
	defer file.Close()
	reader := bufio.NewReaderSize(file, 64<<10)
	meta, digest, aead, err := b.read(machine.Tenant, fromMachine, id, reader)
	if err != nil {
		return err
	}
	if !meta.ExpiresAt.After(time.Now()) || meta.Size > int64(machine.Resources.DiskGB)<<30 {
		return errors.New("backup expired or exceeds the machine allocation")
	}
	return replaceDisk(ctx, disk, func(out *os.File) error {
		return decryptDisk(ctx, out, reader, meta.Size, aead, digest)
	})
}

func (b *Backups) List(machine api.Machine) ([]api.Backup, error) {
	primary, err := b.listAt(b.root, machine)
	if err != nil || b.replica == "" {
		return primary, err
	}
	replicas, err := b.listAt(b.replica, machine)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(primary))
	for _, backup := range primary {
		seen[backup.ID] = true
	}
	for _, backup := range replicas {
		if !seen[backup.ID] {
			primary = append(primary, backup)
		}
	}
	return primary, nil
}

func (b *Backups) listAt(root string, machine api.Machine) ([]api.Backup, error) {
	dir, err := storageDirectory(root, machine.Tenant, machine.ID)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []api.Backup{}, nil
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := []api.Backup{}
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".arb")
		if !ok || !security.ID(id) {
			continue
		}
		meta, err := b.metadata(dir, machine.Tenant, machine.ID, id)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if meta.ExpiresAt.After(now) {
			out = append(out, meta)
		}
	}
	return out, nil
}

func (b *Backups) metadata(dir, tenant, machine, id string) (api.Backup, error) {
	file, _, err := openDisk(filepath.Join(dir, id+".arb"))
	if err != nil {
		return api.Backup{}, err
	}
	defer file.Close()
	meta, _, _, err := b.read(tenant, machine, id, file)
	return meta, err
}

func (b *Backups) Prune(ctx context.Context, now time.Time) error {
	removeExpired := func(path string, meta api.Backup) error {
		if meta.ExpiresAt.After(now) {
			return nil
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		return SyncDirectory(filepath.Dir(path))
	}
	err := b.walk(ctx, b.root, removeExpired)
	if b.replica == "" {
		return err
	}
	return errors.Join(err, b.walk(ctx, b.replica, removeExpired))
}

func (b *Backups) walk(ctx context.Context, root string, visit func(string, api.Backup) error) error {
	var failures error
	walk := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				failures = errors.Join(failures, err)
			}
			return nil
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".arb") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		parts := strings.Split(rel, string(filepath.Separator))
		if len(parts) != 3 {
			return nil
		}
		tenant, machine, id := parts[0], parts[1], strings.TrimSuffix(parts[2], ".arb")
		if !security.ID(tenant) || !security.ID(machine) || !security.ID(id) {
			return nil
		}
		meta, err := b.metadata(filepath.Dir(path), tenant, machine, id)
		if err == nil {
			err = visit(path, meta)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			failures = errors.Join(failures, err)
		}
		return nil
	})
	return errors.Join(failures, walk)
}
