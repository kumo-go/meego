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

package module

import (
	"sync"

	"github.com/kumo-go/kconfig"
	"github.com/kumo-go/status"
)

// RegistryPhase represents the lifecycle phase of a Registry.
type RegistryPhase uint32

const (
	RegistryPrepare RegistryPhase = iota
	RegistryInitialized
	RegistrySafeMode
	RegistryFinalized
	RegistryFinalizing
	RegistryFailed
)

// LockToken synchronizes the Registry lifecycle with module service execution.
//
// The Registry and all registered modules share the same LockToken instance.
// It protects the registry lifecycle state and prevents module finalization
// while module services are still running.
//
// The Registry acquires the write lock when changing the lifecycle state.
// Modules acquire the read lock while providing services. This ensures that
// lifecycle transitions wait for active module services to finish and prevent
// new services from starting after the Registry leaves the initialized state.
//
// Phase must only be accessed or modified while holding the corresponding
// lock. It must not be accessed directly without synchronization.
type LockToken struct {
	Phase RegistryPhase
	mu    sync.RWMutex
}

// registryLock acquires the exclusive lock for Registry lifecycle transitions.
func (l *LockToken) registryLock() {
	l.mu.Lock()
}

// registryUnlock releases the exclusive lock acquired by registryLock.
func (l *LockToken) registryUnlock() {
	l.mu.Unlock()
}

// ModuleLock acquires a shared read lock while a module provides services.
// The lock prevents Registry lifecycle transitions until the module releases it.
func (l *LockToken) ModuleLock() {
	l.mu.RLock()
}

// ModuleUnlock releases the shared read lock acquired by ModuleLock.
func (l *LockToken) ModuleUnlock() {
	l.mu.RUnlock()
}

// Type identifies the functional category of a module.
//
// Module types are defined by the framework. A module's type describes
// the capability it provides and is independent of its phase participation
// and execution order.
type Type uint8

// Module defines the common contract implemented by all framework modules.
//
// Modules provide framework capabilities and may optionally participate
// in HTTP request processing phases. The registry manages module registration,
// dependency ordering, initialization, configuration notifications,
// and finalization.
//
// Module lifecycle management is independent of phase execution. A module
// is initialized and finalized through the registry even if it does not
// participate in an executable phase chain.
type Module interface {
	// Name returns the unique name of the module.
	//
	// Module names are used to identify modules in the registry and to
	// resolve dependencies declared through Dependencies().
	Name() string

	// Type returns the functional category of the module.
	//
	// The type identifies the capability provided by the module and is
	// independent of its phase participation mode.
	Type() Type

	// Initialize initializes the module.
	//
	// The registry invokes this method during module startup, following
	// the resolved module dependency order. Implementations should perform
	// the initialization required before the module can provide its
	// declared capabilities or participate in request processing.
	Initialize() status.Status

	// Finalize releases resources owned by the module.
	//
	// The registry invokes this method during module shutdown.
	// It is called once per registered module, independently of how many
	// phases the module participates in.
	Finalize() status.Status

	// SetToken assigns the shared Registry LockToken to the module.
	//
	// The Registry calls this method during module registration or preparation,
	// before module initialization. All modules registered in the same Registry
	// receive the same LockToken instance.
	//
	// Implementations must retain the supplied pointer rather than copying the
	// LockToken. The token is used to synchronize module service execution with
	// Registry lifecycle transitions.
	//
	// Module implementations should follow these rules:
	//
	//   - Store the supplied pointer for subsequent service operations.
	//   - Do not modify LockToken.Phase directly.
	//   - Before providing a service, acquire the token through ModuleLock().
	//   - Check the Registry phase while holding the read lock.
	//   - Only provide services in RegistryInitialized or RegistrySafeMode.
	//   - Hold the read lock for the entire service operation.
	//   - Release the lock with Unlock() when the operation completes.
	//   - Do not retain the read lock beyond the service operation.
	//
	// The Registry uses the exclusive lock to change its lifecycle state.
	// Consequently, Registry finalization waits for active module services to
	// finish, and no new service can start after the Registry enters its
	// finalizing state.
	SetToken(token *LockToken)

	// Dependencies returns the names of modules that this module depends on.
	//
	// A dependency must be initialized before the module that declares it.
	// The registry resolves these relationships through topological sorting.
	// The resulting order also determines the relative execution order of
	// dependent modules when they participate in the same phase.
	//
	// For example, if module B depends on module A, B must return []string{"A"}.
	// The registry then places A before B in the resolved module order.
	Dependencies() []string

	// ConfigTrigger defines the configuration change handling contract.
	//
	// Prefix returns the configuration key prefix watched by the module:
	//
	//     Prefix() string
	//
	// ChangeValidate validates the transition from the current online
	// configuration to the newly loaded configuration. All matching
	// modules must pass validation before any module is applied:
	//
	//     ChangeValidate(
	//         onlineConf kconfig.ConfigView,
	//         loadConf kconfig.ConfigView,
	//     ) status.Status
	//
	// Apply applies the validated configuration change. It is called
	// only after all matching modules have passed ChangeValidate.
	// The new configuration is published as online only after all
	// Apply calls have completed:
	//
	//     Apply(
	//         onlineConf kconfig.ConfigView,
	//         loadConf kconfig.ConfigView,
	//     )
	//
	// Initial configuration loading and subsequent configuration changes
	// use the same trigger execution process.
	kconfig.ConfigTrigger
}

