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

// Route is a route declaration provided by a Controllers implementation.
type Route struct {
	Path    string
	Mapping string
	Public  bool
}

// Controllers is implemented by modules that provide controllers and
// routes. See WebModule in webmodule.go.
type Controllers interface {
	ControllerInterface
	Routes() []Route
}

// FilterRule is one FilterFunc declaration provided by a WebModule.
type FilterRule struct {
	Pattern string
	Pos     int
	Filter  FilterFunc
	Opts    []FilterOpt
}

// FilterChainRule is one FilterChain declaration provided by a WebModule.
type FilterChainRule struct {
	Pattern string
	Chain   FilterChain
	Opts    []FilterOpt
}
