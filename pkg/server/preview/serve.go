package preview

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"time"

	core "github.com/alswl/mind-forge/pkg/services/preview"
)

const DefaultAddress = "127.0.0.1:0"

func Serve(ctx context.Context, address string, source *core.Source, announce func(string) error) error {
	return serveLocal(ctx, address, func(host, prefix string) http.Handler {
		return api{source: source, host: host, prefix: prefix}
	}, announce)
}

func serveLocal(ctx context.Context, address string, handler func(host, prefix string) http.Handler, announce func(string) error) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("preview listen address: %w", err)
	}
	if host == "localhost" {
		host = "127.0.0.1"
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsLoopback() || ip.Zone() != "" {
		return fmt.Errorf("preview listen host %q must be loopback", host)
	}
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return fmt.Errorf("listen for preview: %w", err)
	}
	defer listener.Close()
	host = listener.Addr().String()
	prefix := "/" + rand.Text() + "/"
	server := &http.Server{
		Handler: handler(host, prefix),
		// Expire browser preconnections before the graceful shutdown deadline.
		ReadHeaderTimeout: 2 * time.Second,
		IdleTimeout:       30 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	if err := announce("http://" + host + prefix); err != nil {
		return err
	}
	shutdown := make(chan error, 1)
	stop := context.AfterFunc(ctx, func() {
		deadline, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := server.Shutdown(deadline)
		if errors.Is(err, context.DeadlineExceeded) {
			// Requests are read-only and their contexts are already cancelled.
			err = server.Close()
		} else if err != nil {
			err = errors.Join(err, server.Close())
		}
		shutdown <- err
	})
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	if !stop() {
		err = errors.Join(err, <-shutdown)
	}
	return err
}
