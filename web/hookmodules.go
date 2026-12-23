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
	"github.com/kumo-go/melon/module"
)

// Builtin module names. Modules that depend on other builtin modules
// reference them by these names.
const (
	BackgroundConfigModule = "background-config"
	MimeModule             = "mime"
	ErrorHandlerModule     = "error-handler"
	SessionModule          = "session"
	TemplateModule         = "template"
	AdminModule            = "admin"
	GzipModule             = "gzip"
)

// registerHookModules wraps the legacy APP start hooks as modules and
// registers them on the registry.
//
// The dependency chain mirrors the legacy hook execution order in
// initBeforeHTTPRun: mime, error-handler, session, template, admin,
// gzip. Each module depends on its predecessor, so the resolved order
// is identical to the hook order. The whole chain is rooted at
// background-config, which initializes BConfig before any hook runs.
func registerHookModules() {
	registerHookModule(MimeModule, "", registerMime)
	registerHookModule(ErrorHandlerModule, MimeModule, registerDefaultErrorHandler)
	registerHookModule(SessionModule, ErrorHandlerModule, registerSession)
	registerHookModule(TemplateModule, SessionModule, registerTemplate)
	registerHookModule(AdminModule, TemplateModule, registerAdmin)
	registerHookModule(GzipModule, AdminModule, registerGzip)
}

// registerHookModule registers a single hook as a module.
//
// dep is the name of the module this hook depends on; an empty string
// means the module depends only on background-config, which
// registerBuiltinModule guarantees by registering it first.
func registerHookModule(name string, dep string, init func() error) {
	m := module.NewModuleEntity().(*module.ModuleEntity)
	m.ModuleName = name
	m.ModuleType = WebType
	m.ModulePrefix = "web"
	m.InitializeFunct = initErrToStatus(init)

	deps := make([]string, 0, 2)
	deps = append(deps, BackgroundConfigModule)
	if dep != "" {
		deps = append(deps, dep)
	}
	m.DependenciesList = deps

	if s := RegisterApplicationModule(m); !s.Ok() {
		panic(s)
	}
}
