package artifacts

import (
	"crypto/ed25519"
	"errors"
	"io"
	"os"
	"strings"
)

const signatureDomain = "agent-runtime artifact manifest v1\x00"

func manifestBytes(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxManifestBytes {
		return nil, errors.New("invalid artifact manifest file")
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxManifestBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxManifestBytes {
		return nil, errors.New("manifest exceeds 1 MiB")
	}
	return data, nil
}

func Sign(path string, key ed25519.PrivateKey) ([]byte, error) {
	if len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid publisher signing key")
	}
	data, err := manifestBytes(path)
	if err != nil {
		return nil, err
	}
	m, err := Decode(strings.NewReader(string(data)))
	if err != nil {
		return nil, err
	}
	if Verify(m).Status != "VERIFIED" {
		return nil, errors.New("artifact content verification failed before signing")
	}
	return ed25519.Sign(key, append([]byte(signatureDomain), data...)), nil
}

func ReadSigned(path string, signature []byte, key ed25519.PublicKey) (Manifest, error) {
	data, err := manifestBytes(path)
	if err != nil {
		return Manifest{}, err
	}
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, append([]byte(signatureDomain), data...), signature) {
		return Manifest{}, errors.New("artifact manifest publisher signature did not verify")
	}
	return Decode(strings.NewReader(string(data)))
}
