//go:build moduleinit

package web

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"
)

// TestHttpServerRunDoesNotStartModules starts the real HttpServer.Run entry.
// It runs in its own process so the view-path lock and the listener stay out of other tests.
func TestHttpServerRunDoesNotStartModules(t *testing.T) {
	called := false
	if err := InitializeModules(&bootModule{name: "run-check", init: func() error {
		called = true
		return nil
	}}); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}

	app := NewHttpServerWithCfg(testConfig())
	app.Cfg.Listen.EnableHTTP = true
	app.Cfg.Listen.EnableHTTPS = false
	app.Cfg.Listen.EnableAdmin = false
	app.Cfg.Listen.Graceful = false
	app.Cfg.Listen.HTTPAddr = "127.0.0.1"
	app.Cfg.Listen.HTTPPort = port

	done := make(chan struct{})
	go func() {
		defer close(done)
		app.Run("")
	}()

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	deadline := time.Now().Add(5 * time.Second)
	up := false
	for time.Now().Before(deadline) {
		conn, dialErr := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if dialErr == nil {
			conn.Close()
			up = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !up {
		t.Fatal("HTTP server did not start")
	}
	if called {
		t.Fatal("HTTP Run initialized a module")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := app.Server.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("HTTP server did not exit")
	}
	if called {
		t.Fatal("HTTP Run initialized a module")
	}
}
