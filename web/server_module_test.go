// Copyright (C) 2026 Kumo inc. and its affiliates. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//

//go:build !viewpath && !moduleinit

package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kumo-go/kconfig"
	"github.com/kumo-go/kconfig/identity"
	"github.com/kumo-go/melon/module"
	"github.com/kumo-go/melon/web/context"
	"github.com/kumo-go/status"
)

func newServerTestModule(name string) module.Module {
	m := module.NewModuleEntity().(*module.ModuleEntity)
	m.ModuleName = name
	return m
}

func TestHttpServerAddModuleBeforeInit(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	if st := app.AddModule(newServerTestModule("server-add")); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}
}

func TestHttpServerInitModuleThenAddPanics(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	if st := app.AddModule(newServerTestModule("server-init")); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}

	app.InitModule()
	cleanupRegisteredServer(t, app)
	app.InitModule()

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic when AddModule is called after InitModule")
		}
	}()
	_ = app.AddModule(newServerTestModule("server-late"))
}

func TestHttpServerFinalizeModule(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	if st := app.AddModule(newServerTestModule("server-finalize")); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}
	app.InitModule()
	cleanupRegisteredServer(t, app)
	if st := app.FinalizeModule(); !st.Ok() {
		t.Fatalf("FinalizeModule = %v", st)
	}
}

type mountWebModule struct {
	module.ModuleEntity
	ctrls  []Controllers
	rules  []FilterRule
	chains []FilterChainRule
	mws    []MiddleWare
}

func (m *mountWebModule) Controllers() []Controllers      { return m.ctrls }
func (m *mountWebModule) Filters() []FilterRule           { return m.rules }
func (m *mountWebModule) FilterChains() []FilterChainRule { return m.chains }
func (m *mountWebModule) MiddleWares() []MiddleWare       { return m.mws }

func newMountWebModule(name string) *mountWebModule {
	m := &mountWebModule{}
	m.ModuleName = name
	m.ModuleType = WebType
	return m
}

func TestInitModuleMountsRoutesOnOwningServer(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	other := NewHttpServerWithCfg(testConfig())
	m := newMountWebModule("mount-route")
	m.ctrls = []Controllers{&idController{}}
	if st := app.AddModule(m); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}

	app.InitModule()
	cleanupRegisteredServer(t, app)
	app.InitModule()

	ctx := context.NewContext()
	ctx.Reset(httptest.NewRecorder(), httptest.NewRequest("GET", "/123", nil))
	if _, found := app.Handlers.FindRouter(ctx); !found {
		t.Fatal("GET /123 was not registered on the owning server")
	}
	if _, found := other.Handlers.FindRouter(ctx); found {
		t.Fatal("GET /123 leaked onto another server")
	}
}

func TestInitMelonModuleDoesNotMountServerRoutes(t *testing.T) {
	ctx := context.NewContext()
	ctx.Reset(httptest.NewRecorder(), httptest.NewRequest("GET", "/123", nil))
	if _, found := MelonApp().Handlers.FindRouter(ctx); found {
		t.Fatal("InitMelonModule mounted a server module route onto MelonApp")
	}
}

func TestInitModuleMountsFiltersAndChains(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	app.Get("/filter-mod", func(ctx *context.Context) {
		_ = ctx.Output.Body([]byte("ok"))
	})

	m := newMountWebModule("mount-filter")
	m.rules = []FilterRule{{
		Pattern: "/filter-mod",
		Pos:     BeforeRouter,
		Filter: func(ctx *context.Context) {
			ctx.Output.Header("filter", "rule")
		},
	}}
	m.chains = []FilterChainRule{{
		Pattern: "/*",
		Chain: func(next FilterFunc) FilterFunc {
			return func(ctx *context.Context) {
				ctx.Output.Header("chain", "rule")
				next(ctx)
			}
		},
	}}
	if st := app.AddModule(m); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}

	app.InitModule()
	cleanupRegisteredServer(t, app)
	app.Handlers.Init()

	r, _ := http.NewRequest(http.MethodGet, "/filter-mod", nil)
	w := httptest.NewRecorder()
	app.Handlers.ServeHTTP(w, r)
	if w.Header().Get("filter") != "rule" {
		t.Fatalf("filter header = %q", w.Header().Get("filter"))
	}
	if w.Header().Get("chain") != "rule" {
		t.Fatalf("chain header = %q", w.Header().Get("chain"))
	}
}

