// Copyright (C) 2026 Kumo inc. and its affiliates. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//  http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//

package config

import (
	_ "embed"
	"strings"

	"github.com/kumo-go/kconfig"
	"github.com/kumo-go/kconfig/identity"
	"github.com/mitchellh/mapstructure"
)

const unsetConfig = "unsetConfigMagicString"

// GlobalBBackGroupConf is the caller's embedded configuration text.
// It stays unsetConfig until the caller assigns their own embed.
var GlobalBBackGroupConf = unsetConfig

// GlobalEnvPrefix is the environment variable prefix. The caller sets it.
var GlobalEnvPrefix = "MEEGO"

//go:embed meego.toml
var defaultTOML string

// OnlineDefaultText is the text published when no app toml file exists.
// It follows GlobalBBackGroupConf, then the embedded meego.toml.
func OnlineDefaultText() string {
	if GlobalBBackGroupConf == unsetConfig {
		return defaultTOML
	}
	return GlobalBBackGroupConf
}

// InitializeDefaultConfig loads the background configuration and resolves it
// into a Config. An unset GlobalBBackGroupConf uses the embedded meego.toml.
func InitializeDefaultConfig(conf *kconfig.Manager) *Config {
	bindMeegoEnv(conf)

	content := GlobalBBackGroupConf
	if content == unsetConfig {
		content = defaultTOML
	}
	if st := conf.LoadStringBackground(content, identity.TomlType); !st.Ok() {
		panic(st)
	}

	resolved, st := conf.Background().ResolveAll()
	if !st.Ok() {
		panic(st)
	}

	cfg := &Config{}
	if err := mapstructure.Decode(resolved, cfg); err != nil {
		panic(err)
	}
	return cfg
}

func bindMeegoEnv(conf *kconfig.Manager) {
	if GlobalEnvPrefix != "" {
		if st := conf.SetEnvPrefix(GlobalEnvPrefix); !st.Ok() {
			panic(st)
		}
	}
	if st := conf.SetEnvKeyReplacer(strings.NewReplacer(".", "_")); !st.Ok() {
		panic(st)
	}
	if st := conf.AutomaticEnv(); !st.Ok() {
		panic(st)
	}
}
