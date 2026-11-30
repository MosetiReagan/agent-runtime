package main

import (
	"context"
	"errors"
	"flag"
	"github.com/MosetiReagan/runstead/internal/execution"
	"github.com/MosetiReagan/runstead/pkg/protocol"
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
	bootstrapDevice := flag.String("bootstrap-device", "/dev/vdb", "read-only bootstrap block device")
	root := flag.String("file-root", "/workspace", "guest file API root")
	workload := flag.String("workload-user", "", "unprivileged guest execution account")
	growRoot := flag.Bool(execution.GrowRootFlag, false, "grow the mounted guest filesystem and exit")
	flag.Parse()
	if *growRoot {
		if err := execution.ResizeMountedRoot(); err != nil {
			slog.Error("grow mounted guest filesystem", "error", err)
			os.Exit(1)
		}
		return
	}
	bootstrap, e := loadBootstrap(*bootstrapDevice, *tokenFile)
	if e != nil {
		slog.Error("credential read failed")
		os.Exit(1)
	}
	if bootstrap.GrowRoot {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := execution.GrowRootFilesystem(ctx)
		cancel()
		if err != nil {
			slog.Error("guest filesystem resize failed", "error", err)
			os.Exit(1)
		}
	}
	if bootstrap.Network != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := configureNetwork(ctx, bootstrap.Network)
		cancel()
		if err != nil {
			slog.Error("guest networking failed", "error", err)
			os.Exit(1)
		}
	}
	if os.MkdirAll(*root, 0700) != nil {
		os.Exit(1)
	}
	identity, e := execution.LookupIdentity(*workload)
	if e != nil {
		slog.Error("guest workload identity", "error", e)
		os.Exit(1)
	}
	guest, e := execution.NewGuest(bootstrap.Token, *root, bootstrap.RotatingToken, identity)
	if e != nil {
		slog.Error("open workspace", "error", e)
		os.Exit(1)
	}
	defer guest.Close()
	l, e := protocol.ListenVSock(1024)
	if e != nil {
		slog.Error("vsock listen failed", "error", e)
		os.Exit(1)
	}
	server := &http.Server{Handler: guest, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 310 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(c); err != nil {
			_ = server.Close()
		}
	}()
	e = server.Serve(l)
	if ctx.Err() != nil {
		<-shutdownDone
	}
	if e != nil && !errors.Is(e, http.ErrServerClosed) {
		slog.Error("guest server failed", "error", e)
		os.Exit(1)
	}
}

func loadBootstrap(device, legacyToken string) (protocol.Bootstrap, error) {
	cmdline, err := os.ReadFile("/proc/cmdline")
	if err != nil {
		return protocol.Bootstrap{}, err
	}
	for _, arg := range strings.Fields(string(cmdline)) {
		if arg == protocol.BootstrapArgument {
			file, err := os.Open(device)
			if err != nil {
				return protocol.Bootstrap{}, err
			}
			defer file.Close()
			return protocol.ReadBootstrap(file)
		}
	}
	data, err := os.ReadFile(legacyToken)
	if err != nil {
		return protocol.Bootstrap{}, err
	}
	token := strings.TrimSpace(string(data))
	if len(token) < 32 {
		return protocol.Bootstrap{}, errors.New("invalid boot credential")
	}
	return protocol.Bootstrap{Token: token}, nil
}
