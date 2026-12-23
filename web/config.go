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
	"runtime"
	"sync"

	"github.com/kumo-go/kconfig"
	"github.com/kumo-go/kconfig/identity"
	conf "github.com/kumo-go/melon/config"
	"github.com/kumo-go/melon/core/logs"
	"github.com/kumo-go/melon/core/utils"
	"github.com/kumo-go/melon/module"
	"github.com/kumo-go/melon/web/context"
	"github.com/kumo-go/melon/web/session"
	"github.com/kumo-go/status"
)

var (
	// BConfig is the default config for Application
	BConfig *conf.Config
	// AppPath is the absolute path to the app
	AppPath string
	// GlobalSessions is the instance for the session manager
	GlobalSessions *session.Manager

	ApplicationConfig *kconfig.Manager = kconfig.NewManager("application", "meego")

	// appConfigPath is the path to the config files
	appConfigPath string
	// appConfigProvider is the provider for the config, default is ini
	appConfigProvider = "ini"
	// configLoaded is true only after parseConfig succeeds.
	configMu     sync.Mutex
	configLoaded bool
	// WorkPath is the absolute path to project root directory
	WorkPath string
)

// initBackgroundOnce guards initializeBackground: the kconfig manager
// locks its background layer after the online configuration is
// initialized, so the load can run at most once per process.
// The background-config module is the only executor; users trigger
// it through the explicit InitMelonModule call.
var initBackgroundOnce sync.Once

func initializeBackground() status.Status {
	var st status.Status = status.OkStatus()
	initBackgroundOnce.Do(func() {
		st = loadBackgroundConfig()
	})
	return st
}

func loadBackgroundConfig() status.Status {
	BConfig = newBConfig()
	var err error
	if AppPath, err = filepath.Abs(filepath.Dir(os.Args[0])); err != nil {
		return status.InternalErrorf("%v", err)
	}
	WorkPath, err = os.Getwd()
	if err != nil {
		return status.InternalErrorf("%v", err)
	}
	filename := "app.toml"
	if os.Getenv("MELON_RUNMODE") != "" {
		filename = os.Getenv("MELON_RUNMODE") + ".app.toml"
	}
	appConfigPath = filepath.Join(WorkPath, "toml", filename)
	if err = parseConfig(appConfigPath); err != nil {
		return status.InternalErrorf("%v", err)
	}
	return status.OkStatus()
}

const ConfigType module.Type = 0

func registerBackGroudConfig() {
	m := module.ModuleEntity{}
	m.InitializeFunct = initializeBackground
	m.ModulePrefix = "background"
	m.ModuleName = "background-config"
	m.ModuleType = ConfigType
	s := RegisterApplicationModule(&m)
	if !s.Ok() {
		panic(s)
	}
}

func defaultRecoverPanic(ctx *context.Context, cfg *conf.Config) {
	if err := recover(); err != nil {
		if err == ErrAbort {
			return
		}
		if !cfg.RecoverPanic {
			panic(err)
		}
		if cfg.EnableErrorsShow {
			if _, ok := ErrorMaps[fmt.Sprint(err)]; ok {
				exception(fmt.Sprint(err), ctx)
				return
			}
		}
		var stack string
		logs.Critical("the request url is ", ctx.Input.URL())
		logs.Critical("Handler crashed with error", err)
		for i := 1; ; i++ {
			_, file, line, ok := runtime.Caller(i)
			if !ok {
				break
			}
			logs.Critical(fmt.Sprintf("%s:%d", file, line))
			stack += fmt.Sprintf("%s:%d\n", file, line)
		}

		if ctx.Output.Status != 0 {
			ctx.ResponseWriter.WriteHeader(ctx.Output.Status)
		} else {
			ctx.ResponseWriter.WriteHeader(500)
		}

		if cfg.RunMode == conf.DEV && cfg.EnableErrorsRender {
			showErr(err, ctx, stack)
		}
	}
}

func newBConfig() *conf.Config {
	res := conf.InitializeDefaultConfig(ApplicationConfig)
	res.RecoverFunc = defaultRecoverPanic
	return res
}

// parseConfig publishes appConfigPath as the online configuration.
// A missing file publishes the embedded default. kconfig parses the file.
func parseConfig(appConfigPath string) error {
	if utils.FileExists(appConfigPath) {
		if st := ApplicationConfig.LoadLocalFile(appConfigPath); !st.Ok() {
			setConfigLoaded(false)
			return st
		}
		setConfigLoaded(true)
		return nil
	}
	if st := ApplicationConfig.LoadString(conf.OnlineDefaultText(), identity.TomlType); !st.Ok() {
		setConfigLoaded(false)
		return st
	}
	setConfigLoaded(true)
	return nil
}

func setConfigLoaded(loaded bool) {
	configMu.Lock()
	configLoaded = loaded
	configMu.Unlock()
}

func configurationLoaded() bool {
	configMu.Lock()
	defer configMu.Unlock()
	return configLoaded
}

// LoadAppConfig allow developer to apply a config file
func LoadAppConfig(adapterName, configPath string) error {
	absConfigPath, err := filepath.Abs(configPath)
	if err != nil {
		return err
	}

	appConfigPath = absConfigPath
	appConfigProvider = adapterName

	return parseConfig(appConfigPath)
}
