package prometheus

import (
	"os"
	"testing"

	"github.com/kumo-go/melon/web"
)

func TestMain(m *testing.M) {
	web.InitMelonModule()
	os.Exit(m.Run())
}
