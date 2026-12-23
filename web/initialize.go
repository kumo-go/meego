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
// Registration is only allowed before InitializeApplicationModules runs.
// After the registry leaves the prepare phase, Add panics.
func RegisterApplicationModule(m module.Module) status.Status {
	return builtinModuleRegistry.Add(m)
}

func registerBuiltinModule() {
	registerBackGroudConfig()
	registerHookModules()
}

// InitializeApplicationModules initializes the process module registry.
//
// It is a one-shot operation: builtin modules are registered first,
// then every module is initialized in dependency order. A failed
// initialization panics.
func InitializeApplicationModules() {
	initBIOnce.Do(func() {
		registerBuiltinModule()
		s := builtinModuleRegistry.Initialize()
		if !s.Ok() {
			panic(s)
		}
	})
}

var startupAppOnce sync.Once

// mountWebModules mounts the routes of every registered WebModule on
// app, in registry dependency order. Modules that do not implement
// WebModule are skipped. The registry must already be initialized.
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
	}
}

// StartupApplicationModules initializes the process module registry
// and mounts the routes of every registered WebModule onto the
// default application, in dependency order.
//
// Modules are walked in topological order, so the routes of a
// dependency are mounted before the routes of the module that
// depends on it. Non-WebModule modules are skipped during mounting.
//
// It is a one-shot operation: repeated calls do not re-initialize
// modules and do not mount routes again.
//
// StartupApplicationModules does not start the HTTP server.
//
// NOTE(phase one): the default Run path still runs the legacy hook
// startup; this entry is the module-based replacement and is not
// wired into Run yet. The background-config module re-runs the
// package init() configuration load, and the kconfig manager locks
// its background layer after the online configuration is
// initialized, so calling this in a process that imported web panics
// until the package init() is removed in phase two.
func StartupApplicationModules() {
	InitializeApplicationModules()
	startupAppOnce.Do(func() {
		mountWebModules(builtinModuleRegistry, MelonApp())
	})
}