func TestInitModuleSkipsEmptyFilterLists(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	app.Get("/empty-mod", func(ctx *context.Context) {
		_ = ctx.Output.Body([]byte("ok"))
	})
	if st := app.AddModule(newMountWebModule("empty-lists")); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}

	app.InitModule()
	cleanupRegisteredServer(t, app)
	app.Handlers.Init()

	r, _ := http.NewRequest(http.MethodGet, "/empty-mod", nil)
	w := httptest.NewRecorder()
	app.Handlers.ServeHTTP(w, r)
	if w.Header().Get("filter") != "" || w.Header().Get("chain") != "" {
		t.Fatalf("empty lists installed filters: filter=%q chain=%q",
			w.Header().Get("filter"), w.Header().Get("chain"))
	}
}

func TestHttpServerRunRequiresInitModule(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic when Run is called before InitModule")
		}
	}()

	app := NewHttpServerWithCfg(testConfig())
	app.Cfg.Listen.EnableHTTP = true
	app.Cfg.Listen.EnableHTTPS = false
	app.Cfg.Listen.EnableAdmin = false
	app.Cfg.Listen.Graceful = false
	app.Run("")
}

func TestRegisterAdminDoesNotInitOrRun(t *testing.T) {
	oldAdmin := BConfig.Listen.EnableAdmin
	oldApp := melonAdminApp
	BConfig.Listen.EnableAdmin = true
	melonAdminApp = nil
	defer func() {
		BConfig.Listen.EnableAdmin = oldAdmin
		melonAdminApp = oldApp
	}()

	if err := registerAdmin(); err != nil {
		t.Fatal(err)
	}
	if melonAdminApp == nil {
		t.Fatal("registerAdmin did not create the admin server")
	}
	if melonAdminApp.registry.Phase() != module.RegistryPrepare {
		t.Fatalf("admin registry phase = %v, want Prepare", melonAdminApp.registry.Phase())
	}

	melonAdminApp.InitModuleWithConfigTrigger()
	t.Cleanup(func() {
		unregisterApplicationConfigTrigger(melonAdminApp)
	})
	if melonAdminApp.registry.Phase() != module.RegistryInitialized {
		t.Fatalf("admin registry phase = %v, want Initialized", melonAdminApp.registry.Phase())
	}
	if st := melonAdminApp.ChangeValidate(ApplicationConfig.Background(), ApplicationConfig.Online()); !st.Ok() {
		t.Fatalf("admin ChangeValidate = %v, want allow updates", st)
	}
}

func serveWithModuleAndRunMiddleWares(app *HttpServer, runMWs []MiddleWare, path string) *httptest.ResponseRecorder {
	app.Handlers.Init()
	handler := wrapHandler(app.Handlers, app.moduleMiddleWares)
	handler = wrapHandler(handler, runMWs)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestInitModuleMountsMiddleWares(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	app.Get("/mw-mod", func(ctx *context.Context) {
		_ = ctx.Output.Body([]byte("ok"))
	})

	m := newMountWebModule("mount-mw")
	m.mws = []MiddleWare{
		func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("mw", "module")
				next.ServeHTTP(w, r)
			})
		},
	}
	if st := app.AddModule(m); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}
	app.InitModule()
	cleanupRegisteredServer(t, app)

	w := serveWithModuleAndRunMiddleWares(app, nil, "/mw-mod")
	if w.Header().Get("mw") != "module" {
		t.Fatalf("mw header = %q", w.Header().Get("mw"))
	}
}

