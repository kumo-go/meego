package testutil

import (
	"os"
	"testing"
)

// IntegrationEnabled reports whether integration tests should run.
func IntegrationEnabled() bool {
	return os.Getenv("MEEGO_INTEGRATION") == "1"
}

// RequireIntegration skips the test unless MEEGO_INTEGRATION=1.
func RequireIntegration(t *testing.T) {
	t.Helper()
	if !IntegrationEnabled() {
		t.Skip("integration test skipped; set MEEGO_INTEGRATION=1 to enable")
	}
}
