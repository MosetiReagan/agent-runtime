package main

import (
	"context"
	"example.org/agent-runtime/internal/execution"
	"example.org/agent-runtime/pkg/protocol"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	tokenFile := flag.String("token-file", "/etc/agent-runtime/token", "root-only per-machine boot credential")
	root := flag.String("file-root", "/workspace", "guest file API root")
	flag.Parse()
	b, e := os.ReadFile(*tokenFile)
	if e != nil {
		slog.Error("credential read failed")
		os.Exit(1)
	}
	token := strings.TrimSpace(string(b))
	if len(token) < 32 {
		slog.Error("invalid credential")
		os.Exit(1)
	}
	if os.MkdirAll(*root, 0700) != nil {
		os.Exit(1)
	}
	l, e := protocol.ListenVSock(1024)
	if e != nil {
		slog.Error("vsock listen failed", "error", e)
		os.Exit(1)
	}
	server := &http.Server{Handler: execution.NewGuest(token, *root), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 310 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(c)
	}()
	if e = server.Serve(l); e != nil && e != http.ErrServerClosed {
		slog.Error("guest server failed", "error", e)
		os.Exit(1)
	}
}
