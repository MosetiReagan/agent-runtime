package server

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func ListenPrivateUnix(path string) (*net.UnixListener, error) {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(parent)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0022 != 0 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
		return nil, errors.New("socket directory must be owned by the service user and protected against changes")
	}
	info, err = os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSocket == 0 || int(info.Sys().(*syscall.Stat_t).Uid) != os.Geteuid() {
			return nil, errors.New("cannot replace an unowned socket path")
		}
		conn, err := net.DialTimeout("unix", path, time.Second)
		if err == nil {
			conn.Close()
			return nil, errors.New("runtime socket is already active")
		}
		if !errors.Is(err, syscall.ECONNREFUSED) {
			return nil, err
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0600); err != nil {
		listener.Close()
		return nil, err
	}
	return listener, nil
}

// ListenGatewayUnix admits only the explicitly configured unprivileged gateway
// account. The socket directory remains writable by the supervisor alone.
func ListenGatewayUnix(path string, uid, gid int) (net.Listener, error) {
	if os.Geteuid() != 0 || uid < 1 || gid < 1 {
		return nil, errors.New("gateway socket requires root and a dedicated gateway account")
	}
	listener, err := ListenPrivateUnix(path)
	if err != nil {
		return nil, err
	}
	parent := filepath.Dir(path)
	info, err := os.Lstat(parent)
	if err == nil && info.Mode().Perm() != 0700 && info.Mode().Perm() != 0750 {
		err = errors.New("gateway socket needs a dedicated 0700 or 0750 directory")
	}
	if err == nil {
		err = os.Chown(parent, 0, gid)
	}
	if err == nil {
		err = os.Chmod(parent, 0750)
	}
	if err == nil {
		err = os.Chown(path, 0, gid)
	}
	if err == nil {
		err = os.Chmod(path, 0660)
	}
	if err != nil {
		listener.Close()
		return nil, err
	}
	return &gatewayListener{UnixListener: listener, uid: uid}, nil
}

type gatewayListener struct {
	*net.UnixListener
	uid int
}

func (l *gatewayListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.AcceptUnix()
		if err != nil {
			return nil, err
		}
		uid, err := PeerUID(conn)
		if err == nil && uid == l.uid {
			return conn, nil
		}
		conn.Close()
	}
}

func PeerUID(conn *net.UnixConn) (int, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var creds *syscall.Ucred
	var readErr error
	if err := raw.Control(func(fd uintptr) {
		creds, readErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return 0, err
	}
	if readErr != nil {
		return 0, readErr
	}
	return int(creds.Uid), nil
}
