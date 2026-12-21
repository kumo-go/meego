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
// The hookfuncs will run in beego.Run()
// such as initiating session , starting middleware , building template, starting admin control and so on.
func AddAPPStartHook(hf ...hookfunc) {
	hooks = append(hooks, hf...)
}

// Run beego application.
// beego.Run() default run on HttpPort
// beego.Run("localhost")
// beego.Run(":8089")
// beego.Run("127.0.0.1:8089")
func Run(params ...string) {
	if len(params) > 0 && params[0] != "" {
		BeeApp.Run(params[0])
	} else {
		BeeApp.Run("")
	}
}

// RunWithMiddleWares Run beego application with middlewares.
func RunWithMiddleWares(addr string, mws ...MiddleWare) {
	BeeApp.Run(addr, mws...)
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

		bootModules(DefaultRegistry, BeeApp)
	})
}

// bootModules initializes modules in dependency order, then mounts their routes.
// A missing dependency, a cycle, or an Init error panics before later modules run.
func bootModules(r *Registry, app *HttpServer) {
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
}

// TestBeegoInit is for test package init
func TestBeegoInit(ap string) {
	path := filepath.Join(ap, "conf", "app.conf")
	os.Chdir(ap)
	InitBeegoBeforeTest(path)
}

// InitBeegoBeforeTest is for test package init
func InitBeegoBeforeTest(appConfigPath string) {
	if err := LoadAppConfig(appConfigProvider, appConfigPath); err != nil {
		panic(err)
	}
	BConfig.RunMode = "test"
	initBeforeHTTPRun()
}