type InitializeFunction func() status.Status
type FinalizeFunction func() status.Status

type ConfigValidFunction func(onlineConf *kconfig.ConfigView,
	loadConf *kconfig.ConfigView,
) status.Status

type ConfigApplyFunction func(onlineConf *kconfig.ConfigView,
	loadConf *kconfig.ConfigView,
)

type SetTokenFunction func(token *LockToken)
type ModuleEntity struct {
	InitializeFunct  InitializeFunction
	FinalizeFunct    FinalizeFunction
	ConfigValidFunct ConfigValidFunction
	ConfigApplyFunct ConfigApplyFunction
	SetTokenFunct    SetTokenFunction

	ModuleName       string
	ModulePrefix     string
	ModuleType       Type
	DependenciesList []string
	LockTokenEntity  *LockToken
}

func (m *ModuleEntity) Initialize() status.Status {
	if m.InitializeFunct == nil {
		return status.OkStatus()
	}
	return m.InitializeFunct()
}

func (m *ModuleEntity) Finalize() status.Status {
	if m.FinalizeFunct == nil {
		return status.OkStatus()
	}
	return m.FinalizeFunct()
}

func (m *ModuleEntity) Name() string {
	return m.ModuleName
}

func (m *ModuleEntity) Dependencies() []string {
	return m.DependenciesList
}

func (m *ModuleEntity) Prefix() string {
	return m.ModulePrefix
}

func (m *ModuleEntity) Type() Type {
	return m.ModuleType
}

func (m *ModuleEntity) ChangeValidate(onlineConf *kconfig.ConfigView,
	loadConf *kconfig.ConfigView) status.Status {
	if m.ConfigValidFunct == nil {
		return status.OkStatus()
	}
	return m.ConfigValidFunct(onlineConf, loadConf)
}

func (m *ModuleEntity) Apply(onlineConf *kconfig.ConfigView,
	loadConf *kconfig.ConfigView) {
	if m.ConfigApplyFunct == nil {
		return
	}
	m.ConfigApplyFunct(onlineConf, loadConf)
}

func (m *ModuleEntity) SetToken(l *LockToken) {
	if m.SetTokenFunct == nil {
		m.LockTokenEntity = l
		return
	}
	m.SetTokenFunct(l)
}

func NewModuleEntity() Module {
	return &ModuleEntity{}
}
