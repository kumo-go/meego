// Copyright 2014 beego Author. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package web

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// M is Map shortcut
type M map[string]interface{}

// Hook function to run
type hookfunc func() error

var hooks = make([]hookfunc, 0) // hook function slice to store the hookfunc

// AddAPPStartHook is used to register the hookfunc
// The hookfuncs will run in melon.Run()
// such as initiating session , starting middleware , building template, starting admin control and so on.
func AddAPPStartHook(hf ...hookfunc) {
	hooks = append(hooks, hf...)
}

// Run beego application.
// melon.Run() default run on HttpPort
// melon.Run("localhost")
// melon.Run(":8089")
// melon.Run("127.0.0.1:8089")
func Run(params ...string) {
	if len(params) > 0 && params[0] != "" {
		MelonApp().Run(params[0])
	} else {
		MelonApp().Run("")
	}
}

// RunWithMiddleWares Run melon application with middlewares.
func RunWithMiddleWares(addr string, mws ...MiddleWare) {
	MelonApp().Run(addr, mws...)
}

var initHttpOnce sync.Once

// TODO move to module init function
func initBeforeHTTPRun() {
	initHttpOnce.Do(func() {
		// init hooks
		AddAPPStartHook(
			registerMime,
			registerDefaultErrorHandler,
			registerSession,
			registerTemplate,
			registerAdmin,
			registerGzip,
			// registerCommentRouter,
		)

		for _, hk := range hooks {
			if err := hk(); err != nil {
				panic(err)
			}
		}
	})
}

// StartupModules initializes registered modules and mounts their routes.
// Configuration must already be loaded. Run does not call this.
func StartupModules() {
	if !configurationLoaded() {
		panic("configuration has not been loaded")
	}
	startModules(defaultRegistry, MelonApp())
}

// startModules initializes modules in dependency order, then mounts their routes.
// A missing dependency, a cycle, or an Init error panics before later modules run.
// A repeated call does not initialize modules or register routes again.
func startModules(r *registry, app *HttpServer) {
	r.mu.Lock()
	switch r.phase {
	case registryCompleted:
		r.mu.Unlock()
		return
	case registryStarting:
		r.mu.Unlock()
		panic("module startup already in progress")
	case registryFailed:
		err := r.startupErr
		r.mu.Unlock()
		panic(err)
	default:
		r.phase = registryStarting
		r.mu.Unlock()
	}
	defer func() {
		rec := recover()
		if rec == nil {
			return
		}
		err, ok := rec.(error)
		if !ok {
			err = fmt.Errorf("%v", rec)
		}
		r.failStartup(err)
		panic(rec)
	}()

	mods, err := r.SortedModules()
	if err != nil {
		panic(err)
	}
	for _, m := range mods {
		if err := m.Init(); err != nil {
			panic(fmt.Errorf("init module %q: %v", m.Name(), err))
		}
		for _, c := range m.Controllers() {
			for _, route := range c.Routes() {
				if route.Mapping == "" {
					app.Router(route.Path, c)
				} else {
					app.Router(route.Path, c, route.Mapping)
				}
			}
		}
	}

	r.mu.Lock()
	r.phase = registryCompleted
	r.mu.Unlock()
}

// TestMeegoInit is for test package init
func TestMeegoInit(ap string) {
	path := filepath.Join(ap, "conf", "app.conf")
	os.Chdir(ap)
	InitMeegoBeforeTest(path)
}

// InitMeegoBeforeTest is for test package init
func InitMeegoBeforeTest(appConfigPath string) {
	if err := LoadAppConfig(appConfigProvider, appConfigPath); err != nil {
		panic(err)
	}
	BConfig.RunMode = "test"
	initBeforeHTTPRun()
}
