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

	"github.com/kumo-go/kconfig"
	"github.com/kumo-go/melon/module"
	"github.com/kumo-go/status"
)

var _ kconfig.ConfigTrigger = (*HttpServer)(nil)

var adminStartOnce sync.Once

// AddModule registers m on this server's module registry.
//
// Registration is only allowed before InitModule. After the registry
// leaves the prepare phase, Add panics.
func (app *HttpServer) AddModule(m module.Module) status.Status {
	return app.registry.Add(m)
}

// InitModule initializes this server and registers it on ApplicationConfig.
// Later configuration updates are rejected: ChangeValidate returns failure
// and does not call the server registry.
//
// Callers that want to receive configuration updates must use
// InitModuleWithConfigTrigger instead.
func (app *HttpServer) InitModule() {
	app.initModule(false)
}

// InitModuleWithConfigTrigger initializes this server, registers it on
// ApplicationConfig, and allows later configuration updates.
func (app *HttpServer) InitModuleWithConfigTrigger() {
	app.initModule(true)
}

// initModule initializes this server's module registry, validates the
// already loaded ApplicationConfig, mounts WebModule capabilities, and
// registers the server as a ConfigTrigger.
//
// The process registry must already be initialized via InitMelonModule.
// After modules initialize, initModule validates with
// ApplicationConfig.Background() and ApplicationConfig.Online() through
// the registry. A failed validation panics and does not mount. Validation,
// mounting, and registration run once. When allowConfigUpdate is false,
// later ChangeValidate calls fail without consulting the registry.
func (app *HttpServer) initModule(allowConfigUpdate bool) {
	if !moduleRegistryInitialized() {
		panic("melon: InitMelonModule must be called before InitModule; " +
			"the process module registry is not initialized")
	}
	s := app.registry.Initialize()
	if !s.Ok() {
		panic(s)
	}
	app.mountOnce.Do(func() {
		st := app.registry.ChangeValidate(ApplicationConfig.Background(), ApplicationConfig.Online())
		if !st.Ok() {
			panic(st)
		}
		mountWebModules(app.registry, app)
	})
	app.triggerRegisterOnce.Do(func() {
		registerApplicationConfigTrigger(app)
	})
	if !allowConfigUpdate {
		app.denyConfigUpdate = true
	}
}

// FinalizeModule finalizes this server's initialized modules in reverse
// initialization order. Callers decide whether to invoke it on shutdown.
func (app *HttpServer) FinalizeModule() status.Status {
	return app.registry.Finalize()
}

func (app *HttpServer) moduleInitialized() bool {
	return app.registry != nil && app.registry.Phase() == module.RegistryInitialized
}

// SetPrefix sets the server trigger prefix used for debugging.
// No validity check is performed.
func (app *HttpServer) SetPrefix(p string) {
	app.prefix = p
}

// Prefix returns the server trigger prefix.
func (app *HttpServer) Prefix() string {
	return app.prefix
}

// ChangeValidate forwards configuration validation to this server's
// registered modules in dependency order.
//
// When the server was initialized without allowing configuration updates,
// ChangeValidate returns failure and does not call the registry.
func (app *HttpServer) ChangeValidate(onlineConf, loadConf *kconfig.ConfigView) status.Status {
	if app.denyConfigUpdate {
		return status.FailedPreconditionErrorf("server does not allow configuration updates")
	}
	return app.registry.ChangeValidate(onlineConf, loadConf)
}

// Apply forwards a validated configuration change to this server's
// registered modules in dependency order.
func (app *HttpServer) Apply(onlineConf, loadConf *kconfig.ConfigView) {
	app.registry.Apply(onlineConf, loadConf)
}

// startDefaultAdmin initializes and starts the admin server.
// It is called from MelonApp().Run after the default server is ready.
func startDefaultAdmin() {
	if melonAdminApp == nil {
		return
	}
	adminStartOnce.Do(func() {
		melonAdminApp.InitModuleWithConfigTrigger()
		go melonAdminApp.Run()
	})
}
