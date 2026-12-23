package runisolation

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRunRequiresInitMelonModule(t *testing.T) {
	webDir := filepath.Join("..")
	cmd := exec.Command("go", "test", "-tags", "moduleinit", "-count=1", "-timeout", "120s", "-run", "^TestHttpServerRunRequiresInitMelonModule$", ".")
	cmd.Dir = webDir
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Run guard failed:\n%s", out)
	}
}

func TestInitModuleRequiresInitMelonModule(t *testing.T) {
	webDir := filepath.Join("..")
	cmd := exec.Command("go", "test", "-tags", "moduleinit", "-count=1", "-timeout", "120s", "-run", "^TestHttpServerInitModuleRequiresInitMelonModule$", ".")
	cmd.Dir = webDir
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("InitModule guard failed:\n%s", out)
	}
}

func TestInitModuleWithConfigTriggerRequiresInitMelonModule(t *testing.T) {
	webDir := filepath.Join("..")
	cmd := exec.Command("go", "test", "-tags", "moduleinit", "-count=1", "-timeout", "120s", "-run", "^TestHttpServerInitModuleWithConfigTriggerRequiresInitMelonModule$", ".")
	cmd.Dir = webDir
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("InitModuleWithConfigTrigger guard failed:\n%s", out)
	}
}

func TestInitMelonModuleRequiresAppConfigPath(t *testing.T) {
	webDir := filepath.Join("..")
	cmd := exec.Command("go", "test", "-tags", "moduleinit", "-count=1", "-timeout", "120s", "-run", "^TestInitMelonModuleRequiresAppConfigPath$", ".")
	cmd.Dir = webDir
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("AppConfigPath guard failed:\n%s", out)
	}
}
