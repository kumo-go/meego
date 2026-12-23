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
	"sync"

	"github.com/kumo-go/melon/module"
	"github.com/kumo-go/status"
)

var builtinModuleRegistry *module.Registry = module.NewRegistry()

var initBIOnce sync.Once

// RegisterApplicationModule registers m on the process registry.
//
// Registration is only allowed before InitMelonModule runs.
// After the registry leaves the prepare phase, Add panics.
//
// Users register their own modules this way. Builtin modules
// (background-config and the hook chain) are registered
// automatically during InitMelonModule.
func RegisterApplicationModule(m module.Module) status.Status {
	return builtinModuleRegistry.Add(m)
}

func registerBuiltinModule() {
	registerBackGroudConfig()
	registerHookModules()
}

// initializeApplicationModules initializes the process module registry.
//
// It is a one-shot operation: builtin modules are registered first,
// then every module is initialized in dependency order. A failed
// initialization panics.
func initializeApplicationModules() {
	initBIOnce.Do(func() {
		registerBuiltinModule()
		s := builtinModuleRegistry.Initialize()
		if !s.Ok() {
			panic(s)
		}
	})
}

var (
	startupDone bool
	startupMu   sync.Mutex
)

// moduleRegistryInitialized reports whether InitMelonModule completed.
// Run consults it to fail fast when the user skipped the explicit
// initialization step.
func moduleRegistryInitialized() bool {
	startupMu.Lock()
	defer startupMu.Unlock()
	return startupDone
}

// mountWebModules mounts the routes, filters, filter chains, and
// middlewares of every registered WebModule on app, in registry
// dependency order. Modules that do not implement WebModule are
// skipped. Empty lists are skipped. The registry must already be
// initialized.
func mountWebModules(r *module.Registry, app *HttpServer) {
	for _, m := range r.SortedModules() {
		wm, ok := m.(WebModule)
		if !ok {
			continue
		}
		for _, c := range wm.Controllers() {
			for _, route := range c.Routes() {
				if route.Mapping == "" {
					app.Router(route.Path, c)
				} else {
					app.Router(route.Path, c, route.Mapping)
				}
			}
		}
		for _, rule := range wm.Filters() {
			app.InsertFilter(rule.Pattern, rule.Pos, rule.Filter, rule.Opts...)
		}
		for _, rule := range wm.FilterChains() {
			app.InsertFilterChain(rule.Pattern, rule.Chain, rule.Opts...)
		}
		if mws := wm.MiddleWares(); len(mws) > 0 {
			app.moduleMiddleWares = append(app.moduleMiddleWares, mws...)
		}
	}
}

// InitMelonModule is the explicit module initialization entry.
//
// It must be called manually from main after any configuration
// adjustment (AppConfigPath, conf.GlobalBBackGroupConf,
// conf.GlobalEnvPrefix, and RegisterApplicationModule calls) and
// before Run. Nothing in the framework calls it implicitly: the
// user owns the initialization point so they can adjust defaults
// first. An empty AppConfigPath panics.
//
// It is a one-shot operation: builtin modules are registered and all
// modules are initialized in dependency order. Repeated calls are no-ops.
//
// A failed module initialization panics.
func InitMelonModule() {
	initializeApplicationModules()
	startupMu.Lock()
	startupDone = true
	startupMu.Unlock()
}
