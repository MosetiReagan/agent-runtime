package protocol

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
)

const (
	BootstrapArgument = "agent_runtime.bootstrap=1"
	BootstrapSize     = 4096
)

// Bootstrap is supplied by the host on a read-only block device for this boot.
type Bootstrap struct {
	Version       string        `json:"version"`
	Token         string        `json:"token"`
	GrowRoot      bool          `json:"grow_root,omitempty"`
	Network       *GuestNetwork `json:"network,omitempty"`
	RotatingToken bool          `json:"rotating_token,omitempty"`
}

type GuestNetwork struct {
	Address string `json:"address"`
	Gateway string `json:"gateway"`
	MAC     string `json:"mac"`
	DNS     string `json:"dns,omitempty"`
}

func (b Bootstrap) valid() bool {
	decoded, err := hex.DecodeString(b.Token)
	return err == nil && len(decoded) == 32 && b.Version == Version
}

func (b Bootstrap) Encode() ([]byte, error) {
	if !b.valid() {
		return nil, errors.New("invalid guest bootstrap")
	}
	payload, err := json.Marshal(b)
	if err != nil || len(payload) > BootstrapSize {
		return nil, errors.New("guest bootstrap exceeds block size")
	}
	block := make([]byte, BootstrapSize)
	copy(block, payload)
	return block, nil
}

func ReadBootstrap(r io.Reader) (Bootstrap, error) {
	var block [BootstrapSize]byte
	var b Bootstrap
	if _, err := io.ReadFull(r, block[:]); err != nil {
		return b, err
	}
	d := json.NewDecoder(bytes.NewReader(bytes.TrimRight(block[:], "\x00")))
	d.DisallowUnknownFields()
	if err := d.Decode(&b); err != nil || !b.valid() || d.Decode(new(any)) != io.EOF {
		return Bootstrap{}, errors.New("invalid guest bootstrap")
	}
	return b, nil
}
