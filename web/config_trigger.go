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
)

// appConfigTriggerRegistry holds ConfigTrigger values registered on
// ApplicationConfig. kconfig reads this list through ConfigTriggers.
type appConfigTriggerRegistry struct {
	mu       sync.Mutex
	triggers []kconfig.ConfigTrigger
}

func (r *appConfigTriggerRegistry) ConfigTriggers() []kconfig.ConfigTrigger {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.triggers) == 0 {
		return nil
	}
	out := make([]kconfig.ConfigTrigger, len(r.triggers))
	copy(out, r.triggers)
	return out
}

func (r *appConfigTriggerRegistry) add(trigger kconfig.ConfigTrigger) {
	if trigger == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.triggers = append(r.triggers, trigger)
}

func (r *appConfigTriggerRegistry) remove(trigger kconfig.ConfigTrigger) {
	if trigger == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	kept := r.triggers[:0]
	for _, registered := range r.triggers {
		if registered != trigger {
			kept = append(kept, registered)
		}
	}
	r.triggers = kept
}

func newApplicationConfig() *kconfig.Manager {
	m := kconfig.NewManager("application", "meego")
	m.ConfigRegistry = &appConfigTriggerRegistry{}
	return m
}

func registerApplicationConfigTrigger(trigger kconfig.ConfigTrigger) {
	registry, ok := ApplicationConfig.ConfigRegistry.(*appConfigTriggerRegistry)
	if !ok || registry == nil {
		panic("melon: ApplicationConfig trigger registry is not initialized")
	}
	registry.add(trigger)
}

func unregisterApplicationConfigTrigger(trigger kconfig.ConfigTrigger) {
	registry, ok := ApplicationConfig.ConfigRegistry.(*appConfigTriggerRegistry)
	if !ok || registry == nil {
		return
	}
	registry.remove(trigger)
}
