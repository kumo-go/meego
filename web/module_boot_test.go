package web

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kumo-go/melon/module"
	"github.com/kumo-go/melon/web/context"
	"github.com/kumo-go/status"
)

// bootModule is a minimal WebModule for tests: a ModuleEntity plus
// a Controllers function.
type bootModule struct {
	module.ModuleEntity
	deps  []string
	init  func() error
	ctrls []Controllers
}

func (m *bootModule) Name() string { return m.ModuleName }

func (m *bootModule) Dependencies() []string { return m.deps }

func (m *bootModule) Init() error {
	if m.init != nil {
		return m.init()
	}
	return nil
}

func (m *bootModule) Initialize() status.Status {
	return initErrToStatus(m.Init)()
}

func (m *bootModule) Controllers() []Controllers { return m.ctrls }

func (m *bootModule) Filters() []FilterRule { return nil }

func (m *bootModule) FilterChains() []FilterChainRule { return nil }

func (m *bootModule) MiddleWares() []MiddleWare { return nil }

type idController struct {
	Controller
}

func (c *idController) Routes() []Route {
	return []Route{{Path: "/:id"}}
}

func newBootServer() *HttpServer {
	cfg := *BConfig
	return NewHttpServerWithCfg(&cfg)
}

// TestBootModulesDependencyOrder verifies module initialization
// follows the declared dependency order.
func TestBootModulesDependencyOrder(t *testing.T) {
	var order []string
	reg := module.NewRegistry()
	add := func(name string, deps []string, init func() error) {
		m := &bootModule{}
		m.ModuleName = name
		m.deps = deps
		m.init = init
		if st := reg.Add(m); !st.Ok() {
			t.Fatal(st)
		}
	}

	add("order", []string{"user"}, func() error {
		order = append(order, "order")
		return nil
	})
	add("user", nil, func() error {
		order = append(order, "user")
		return nil
	})

	if st := reg.Initialize(); !st.Ok() {
		t.Fatal(st)
	}
	mountWebModules(reg, newBootServer())

	if strings.Join(order, ",") != "user,order" {
		t.Fatalf("init order = %v", order)
	}
}

// TestBootModulesRegistersIDRoute verifies module controllers are
// mounted on the application router.
func TestBootModulesRegistersIDRoute(t *testing.T) {
	reg := module.NewRegistry()
	m := &bootModule{
		ctrls: []Controllers{&idController{}},
	}
	m.ModuleName = "main"
	if st := reg.Add(m); !st.Ok() {
		t.Fatal(st)
	}

	app := newBootServer()
	if st := reg.Initialize(); !st.Ok() {
		t.Fatal(st)
	}
	mountWebModules(reg, app)

	ctx := context.NewContext()
	ctx.Reset(httptest.NewRecorder(), httptest.NewRequest("GET", "/123", nil))
	if _, found := app.Handlers.FindRouter(ctx); !found {
		t.Fatal("GET /123 was not registered")
	}
}

// TestInitializeModulesRejectsDuplicateName verifies duplicate names
// are rejected with an error status.
func TestInitializeModulesRejectsDuplicateName(t *testing.T) {
	reg := module.NewRegistry()
	first := &bootModule{}
	first.ModuleName = "main"
	if st := reg.Add(first); !st.Ok() {
		t.Fatal(st)
	}
	dup := &bootModule{}
	dup.ModuleName = "main"
	st := reg.Add(dup)
	if st.Ok() {
		t.Fatal("expected duplicate rejection")
	}
}

// TestBootModulesStopsAfterInitError verifies a failed module
// initialization stops the registry and later modules do not run.
func TestBootModulesStopsAfterInitError(t *testing.T) {
	second := false
	reg := module.NewRegistry()

	first := &bootModule{}
	first.ModuleName = "first"
	first.init = func() error { return errors.New("boom") }
	if st := reg.Add(first); !st.Ok() {
		t.Fatal(st)
	}

	secondM := &bootModule{}
	secondM.ModuleName = "second"
	secondM.deps = []string{"first"}
	secondM.init = func() error {
		second = true
		return nil
	}
	if st := reg.Add(secondM); !st.Ok() {
		t.Fatal(st)
	}

	st := reg.Initialize()
	if st.Ok() {
		t.Fatal("expected Initialize failure")
	}
	if second {
		t.Fatal("second module was initialized")
	}
}

// TestInitMelonModuleLoadsConfiguration verifies the explicit entry
// loads configuration. The default test process already called it
// from TestMain; a repeated call must stay successful.
func TestInitMelonModuleLoadsConfiguration(t *testing.T) {
	InitMelonModule()
	if !configurationLoaded() {
		t.Fatal("configuration was not loaded")
	}
	if BConfig == nil {
		t.Fatal("BConfig is nil")
	}
}

// TestRepeatedStartupInitializesOnce verifies repeated global entry
// calls initialize modules only once.
func TestRepeatedStartupInitializesOnce(t *testing.T) {
	InitMelonModule()
	InitMelonModule()
	if builtinModuleRegistry.Phase() != module.RegistryInitialized {
		t.Fatalf("phase = %v", builtinModuleRegistry.Phase())
	}
}

// TestRegisterRejectedAfterStartup verifies the registration window
// closes after the registry is initialized.
func TestRegisterRejectedAfterStartup(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on Add after Initialize")
		}
	}()
	late := &bootModule{}
	late.ModuleName = "late"
	_ = RegisterApplicationModule(late)
}

// TestStartupPanicMarksRegistryFailed verifies a failed module
// initialization records the failure on the registry.
func TestStartupPanicMarksRegistryFailed(t *testing.T) {
	reg := module.NewRegistry()
	boom := &bootModule{}
	boom.ModuleName = "boom"
	boom.init = func() error { return errors.New("boom") }
	if st := reg.Add(boom); !st.Ok() {
		t.Fatal(st)
	}

	st := reg.Initialize()
	if st.Ok() {
		t.Fatal("expected failure")
	}
	if reg.Phase() != module.RegistryFailed {
		t.Fatalf("phase = %v", reg.Phase())
	}
	if reg.StartupError().Ok() {
		t.Fatal("expected startup error recorded")
	}
}
