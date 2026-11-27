//go:build !linux

package protocol

import (
	"errors"
	"net"
)

func ListenVSock(uint32) (net.Listener, error) { return nil, errors.New("vsock requires Linux") }
