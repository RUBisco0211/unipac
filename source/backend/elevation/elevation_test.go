package elevation

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func TestAskpassServerCloseUnblocksStalledConn(t *testing.T) {
	srv, err := startAskpass(context.Background(), elevationConfig{
		base: Request{Package: "docker"},
		handler: func(_ context.Context, _ Request) (string, error) {
			return "secret", nil
		},
	})
	if err != nil {
		t.Fatalf("startAskpass: %v", err)
	}

	// Open a peer connection and never send a newline, simulating a stalled client.
	conn, err := net.Dial("unix", filepath.Join(srv.dir, "askpass.sock"))
	if err != nil {
		srv.Close()
		t.Fatalf("dial unix: %v", err)
	}
	defer func() { _ = conn.Close() }()

	done := make(chan struct{})
	go func() {
		srv.Close()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("askpassServer.Close hung on a stalled client connection")
	}
}

func TestRequestAskpassRejectsWrongToken(t *testing.T) {
	srv, err := startAskpass(context.Background(), elevationConfig{
		base: Request{Package: "docker"},
		handler: func(_ context.Context, _ Request) (string, error) {
			return "top-secret", nil
		},
	})
	if err != nil {
		t.Fatalf("startAskpass: %v", err)
	}
	defer srv.Close()

	sockPath := filepath.Join(srv.dir, "askpass.sock")
	if _, err := requestAskpass(sockPath, "wrong-token", "Password:"); !errors.Is(err, ErrCancelled) {
		t.Fatalf("err = %v, want ErrCancelled", err)
	}
}

func TestClearNilContext(t *testing.T) {
	ctx := Clear(nil)
	if ctx == nil {
		t.Fatal("Clear(nil) returned nil")
	}
	if Has(ctx) {
		t.Fatal("Clear(nil) unexpectedly has elevation handler")
	}
}
