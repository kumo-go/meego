//go:build moduleinit

package web

import "testing"

// TestInitBeforeHTTPRunDoesNotStartModules runs in its own process.
// initBeforeHTTPRun locks view paths for that process, which is the real HTTP startup behavior.
func TestInitBeforeHTTPRunDoesNotStartModules(t *testing.T) {
	called := false
	if err := InitializeModules(&bootModule{name: "run-check", init: func() error {
		called = true
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	initBeforeHTTPRun()
	if called {
		t.Fatal("HTTP startup initialized a module")
	}
}
