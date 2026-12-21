package runisolation

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRunDoesNotInitializeModules(t *testing.T) {
	webDir := filepath.Join("..")
	cmd := exec.Command("go", "test", "-tags", "moduleinit", "-count=1", "-timeout", "120s", "-run", "^TestInitBeforeHTTPRunDoesNotStartModules$", ".")
	cmd.Dir = webDir
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("HTTP startup initialized a module or failed:\n%s", out)
	}
}
