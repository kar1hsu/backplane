package server

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"go.uber.org/zap"
)

type shutdownListener struct {
	net.Listener
	closed chan struct{}
}

func (l *shutdownListener) Close() error {
	err := l.Listener.Close()
	if err == nil {
		close(l.closed)
	}
	return err
}

// The application must finish handling requests before its Run returns and
// deferred cleanups start closing database and Redis connections.
func TestServeDrainsRequestsOnApplicationCancellation(t *testing.T) {
	socket, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listener := &shutdownListener{Listener: socket, closed: make(chan struct{})}
	started, finish := make(chan struct{}), make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-finish
		w.WriteHeader(http.StatusNoContent)
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- serve(ctx, listener, handler, zap.NewNop().Sugar()) }()

	client := &http.Client{Timeout: 5 * time.Second}
	result := make(chan error, 1)
	go func() {
		res, err := client.Get("http://" + listener.Addr().String())
		if err == nil {
			_ = res.Body.Close()
			if res.StatusCode != http.StatusNoContent {
				t.Errorf("unexpected status: %d", res.StatusCode)
			}
		}
		result <- err
	}()
	select {
	case <-started:
	case err := <-result:
		close(finish)
		t.Fatalf("request ended before reaching the handler: %v", err)
	}
	cancel()
	select {
	case <-listener.closed:
	case <-time.After(5 * time.Second):
		close(finish)
		t.Fatal("server kept accepting connections after cancellation")
	}
	select {
	case err := <-stopped:
		close(finish)
		t.Fatalf("serve returned with a request in flight: %v", err)
	default:
	}
	close(finish)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("HTTP server did not stop on its application context")
	}
}