func TestInitModuleSkipsEmptyMiddleWares(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	if st := app.AddModule(newMountWebModule("empty-mw")); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}
	app.InitModule()
	cleanupRegisteredServer(t, app)
	if len(app.moduleMiddleWares) != 0 {
		t.Fatalf("moduleMiddleWares = %d, want 0", len(app.moduleMiddleWares))
	}
}

func TestModuleMiddleWareDependencyOrder(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	app.Get("/mw-order", func(ctx *context.Context) {
		_ = ctx.Output.Body([]byte("ok"))
	})

	var order []string
	first := newMountWebModule("mw-a")
	first.mws = []MiddleWare{recordMiddleWare("a", &order)}
	second := newMountWebModule("mw-b")
	second.DependenciesList = []string{"mw-a"}
	second.mws = []MiddleWare{recordMiddleWare("b", &order)}

	if st := app.AddModule(second); !st.Ok() {
		t.Fatalf("AddModule second = %v", st)
	}
	if st := app.AddModule(first); !st.Ok() {
		t.Fatalf("AddModule first = %v", st)
	}
	app.InitModule()
	cleanupRegisteredServer(t, app)

	serveWithModuleAndRunMiddleWares(app, nil, "/mw-order")
	if len(order) < 2 || order[0] != "a" || order[1] != "b" {
		t.Fatalf("module middleware order = %v, want a then b", order)
	}
}

func TestRunMiddleWaresWrapModuleMiddleWares(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	app.Get("/mw-run", func(ctx *context.Context) {
		_ = ctx.Output.Body([]byte("ok"))
	})

	var order []string
	m := newMountWebModule("mount-mw-run")
	m.mws = []MiddleWare{recordMiddleWare("module", &order)}
	if st := app.AddModule(m); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}
	app.InitModule()
	cleanupRegisteredServer(t, app)

	serveWithModuleAndRunMiddleWares(app, []MiddleWare{recordMiddleWare("run", &order)}, "/mw-run")
	if len(order) < 2 || order[0] != "run" || order[1] != "module" {
		t.Fatalf("middleware order = %v, want run then module", order)
	}
}

func TestHttpServerImplementsConfigTrigger(t *testing.T) {
	var _ kconfig.ConfigTrigger = (*HttpServer)(nil)
}

func TestHttpServerPrefixDefaultAndSet(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	if app.Prefix() != "" {
		t.Fatalf("Prefix = %q, want empty", app.Prefix())
	}
	app.SetPrefix("web")
	if app.Prefix() != "web" {
		t.Fatalf("Prefix = %q, want web", app.Prefix())
	}
}

func newTriggerTestModule(name string, deps []string, order *[]string, validate status.Status) *module.ModuleEntity {
	m := module.NewModuleEntity().(*module.ModuleEntity)
	m.ModuleName = name
	m.DependenciesList = deps
	m.ConfigValidFunct = func(onlineConf, loadConf *kconfig.ConfigView) status.Status {
		*order = append(*order, "validate:"+name)
		if !validate.Ok() {
			return validate
		}
		return status.OkStatus()
	}
	m.ConfigApplyFunct = func(onlineConf, loadConf *kconfig.ConfigView) {
		*order = append(*order, "apply:"+name)
	}
	return m
}

func TestHttpServerTriggerForwardsInDependencyOrder(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	var order []string
	second := newTriggerTestModule("trig-b", []string{"trig-a"}, &order, status.OkStatus())
	first := newTriggerTestModule("trig-a", nil, &order, status.OkStatus())
	if st := app.AddModule(second); !st.Ok() {
		t.Fatalf("AddModule trig-b = %v", st)
	}
	if st := app.AddModule(first); !st.Ok() {
		t.Fatalf("AddModule trig-a = %v", st)
	}
	app.InitModuleWithConfigTrigger()
	t.Cleanup(func() {
		unregisterApplicationConfigTrigger(app)
	})
	order = nil

	if st := app.ChangeValidate(nil, nil); !st.Ok() {
		t.Fatalf("ChangeValidate = %v", st)
	}
	app.Apply(nil, nil)

	want := "validate:trig-a,validate:trig-b,apply:trig-a,apply:trig-b"
	got := ""
	for i, item := range order {
		if i > 0 {
			got += ","
		}
		got += item
	}
	if got != want {
		t.Fatalf("trigger order = %q, want %q", got, want)
	}
}

