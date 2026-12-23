//go:build moduleinit

package web

import (
	"testing"
)

// TestHttpServerRunRequiresInitMelonModule checks that Run fails fast
// when the caller skipped the explicit InitMelonModule step.
func TestHttpServerRunRequiresInitMelonModule(t *testing.T) {
	defer func() {
		rec := recover()
		if rec == nil {
			t.Fatal("expected panic when Run is called before InitMelonModule")
		}
	}()

	app := NewHttpServerWithCfg(testConfig())
	app.Cfg.Listen.EnableHTTP = true
	app.Cfg.Listen.EnableHTTPS = false
	app.Cfg.Listen.EnableAdmin = false
	app.Cfg.Listen.Graceful = false
	app.Run("")
}
