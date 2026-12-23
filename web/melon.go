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
	"os"
	"path/filepath"
)

// M is Map shortcut
type M map[string]interface{}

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

// mustInitMelonModule fails fast when Run is called without
// InitMelonModule. It is called at the top of HttpServer.Run.
func mustInitMelonModule() {
	if !moduleRegistryInitialized() {
		panic("melon: InitMelonModule must be called before Run; " +
			"the module registry is not initialized")
	}
}

// mustInitServerModule fails fast when Run is called without
// InitModule on this server.
func mustInitServerModule(app *HttpServer) {
	if !app.moduleInitialized() {
		panic("melon: InitModule must be called before Run; " +
			"the server module registry is not initialized")
	}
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
	InitMelonModule()
}