func TestHttpServerTriggerValidateFailureStops(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	var order []string
	first := newTriggerTestModule("trig-fail-a", nil, &order, status.InvalidArgumentErrorf("bad config"))
	second := newTriggerTestModule("trig-fail-b", []string{"trig-fail-a"}, &order, status.OkStatus())
	if st := app.AddModule(first); !st.Ok() {
		t.Fatalf("AddModule first = %v", st)
	}
	if st := app.AddModule(second); !st.Ok() {
		t.Fatalf("AddModule second = %v", st)
	}

	defer func() {
		rec := recover()
		if rec == nil {
			t.Fatal("expected InitModule panic when ChangeValidate fails")
		}
		if len(order) != 1 || order[0] != "validate:trig-fail-a" {
			t.Fatalf("validate order = %v", order)
		}
	}()
	app.InitModule()
}

func TestHttpServerTriggerBeforeInitFails(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	st := app.ChangeValidate(nil, nil)
	if st.Ok() {
		t.Fatal("expected ChangeValidate failure before InitModule")
	}
}

func countRegisteredTrigger(trigger kconfig.ConfigTrigger) int {
	count := 0
	for _, registered := range ApplicationConfig.ConfigTriggers() {
		if registered == trigger {
			count++
		}
	}
	return count
}

func cleanupRegisteredServer(t *testing.T, app *HttpServer) {
	t.Helper()
	t.Cleanup(func() {
		unregisterApplicationConfigTrigger(app)
	})
}

func TestInitModuleRegistersAndDeniesConfigUpdate(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	var calls int
	m := module.NewModuleEntity().(*module.ModuleEntity)
	m.ModuleName = "init-deny-update"
	m.ConfigValidFunct = func(onlineConf, loadConf *kconfig.ConfigView) status.Status {
		calls++
		return status.OkStatus()
	}
	if st := app.AddModule(m); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}

	app.InitModule()
	cleanupRegisteredServer(t, app)

	if countRegisteredTrigger(app) != 1 {
		t.Fatal("InitModule did not register the server on ApplicationConfig")
	}
	if calls != 1 {
		t.Fatalf("init ChangeValidate calls = %d, want 1", calls)
	}

	st := app.ChangeValidate(ApplicationConfig.Background(), ApplicationConfig.Online())
	if st.Ok() {
		t.Fatal("expected ChangeValidate failure when config updates are denied")
	}
	if calls != 1 {
		t.Fatalf("denied ChangeValidate called modules: calls = %d", calls)
	}
}

func TestInitModuleWithConfigTriggerRegistersOnce(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	app.InitModuleWithConfigTrigger()
	cleanupRegisteredServer(t, app)
	app.InitModuleWithConfigTrigger()
	if got := countRegisteredTrigger(app); got != 1 {
		t.Fatalf("registered count = %d, want 1", got)
	}
	if st := app.ChangeValidate(nil, nil); !st.Ok() {
		t.Fatalf("ChangeValidate = %v, want allow updates", st)
	}
}

func TestInitModuleWithConfigTriggerReceivesReload(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	var order []string
	second := newTriggerTestModule("trig-reload-b", []string{"trig-reload-a"}, &order, status.OkStatus())
	first := newTriggerTestModule("trig-reload-a", nil, &order, status.OkStatus())
	if st := app.AddModule(second); !st.Ok() {
		t.Fatalf("AddModule trig-reload-b = %v", st)
	}
	if st := app.AddModule(first); !st.Ok() {
		t.Fatalf("AddModule trig-reload-a = %v", st)
	}
	app.InitModuleWithConfigTrigger()
	cleanupRegisteredServer(t, app)
	order = nil

	t.Cleanup(func() {
		if st := ApplicationConfig.LoadLocalFile(AppConfigPath); !st.Ok() {
			t.Errorf("restore ApplicationConfig: %v", st)
		}
	})

	st := ApplicationConfig.LoadString("app_name = \"reload\"\n", identity.TomlType)
	if !st.Ok() {
		t.Fatalf("LoadString = %v", st)
	}

	want := "validate:trig-reload-a,validate:trig-reload-b,apply:trig-reload-a,apply:trig-reload-b"
	got := ""
	for i, item := range order {
		if i > 0 {
			got += ","
		}
		got += item
	}
	if got != want {
		t.Fatalf("reload trigger order = %q, want %q", got, want)
	}
}

