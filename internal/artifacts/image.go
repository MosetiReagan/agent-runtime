package artifacts

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/MosetiReagan/runstead/internal/security"
)

type Image struct {
	ID           string `json:"id"`
	Organization string `json:"organization_id,omitempty"`
	Version      string `json:"version"`
	Architecture string `json:"architecture"`
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size_bytes"`
	Signature    string `json:"signature,omitempty"`
}

func (m Image) payload() ([]byte, error) {
	digest, err := hex.DecodeString(m.SHA256)
	if !security.ID(m.ID) || (m.Organization != "" && !security.ID(m.Organization)) ||
		m.Architecture != "linux/amd64" || !versionPattern.MatchString(m.Version) ||
		err != nil || len(digest) != sha256.Size || m.SHA256 != strings.ToLower(m.SHA256) ||
		m.Size < 1 || m.Size > 1<<40 {
		return nil, errors.New("invalid hosted image descriptor")
	}
	m.Signature = ""
	data, err := json.Marshal(m)
	return append([]byte("agent-runtime hosted filesystem image v1\x00"), data...), err
}

func (m *Image) Sign(key ed25519.PrivateKey) error {
	data, err := m.payload()
	if err != nil {
		return err
	}
	if len(key) != ed25519.PrivateKeySize {
		return errors.New("invalid image signing key")
	}
	m.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, data))
	return nil
}

func (m Image) Verify(key ed25519.PublicKey) error {
	data, err := m.payload()
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(m.Signature)
	if err != nil || len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, data, sig) {
		return errors.New("image publisher signature did not verify")
	}
	return nil
}

func (m Image) CopyVerified(out io.Writer, input io.Reader) error {
	sum := sha256.New()
	length, err := io.Copy(io.MultiWriter(out, sum), io.LimitReader(input, m.Size+1))
	if err != nil {
		return err
	}
	if length != m.Size || hex.EncodeToString(sum.Sum(nil)) != m.SHA256 {
		return errors.New("image size or SHA-256 digest did not verify")
	}
	return nil
}
