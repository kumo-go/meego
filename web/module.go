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
	"github.com/kumo-go/kconfig"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// moduleOK is copied by value from BaseModule config callbacks.
// It is allocated once so a successful callback does not allocate.
var moduleOK = *status.New(codes.OK, "")

// BaseModule supplies no-op Module methods. A concrete module must override Name.
type BaseModule struct{}

func (BaseModule) Name() string { return "" }

func (BaseModule) Init() error { return nil }

func (BaseModule) ConfigPrefix() string { return "" }

func (BaseModule) OnConfigLoaded(kconfig.ConfigView, kconfig.ConfigView, kconfig.ConfigWriter) status.Status {
	return moduleOK
}

func (BaseModule) OnConfigChanged(kconfig.ConfigView, kconfig.ConfigView, kconfig.ConfigWriter) status.Status {
	return moduleOK
}

func (BaseModule) IsPublic() bool { return false }

func (BaseModule) Controllers() []Controllers { return nil }

func (BaseModule) Dependencies() []string { return nil }

type Route struct {
	Path    string
	Mapping string
	Public  bool
}

type Controllers interface {
	ControllerInterface
	Routes() []Route
}

type Module interface {
	Name() string

	Init() error

	ConfigPrefix() string

	// OnConfigLoaded @v global Config
	OnConfigLoaded(bg kconfig.ConfigView, cur kconfig.ConfigView, w kconfig.ConfigWriter) status.Status

	// OnConfigChanged @v global Config
	OnConfigChanged(bg kconfig.ConfigView, cur kconfig.ConfigView, w kconfig.ConfigWriter) status.Status

	IsPublic() bool

	Controllers() []Controllers

	// Dependencies names of depend modules
	Dependencies() []string
}