func TestInitModuleValidatesBackgroundAndOnline(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	var gotBackground, gotOnline *kconfig.ConfigView
	var calls int
	m := module.NewModuleEntity().(*module.ModuleEntity)
	m.ModuleName = "init-validate-views"
	m.ConfigValidFunct = func(onlineConf, loadConf *kconfig.ConfigView) status.Status {
		calls++
		gotBackground = onlineConf
		gotOnline = loadConf
		return status.OkStatus()
	}
	if st := app.AddModule(m); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}

	app.InitModule()
	cleanupRegisteredServer(t, app)

	if calls != 1 {
		t.Fatalf("ChangeValidate calls = %d, want 1", calls)
	}
	if gotBackground == nil || gotBackground.Name() != ApplicationConfig.Background().Name() {
		t.Fatalf("first view = %v, want Background", gotBackground)
	}
	if gotOnline == nil || gotOnline.Name() != ApplicationConfig.Online().Name() {
		t.Fatalf("second view = %v, want Online", gotOnline)
	}
}

func TestInitModuleValidateFailureDoesNotMount(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	m := newMountWebModule("validate-fail-mount")
	m.ctrls = []Controllers{&idController{}}
	m.ConfigValidFunct = func(onlineConf, loadConf *kconfig.ConfigView) status.Status {
		return status.InvalidArgumentErrorf("bad config")
	}
	if st := app.AddModule(m); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}

	defer func() {
		rec := recover()
		if rec == nil {
			t.Fatal("expected InitModule panic when ChangeValidate fails")
		}
		ctx := context.NewContext()
		ctx.Reset(httptest.NewRecorder(), httptest.NewRequest("GET", "/123", nil))
		if _, found := app.Handlers.FindRouter(ctx); found {
			t.Fatal("failed validation still mounted routes")
		}
	}()
	app.InitModule()
}

func TestInitModuleValidateRunsOnce(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	var calls int
	m := module.NewModuleEntity().(*module.ModuleEntity)
	m.ModuleName = "init-validate-once"
	m.ConfigValidFunct = func(onlineConf, loadConf *kconfig.ConfigView) status.Status {
		calls++
		return status.OkStatus()
	}
	if st := app.AddModule(m); !st.Ok() {
		t.Fatalf("AddModule = %v", st)
	}

	app.InitModule()
	cleanupRegisteredServer(t, app)
	app.InitModule()
	if calls != 1 {
		t.Fatalf("ChangeValidate calls = %d, want 1", calls)
	}
}

func TestInitModuleDeniesApplicationConfigReload(t *testing.T) {
	app := NewHttpServerWithCfg(testConfig())
	app.InitModule()
	cleanupRegisteredServer(t, app)

	before, st := ApplicationConfig.Online().GetString("app_name")
	if !st.Ok() {
		t.Fatalf("GetString(app_name) failed: %v", st)
	}

	loadSt := ApplicationConfig.LoadString("app_name = \"blocked\"\n", identity.TomlType)
	if loadSt.Ok() {
		t.Fatal("expected ApplicationConfig reload to fail when a server denies updates")
	}

	after, st := ApplicationConfig.Online().GetString("app_name")
	if !st.Ok() {
		t.Fatalf("GetString(app_name) after failed reload: %v", st)
	}
	if after != before {
		t.Fatalf("app_name = %q, want unchanged %q", after, before)
	}
}
