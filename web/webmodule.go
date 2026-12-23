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
	"github.com/kumo-go/status"
)

// WebType is the module type for web application modules.
//
// Modules registered with this type provide controllers and routes.
// The module framework itself treats types as opaque categories:
// a module that declares WebType is expected to also implement
// the WebModule interface.
const WebType module.Type = 1

// WebModule is a module that provides controllers, routes, and filters.
//
// It embeds module.Module, so it participates in the full module
// lifecycle: dependency ordering, initialization, finalization,
// and configuration triggers.
//
// After the server registry initializes, InitModule walks registered
// modules in dependency order and mounts the capabilities of every
// module that implements WebModule. Empty lists are skipped.
type WebModule interface {
	module.Module

	// Controllers returns the controllers and routes provided by
	// the module. Routes are mounted onto the owning server
	// after the module initializes successfully.
	Controllers() []Controllers

	// Filters returns the FilterFunc declarations provided by the module.
	Filters() []FilterRule

	// FilterChains returns the FilterChain declarations provided by the module.
	FilterChains() []FilterChainRule

	// MiddleWares returns the HTTP middlewares provided by the module.
	MiddleWares() []MiddleWare
}

// WebModuleEntity is a function-field based WebModule implementation.
//
// It composes module.ModuleEntity for the lifecycle callbacks and
// adds Controllers, Filters, and FilterChains function fields.
// Nil functions are treated as no-ops, matching module.ModuleEntity
// semantics.
type WebModuleEntity struct {
	module.ModuleEntity

	// ControllersFunct returns the controllers provided by the module.
	ControllersFunct func() []Controllers

	// FiltersFunct returns the filters provided by the module.
	FiltersFunct func() []FilterRule

	// FilterChainsFunct returns the filter chains provided by the module.
	FilterChainsFunct func() []FilterChainRule

	// MiddleWaresFunct returns the middlewares provided by the module.
	MiddleWaresFunct func() []MiddleWare
}

// NewWebModuleEntity returns an empty WebModuleEntity.
func NewWebModuleEntity() *WebModuleEntity {
	return &WebModuleEntity{}
}

// Controllers returns the controllers provided by the module.
func (m *WebModuleEntity) Controllers() []Controllers {
	if m.ControllersFunct == nil {
		return nil
	}
	return m.ControllersFunct()
}

// Filters returns the filters provided by the module.
func (m *WebModuleEntity) Filters() []FilterRule {
	if m.FiltersFunct == nil {
		return nil
	}
	return m.FiltersFunct()
}

// FilterChains returns the filter chains provided by the module.
func (m *WebModuleEntity) FilterChains() []FilterChainRule {
	if m.FilterChainsFunct == nil {
		return nil
	}
	return m.FilterChainsFunct()
}

// MiddleWares returns the middlewares provided by the module.
func (m *WebModuleEntity) MiddleWares() []MiddleWare {
	if m.MiddleWaresFunct == nil {
		return nil
	}
	return m.MiddleWaresFunct()
}

// initErrToStatus adapts a hook-style func() error initializer to
// the module Initialize signature.
func initErrToStatus(f func() error) func() status.Status {
	return func() status.Status {
		if f == nil {
			return status.OkStatus()
		}
		if err := f(); err != nil {
			return status.InternalErrorf("%v", err)
		}
		return status.OkStatus()
	}
}
