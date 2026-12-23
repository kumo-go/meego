package viewpathisolation

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Each view-path test adds paths and then calls InitMelonModule, which
// locks further AddViewPath calls. They cannot share one process.
func TestViewPathTestsInIsolation(t *testing.T) {
	webDir := filepath.Join("..")
	tests := []string{
		"TestTemplate",
		"TestRelativeTemplate",
		"TestTemplateLayout",
		"TestFsBinData",
		"TestAdditionalViewPaths",
	}
	for _, name := range tests {
		name := name
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command("go", "test", "-tags", "viewpath", "-count=1", "-timeout", "120s", "-run", "^"+name+"$", ".")
			cmd.Dir = webDir
			cmd.Env = os.Environ()
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s failed:\n%s", name, out)
			}
		})
	}
}
