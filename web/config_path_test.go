//go:build !viewpath && !moduleinit

package web

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultAppConfigPathLoadsManifest(t *testing.T) {
	if AppConfigPath != "manifest/melon_app.toml" {
		t.Fatalf("AppConfigPath = %q, want manifest/melon_app.toml", AppConfigPath)
	}
	if _, err := os.Stat(filepath.Join("manifest", "melon_app.toml")); err != nil {
		t.Fatalf("default config file: %v", err)
	}
	if !configurationLoaded() {
		t.Fatal("configuration was not loaded")
	}
	if ApplicationConfig.Online() == nil {
		t.Fatal("Online() is nil after InitMelonModule")
	}
	name, st := ApplicationConfig.Online().GetString("app_name")
	if !st.Ok() {
		t.Fatalf("GetString(app_name) failed: %v", st)
	}
	if name != "meego" {
		t.Fatalf("app_name = %q, want meego", name)
	}
}
