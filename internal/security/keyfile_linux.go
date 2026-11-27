//go:build linux

package security

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// ReadKey snapshots fixed-length key material using a non-following open. Root
// and the daemon user are the only accepted owners. Public keys may be readable.
func ReadKey(path string, size int, private bool) ([]byte, error) {
	data, err := readKey(path, size, private)
	if err == nil && len(data) != size {
		return nil, errors.New("invalid key length")
	}
	return data, err
}

func readKey(path string, limit int, private bool) ([]byte, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("key path must be clean and absolute")
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "key file")
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > int64(limit) {
		return nil, errors.New("invalid key file size or type")
	}
	mode := os.FileMode(0022)
	if private {
		mode = 0077
	}
	owner := int(info.Sys().(*syscall.Stat_t).Uid)
	if (owner != 0 && owner != os.Geteuid()) || info.Mode().Perm()&mode != 0 {
		return nil, errors.New("key file is not protected")
	}
	data := make([]byte, int(info.Size()))
	if _, err := io.ReadFull(file, data); err != nil {
		return nil, err
	}
	return data, nil
}

func ReadEd25519Private(path string) (ed25519.PrivateKey, error) {
	data, err := readKey(path, 4096, true)
	if err != nil {
		return nil, err
	}
	if len(data) == ed25519.SeedSize {
		return ed25519.NewKeyFromSeed(data), nil
	}
	block, remainder := pem.Decode(data)
	if block == nil || len(remainder) != 0 {
		return nil, errors.New("invalid Ed25519 private key")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	private, ok := key.(ed25519.PrivateKey)
	if err != nil || !ok {
		return nil, errors.New("invalid Ed25519 private key")
	}
	return private, nil
}

func ReadEd25519Public(path string) (ed25519.PublicKey, error) {
	data, err := readKey(path, 4096, false)
	if err != nil {
		return nil, err
	}
	if len(data) == ed25519.PublicKeySize {
		return ed25519.PublicKey(data), nil
	}
	block, remainder := pem.Decode(data)
	if block == nil || len(remainder) != 0 {
		return nil, errors.New("invalid Ed25519 public key")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	public, ok := key.(ed25519.PublicKey)
	if err != nil || !ok {
		return nil, errors.New("invalid Ed25519 public key")
	}
	return public, nil
}
