//go:build linux

package protocol

import (
	"fmt"
	"io"
	"net"
	"os"
	"syscall"
	"unsafe"
)

const (
	afVSock = 40
	hostCID = 2
	anyCID  = ^uint32(0)
)

type sockaddrVM struct {
	Family   uint16
	Reserved uint16
	Port     uint32
	CID      uint32
	Zero     [4]byte
}

func ListenVSock(port uint32) (net.Listener, error) {
	fd, err := syscall.Socket(afVSock, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC|syscall.SOCK_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	addr := sockaddrVM{Family: afVSock, Port: port, CID: anyCID}
	_, _, errno := syscall.Syscall(syscall.SYS_BIND, uintptr(fd), uintptr(unsafe.Pointer(&addr)), unsafe.Sizeof(addr))
	if errno != 0 {
		syscall.Close(fd)
		return nil, errno
	}
	if err := syscall.Listen(fd, 64); err != nil {
		syscall.Close(fd)
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "vsock-listener")
	raw, err := file.SyscallConn()
	if err != nil {
		file.Close()
		return nil, err
	}
	return &vsockListener{file: file, raw: raw, addr: vsockAddr{anyCID, port}}, nil
}

type vsockListener struct {
	file *os.File
	raw  syscall.RawConn
	addr vsockAddr
}

func (l *vsockListener) Accept() (net.Conn, error) {
	for {
		var peer sockaddrVM
		var accepted uintptr
		var errno syscall.Errno
		err := l.raw.Read(func(fd uintptr) bool {
			for {
				size := uint32(unsafe.Sizeof(peer))
				accepted, _, errno = syscall.Syscall6(syscall.SYS_ACCEPT4, fd,
					uintptr(unsafe.Pointer(&peer)), uintptr(unsafe.Pointer(&size)),
					syscall.SOCK_NONBLOCK|syscall.SOCK_CLOEXEC, 0, 0)
				if errno != syscall.EINTR {
					return errno != syscall.EAGAIN
				}
			}
		})
		if err != nil {
			return nil, err
		}
		if errno != 0 {
			return nil, errno
		}
		if peer.Family != afVSock || peer.CID != hostCID {
			syscall.Close(int(accepted))
			continue
		}
		// os.File registers a nonblocking socket with Go's poller and supplies
		// deadlines. net.FileConn only accepts the socket families known to net.
		return &vsockConn{
			File:   os.NewFile(accepted, "vsock-connection"),
			local:  l.addr,
			remote: vsockAddr{peer.CID, peer.Port},
		}, nil
	}
}

func (l *vsockListener) Close() error   { return l.file.Close() }
func (l *vsockListener) Addr() net.Addr { return l.addr }

type vsockConn struct {
	*os.File
	local  vsockAddr
	remote vsockAddr
}

// net/http interrupts its background reads with a deadline between requests.
// os.File returns *os.PathError, which has Timeout but does not implement
// net.Error. Preserve the net.Conn error contract so an expected timeout does
// not cancel the connection context and every subsequent streaming request.
func (c *vsockConn) Read(p []byte) (int, error) {
	n, err := c.File.Read(p)
	if err != nil && err != io.EOF {
		err = &net.OpError{Op: "read", Net: "vsock", Source: c.local, Addr: c.remote, Err: err}
	}
	return n, err
}

func (c *vsockConn) Write(p []byte) (int, error) {
	n, err := c.File.Write(p)
	if err != nil {
		err = &net.OpError{Op: "write", Net: "vsock", Source: c.local, Addr: c.remote, Err: err}
	}
	return n, err
}

func (c *vsockConn) LocalAddr() net.Addr  { return c.local }
func (c *vsockConn) RemoteAddr() net.Addr { return c.remote }

type vsockAddr struct{ cid, port uint32 }

func (a vsockAddr) Network() string { return "vsock" }
func (a vsockAddr) String() string  { return fmt.Sprintf("%d:%d", a.cid, a.port) }
