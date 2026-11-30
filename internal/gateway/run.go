package gateway

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/MosetiReagan/runstead/internal/relay"
	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/internal/server"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

type Config struct {
	Socket            string `json:"socket"`
	Supervisor        string `json:"supervisor_socket"`
	Listen            string `json:"listen,omitempty"`
	TLSCertificate    string `json:"tls_certificate,omitempty"`
	TLSKey            string `json:"tls_key,omitempty"`
	SocketGroupAccess bool   `json:"socket_group_access,omitempty"`
}

func Main(args []string) int {
	flags := flag.NewFlagSet("runtime --api", flag.ContinueOnError)
	path := flags.String("config", "/etc/agent-runtime/api.json", "protected gateway configuration")
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		return 2
	}
	if os.Geteuid() == 0 {
		slog.Error("the runtime API gateway requires an unprivileged service account")
		return 1
	}
	c, err := readConfig(*path)
	if err != nil {
		slog.Error("runtime gateway configuration", "error", err)
		return 1
	}
	if err := serve(c); err != nil {
		slog.Error("runtime gateway", "error", err)
		return 1
	}
	return 0
}

func readConfig(path string) (Config, error) {
	var c Config
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != 0 {
		return c, errors.New("gateway configuration must be root-owned and protected")
	}
	d := json.NewDecoder(io.LimitReader(f, 64<<10))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF || !socketPath(c.Socket) ||
		!socketPath(c.Supervisor) || c.Socket == c.Supervisor {
		return c, errors.New("invalid gateway configuration")
	}
	if c.Listen != "" {
		if !filepath.IsAbs(c.TLSCertificate) || !filepath.IsAbs(c.TLSKey) {
			return c, errors.New("a hosted gateway listener requires a TLS key and certificate")
		}
	} else if c.TLSCertificate != "" || c.TLSKey != "" {
		return c, errors.New("TLS requires a hosted listener address")
	}
	return c, nil
}

func socketPath(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path
}

func serve(c Config) error {
	unix, err := server.ListenPrivateUnix(c.Socket)
	if err != nil {
		return err
	}
	defer unix.Close()
	if c.SocketGroupAccess {
		parent := filepath.Dir(c.Socket)
		info, err := os.Stat(parent)
		if err != nil || (info.Mode().Perm() != 0700 && info.Mode().Perm() != 0750) {
			return errors.New("group-access gateway requires a dedicated 0700 or 0750 socket directory")
		}
		if err := os.Chmod(c.Socket, 0660); err != nil {
			return err
		}
		if err := os.Chmod(parent, 0750); err != nil {
			return err
		}
	}
	transport := &http.Transport{
		ResponseHeaderTimeout: 5 * time.Minute,
		IdleConnTimeout:       90 * time.Second,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			dialer := net.Dialer{Timeout: 3 * time.Second}
			raw, err := dialer.DialContext(ctx, "unix", c.Supervisor)
			if err != nil {
				return nil, err
			}
			conn := raw.(*net.UnixConn)
			uid, err := server.PeerUID(conn)
			if err != nil || uid != 0 {
				conn.Close()
				return nil, errors.New("supervisor socket peer must be root")
			}
			return conn, nil
		},
	}
	defer transport.CloseIdleConnections()
	local := gatewayHTTP(transport, false)
	var remote *http.Server
	var network net.Listener
	if c.Listen != "" {
		pair, err := tls.LoadX509KeyPair(c.TLSCertificate, c.TLSKey)
		if err != nil {
			return err
		}
		network, err = net.Listen("tcp", c.Listen)
		if err != nil {
			return err
		}
		defer network.Close()
		remote = gatewayHTTP(transport, true)
		remote.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	exited := make(chan error, 2)
	go func() { exited <- local.Serve(unix) }()
	if remote != nil {
		go func() { exited <- remote.ServeTLS(network, "", "") }()
	}
	var result error
	select {
	case <-ctx.Done():
	case result = <-exited:
	}
	deadline, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := local.Shutdown(deadline); err != nil {
		_ = local.Close()
	}
	if remote != nil {
		if err := remote.Shutdown(deadline); err != nil {
			_ = remote.Close()
		}
	}
	if errors.Is(result, http.ErrServerClosed) {
		return nil
	}
	return result
}

func gatewayHTTP(transport http.RoundTripper, hosted bool) *http.Server {
	proxy := &httputil.ReverseProxy{
		Transport: transport, FlushInterval: -1,
		Rewrite: func(request *httputil.ProxyRequest) {
			request.Out.URL.Scheme, request.Out.URL.Host, request.Out.Host = "http", "supervisor", "supervisor"
			request.Out.URL.RawQuery = request.In.URL.RawQuery
			request.Out.Header = make(http.Header)
			for _, name := range []string{"Content-Type", "Accept", "Traceparent"} {
				copyHeader(request.Out.Header, request.In.Header, name)
			}
			if hosted {
				copyHeader(request.Out.Header, request.In.Header, relay.Header)
			} else {
				copyHeader(request.Out.Header, request.In.Header, "Authorization")
				copyHeader(request.Out.Header, request.In.Header, "Idempotency-Key")
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			gatewayError(w, http.StatusBadGateway, "SUPERVISOR_UNAVAILABLE", "supervisor unavailable")
		},
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hosted {
			headers := r.Header.Values(relay.Header)
			if relay.Machine(r.Method, r.URL) == "" || len(headers) != 1 || len(headers[0]) > 16<<10 {
				gatewayError(w, http.StatusNotFound, "NOT_FOUND", "not found")
				return
			}
		} else if !strings.HasPrefix(r.URL.Path, "/v1/") && r.URL.Path != "/metrics" {
			gatewayError(w, http.StatusNotFound, "NOT_FOUND", "not found")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, protocol.MaxBody)
		proxy.ServeHTTP(w, r)
	})
	return &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 330 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
}

func gatewayError(w http.ResponseWriter, status int, code, message string) {
	id, _ := security.RandomID()
	w.Header().Set("X-Request-ID", id)
	w.Header().Set("Cache-Control", "no-store")
	protocol.JSON(w, status, api.Error{Code: code, Message: message, RequestID: id})
}

func copyHeader(dst, src http.Header, name string) {
	if values := src.Values(name); len(values) > 0 {
		dst[http.CanonicalHeaderKey(name)] = append([]string(nil), values...)
	}
}
