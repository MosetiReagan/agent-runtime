package security

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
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
