//go:build linux

package protocol

import (
	"errors"
	"net"
	"os"
	"syscall"
	"unsafe"
)

type sockaddrVM struct {
	Family   uint16
	Reserved uint16
	Port     uint32
	CID      uint32
	Zero     [4]byte
}

func ListenVSock(port uint32) (net.Listener, error) {
	fd, e := syscall.Socket(40, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if e != nil {
		return nil, e
	}
	a := sockaddrVM{Family: 40, Port: port, CID: ^uint32(0)}
	_, _, errno := syscall.Syscall(syscall.SYS_BIND, uintptr(fd), uintptr(unsafe.Pointer(&a)), unsafe.Sizeof(a))
	if errno != 0 {
		syscall.Close(fd)
		return nil, errno
	}
	if e = syscall.Listen(fd, 64); e != nil {
		syscall.Close(fd)
		return nil, e
	}
	return &vsockListener{fd: fd}, nil
}

type vsockListener struct{ fd int }

func (l *vsockListener) Accept() (net.Conn, error) {
	r, _, e := syscall.Syscall6(syscall.SYS_ACCEPT4, uintptr(l.fd), 0, 0, syscall.SOCK_CLOEXEC, 0, 0)
	if e != 0 {
		return nil, e
	}
	f := os.NewFile(r, "vsock")
	if f == nil {
		return nil, errors.New("invalid vsock descriptor")
	}
	c, err := net.FileConn(f)
	f.Close()
	return c, err
}
func (l *vsockListener) Close() error   { return syscall.Close(l.fd) }
func (l *vsockListener) Addr() net.Addr { return vsockAddr{} }

type vsockAddr struct{}

func (vsockAddr) Network() string { return "vsock" }
func (vsockAddr) String() string  { return "vsock:1024" }
