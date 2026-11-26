package server

import (
	"context"
	"fmt"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/kar1hsu/backplane/internal/app"
)

// Serve drains in-flight requests on SIGINT or SIGTERM before the caller closes
// its database and Redis connections.
func Serve(port int, handler http.Handler) error {
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	listenErr := make(chan error, 1)
	go func() {
		app.Log.Infof("HTTP server starting at %s", srv.Addr)
		listenErr <- srv.ListenAndServe()
	}()
	select {
	case err := <-listenErr:
		return err
	case <-ctx.Done():
	}

	app.Log.Info("shutting down HTTP server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
