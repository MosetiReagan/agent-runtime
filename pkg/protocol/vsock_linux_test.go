//go:build linux

package protocol

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func fileSocketPair(t *testing.T) (*vsockConn, net.Conn) {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_NONBLOCK|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	server := &vsockConn{File: os.NewFile(uintptr(fds[0]), "file-socket"), local: vsockAddr{anyCID, 1024}, remote: vsockAddr{hostCID, 1024}}
	file := os.NewFile(uintptr(fds[1]), "peer-socket")
	client, err := net.FileConn(file)
	file.Close()
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close(); client.Close() })
	return server, client
}

func TestVSockDeadlineErrorsImplementNetError(t *testing.T) {
	for _, op := range []string{"read", "write"} {
		t.Run(op, func(t *testing.T) {
			conn, _ := fileSocketPair(t)
			if err := conn.SetDeadline(time.Now().Add(-time.Second)); err != nil {
				t.Fatal(err)
			}
			var err error
			if op == "read" {
				_, err = conn.Read(make([]byte, 1))
			} else {
				_, err = conn.Write([]byte("x"))
			}
			if timeout, ok := err.(net.Error); !ok || !timeout.Timeout() {
				t.Fatalf("%s deadline must return net.Error with Timeout=true; got %T: %v", op, err, err)
			}
		})
	}
}

type fileSocketListener struct {
	conn net.Conn
	done chan struct{}
	once sync.Once
}

func (l *fileSocketListener) Accept() (net.Conn, error) {
	if l.conn != nil {
		conn := l.conn
		l.conn = nil
		return conn, nil
	}
	<-l.done
	return nil, net.ErrClosed
}

func (l *fileSocketListener) Close() error   { l.once.Do(func() { close(l.done) }); return nil }
func (l *fileSocketListener) Addr() net.Addr { return vsockAddr{anyCID, 1024} }

func TestVSockHTTPReusePreservesStreamingContext(t *testing.T) {
	conn, peer := fileSocketPair(t)
	listener := &fileSocketListener{conn: conn, done: make(chan struct{})}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			io.Copy(io.Discard, r.Body)
			io.WriteString(w, "started")
			return
		}
		// Wait for the background disconnect read; a prior request's aborted
		// read must not have cancelled this connection's context.
		select {
		case <-r.Context().Done():
			return
		case <-time.After(10 * time.Millisecond):
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		io.WriteString(w, "{\"type\":\"exit\",\"exit_code\":0}\n")
		w.(http.Flusher).Flush()
	})}
	done := make(chan struct{})
	go func() { defer close(done); server.Serve(listener) }()
	t.Cleanup(func() { server.Close(); <-done })
	dials := 0
	transport := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		dials++
		return peer, nil
	}}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	for i := 0; i < 3; i++ {
		for _, method := range []string{http.MethodPost, http.MethodGet} {
			request, err := http.NewRequest(method, "http://guest/execution", strings.NewReader("command"))
			if err != nil {
				t.Fatal(err)
			}
			response, err := client.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(response.Body)
			response.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if method == http.MethodGet && !strings.Contains(string(body), "\"type\":\"exit\"") {
				t.Fatalf("request %d lost the exit event on the reused connection: %q", i, body)
			}
		}
	}
	if dials != 1 {
		t.Fatalf("expected one reused connection, got %d dials", dials)
	}
}
