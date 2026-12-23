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

package web

import (
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/kumo-go/melon/module"
	"github.com/kumo-go/melon/web/context"
)

// webBootModule is a minimal WebModule for tests: a ModuleEntity plus
// a Controllers function.
type webBootModule struct {
	module.ModuleEntity
	ctrls func() []Controllers
}

func (m *webBootModule) Controllers() []Controllers {
	if m.ctrls == nil {
		return nil
	}
	return m.ctrls()
}

func newWebBootModule(name string, deps []string, init func() error, ctrls []Controllers) *webBootModule {
	m := &webBootModule{}
	m.ModuleName = name
	m.ModuleType = WebType
	m.ModulePrefix = "web"
	m.DependenciesList = deps
	if init != nil {
		m.InitializeFunct = initErrToStatus(init)
	}
	if ctrls != nil {
		m.ctrls = func() []Controllers { return ctrls }
	}
	return m
}

type webIdController struct {
	Controller
}

func (c *webIdController) Routes() []Route {
	return []Route{{Path: "/webid/:id"}}
}

func TestWebModuleSatisfiesModuleInterface(t *testing.T) {
	var _ module.Module = NewWebModuleEntity()
	var _ WebModule = NewWebModuleEntity()
}

// TestWebModuleEntityDefaults verifies nil function fields behave as
// no-ops, matching module.ModuleEntity semantics.
func TestWebModuleEntityDefaults(t *testing.T) {
	m := NewWebModuleEntity()
	m.ModuleName = "empty"

	if st := m.Initialize(); !st.Ok() {
		t.Fatalf("Initialize = %v", st)
	}
	if st := m.Finalize(); !st.Ok() {
		t.Fatalf("Finalize = %v", st)
	}
	if ctrls := m.Controllers(); ctrls != nil {
		t.Fatalf("Controllers = %v", ctrls)
	}
}

// TestWebModuleMountRoutes verifies that mounting walks modules in
// dependency order and mounts routes only for WebModule implementations.
func TestWebModuleMountRoutes(t *testing.T) {
	var orderMu sync.Mutex
	var order []string

	record := func(name string) func() error {
		return func() error {
			orderMu.Lock()
			defer orderMu.Unlock()
			order = append(order, name)
			return nil
		}
	}

	reg := module.NewRegistry()

	// plain module: no Controllers, must be initialized but skipped
	// during route mounting
	plain := module.NewModuleEntity().(*module.ModuleEntity)
	plain.ModuleName = "plain"
	plain.ModuleType = module.Type(9)
	plain.DependenciesList = []string{BackgroundConfigModule}
	if st := reg.Add(plain); !st.Ok() {
		t.Fatal(st)
	}

	bg := module.NewModuleEntity().(*module.ModuleEntity)
	bg.ModuleName = BackgroundConfigModule
	bg.ModuleType = ConfigType
	if st := reg.Add(bg); !st.Ok() {
		t.Fatal(st)
	}

	// web module depending on plain: initialized after plain
	dependent := newWebBootModule("dependent",
		[]string{"plain", BackgroundConfigModule},
		record("dependent"),
		[]Controllers{&webIdController{}})
	if st := reg.Add(dependent); !st.Ok() {
		t.Fatal(st)
	}

	if st := reg.Initialize(); !st.Ok() {
		t.Fatal(st)
	}

	app := newBootServer()
	mountWebModules(reg, app)

	// background-config has no deps; plain depends on it;
	// dependent depends on both, so it initializes after plain.
	joined := strings.Join(order, ",")
	if !strings.HasSuffix(joined, "dependent") {
		t.Fatalf("init order = %q", joined)
	}

	ctx := context.NewContext()
	ctx.Reset(httptest.NewRecorder(), httptest.NewRequest("GET", "/webid/123", nil))
	if _, found := app.Handlers.FindRouter(ctx); !found {
		t.Fatal("GET /webid/123 was not registered")
	}
}

// TestWebModuleInitFailureStopsStartup verifies a failed Initialize
// stops the registry and later modules do not run.
func TestWebModuleInitFailureStopsStartup(t *testing.T) {
	second := false

	reg := module.NewRegistry()
	first := newWebBootModule("first", nil, func() error {
		return errTestBoom
	}, nil)
	if st := reg.Add(first); !st.Ok() {
		t.Fatal(st)
	}
	secondM := newWebBootModule("second", []string{"first"}, func() error {
		second = true
		return nil
	}, nil)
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

var errTestBoom = errors.New("boom")

// TestWebModuleRegisterAfterInitializePanics verifies the registration
// window closes after Initialize.
func TestWebModuleRegisterAfterInitializePanics(t *testing.T) {
	reg := module.NewRegistry()
	m := newWebBootModule("ready", nil, nil, nil)
	if st := reg.Add(m); !st.Ok() {
		t.Fatal(st)
	}
	if st := reg.Initialize(); !st.Ok() {
		t.Fatal(st)
	}

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on Add after Initialize")
		}
	}()
	late := newWebBootModule("late", nil, nil, nil)
	_ = reg.Add(late)
}

// TestWebModuleDuplicateRegistrationRejected verifies duplicate names
// are rejected with an error status.
func TestWebModuleDuplicateRegistrationRejected(t *testing.T) {
	reg := module.NewRegistry()
	if st := reg.Add(newWebBootModule("dup", nil, nil, nil)); !st.Ok() {
		t.Fatal(st)
	}
	st := reg.Add(newWebBootModule("dup", nil, nil, nil))
	if st.Ok() {
		t.Fatal("expected duplicate rejection")
	}
}

// TestStartupApplicationModulesNotWiredYet documents the first-phase
// state: the global module entry is implemented but intentionally not
// called by Run. The background-config module re-runs the package
// init() logic, and the kconfig manager locks its background layer
// after the online configuration is initialized, so
// InitializeApplicationModules panics in any process that imported
// web (init() already ran). This is resolved in phase two when the
// package init() is removed. Until then the global entry stays
// unwired, matching the plan's "new path written but not default"
// state.
func TestStartupApplicationModulesNotWiredYet(t *testing.T) {
	// The global registry should not have been initialized by any
	// test in this package: in phase one nothing calls the global
	// module entry, so it must still be in the prepare phase.
	if builtinModuleRegistry.Phase() != module.RegistryPrepare {
		t.Fatalf("phase = %v", builtinModuleRegistry.Phase())
	}
}
