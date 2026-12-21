package web

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kumo-go/meego/web/context"
)

type bootModule struct {
	BaseModule
	name  string
	deps  []string
	init  func() error
	ctrls []Controllers
}

func (m *bootModule) Name() string { return m.name }

func (m *bootModule) Dependencies() []string { return m.deps }

func (m *bootModule) Init() error {
	if m.init != nil {
		return m.init()
	}
	return nil
}

func (m *bootModule) Controllers() []Controllers { return m.ctrls }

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

func TestBootModulesDependencyOrder(t *testing.T) {
	var order []string
	reg := newRegistry()
	if err := initializeModules(reg,
		&bootModule{name: "order", deps: []string{"user"}, init: func() error {
			order = append(order, "order")
			return nil
		}},
		&bootModule{name: "user", init: func() error {
			order = append(order, "user")
			return nil
		}},
	); err != nil {
		t.Fatal(err)
	}

	startModules(reg, newBootServer())

	if strings.Join(order, ",") != "user,order" {
		t.Fatalf("init order = %v", order)
	}
}

func TestBootModulesRegistersIDRoute(t *testing.T) {
	reg := newRegistry()
	if err := initializeModules(reg, &bootModule{
		name:  "main",
		ctrls: []Controllers{&idController{}},
	}); err != nil {
		t.Fatal(err)
	}

	app := newBootServer()
	startModules(reg, app)

	ctx := context.NewContext()
	ctx.Reset(httptest.NewRecorder(), httptest.NewRequest("GET", "/123", nil))
	if _, found := app.Handlers.FindRouter(ctx); !found {
		t.Fatal("GET /123 was not registered")
	}
}

func TestInitializeModulesRejectsDuplicateName(t *testing.T) {
	reg := newRegistry()
	err := initializeModules(reg, &bootModule{name: "main"}, &bootModule{name: "main"})
	if err == nil || err.Error() != `module "main" already registered` {
		t.Fatalf("error = %v", err)
	}
}

func TestBootModulesStopsAfterInitError(t *testing.T) {
	second := false
	reg := newRegistry()
	if err := initializeModules(reg,
		&bootModule{name: "first", init: func() error { return errors.New("boom") }},
		&bootModule{name: "second", deps: []string{"first"}, init: func() error {
			second = true
			return nil
		}},
	); err != nil {
		t.Fatal(err)
	}

	defer func() {
		rec := recover()
		if rec == nil {
			t.Fatal("expected panic")
		}
		if second {
			t.Fatal("second module was initialized")
		}
	}()

	startModules(reg, newBootServer())
}
