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

package module

import (
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"

	"github.com/kumo-go/kconfig"
	"github.com/kumo-go/status"
)

// Registry manages module registration, dependency ordering,
// phase chains, and registry lifecycle state.
//
// A Registry belongs to one Server. The Registry exposes only two
// lifecycle operations:
//
//   - Initialize builds the registry and initializes all modules.
//   - Finalize finalizes initialized modules in reverse dependency order.
//
// Build is an internal implementation detail of Initialize.
//
// Registry.mu protects the registration structures during Prepare.
// LockToken protects lifecycle transitions and coordinates module
// service execution with registry initialization and finalization.
type Registry struct {
	// mu protects the registration structures:
	// modules, order, built, and phaseModules.
	//
	// It is primarily used during Prepare and while Initialize
	// transitions the registry out of Prepare.
	mu sync.RWMutex

	// lifecycleMu serializes Initialize and Finalize.
	// It prevents Finalize from running while Initialize is
	// executing module initialization callbacks.
	lifecycleMu sync.Mutex

	prefix string

	// phase is shared by the Registry and all registered modules.
	// Modules must retain this exact token pointer.
	phase LockToken

	modules map[string]Module
	order   []string
	built   bool

	phaseModules [PHASE_SEQ_COUNT][]Module

	// initOnce and finalizeOnce make the lifecycle operations
	// one-shot operations.
	initOnce     sync.Once
	initErr      status.Status
	finalizeOnce sync.Once
	finalizeErr  status.Status

	// initialized records modules whose Initialize operation
	// completed successfully, in initialization order.
	// Finalize consumes this list in reverse order.
	initialized []string

	startupErr atomic.Pointer[status.Status]
}

// DebugSnapshot is an immutable snapshot of Registry metadata.
type DebugSnapshot struct {
	Phase        RegistryPhase
	ModuleNames  []string
	PhaseModules [PHASE_SEQ_COUNT][]string
	StartupError status.Status
}

// NewRegistry creates an empty Registry.
//
// The initial lifecycle state is Prepare. Modules can be registered
// until Initialize starts.
func NewRegistry() *Registry {
	return &Registry{
		modules: make(map[string]Module),
		phase: LockToken{
			Phase: RegistryPrepare,
		},
	}
}

// Phase returns the current Registry lifecycle phase.
func (r *Registry) Phase() RegistryPhase {
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	return r.phase.Phase
}

// SetStartupError records the startup error.
//
// Passing an OK status clears the recorded error.
func (r *Registry) SetStartupError(st status.Status) status.Status {
	if st.Ok() {
		r.startupErr.Store(nil)
		return status.OkStatus()
	}

	snapshot := st
	r.startupErr.Store(&snapshot)
	return status.OkStatus()
}

// StartupError returns the recorded startup error.
func (r *Registry) StartupError() status.Status {
	if st := r.startupErr.Load(); st != nil {
		return *st
	}

	return status.OkStatus()
}

// Add registers a module.
//
// Add is only allowed during Prepare. Calling it after Initialize
// has started is a programming error and causes a panic.
//
// The Registry assigns its shared LockToken to the module before
// publishing the module in the registration map.
func (r *Registry) Add(m Module) status.Status {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Keep the token read lock for the entire registration operation.
	// Initialize acquires the token write lock before leaving Prepare.
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	if r.phase.Phase != RegistryPrepare {
		panic("module: cannot add module after registry preparation")
	}

	if st := r.validateModuleLocked(m); st.IsError() {
		return st
	}

	m.SetToken(&r.phase)

	name := m.Name()
	r.modules[name] = m

	r.built = false
	r.order = nil
	r.phaseModules = [PHASE_SEQ_COUNT][]Module{}

	return status.OkStatus()
}

// AddModules registers multiple modules atomically.
//
// If any module is invalid or duplicated, none of the modules are
// added and no module receives the Registry token.
func (r *Registry) AddModules(modules ...Module) status.Status {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Keep the token read lock for the entire registration operation.
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	if r.phase.Phase != RegistryPrepare {
		panic("module: cannot add modules after registry preparation")
	}

	names := make(map[string]struct{}, len(modules))

	// Validate the complete batch before changing Registry state.
	for _, m := range modules {
		if st := r.validateModuleLocked(m); st.IsError() {
			return st
		}

		name := m.Name()
		if _, exists := names[name]; exists {
			return status.AlreadyExistsErrorf(
				"module %q appears more than once in registration batch",
				name,
			)
		}

		names[name] = struct{}{}
	}

	// All modules are valid. Assign the shared token and register them.
	for _, m := range modules {
		m.SetToken(&r.phase)
		r.modules[m.Name()] = m
	}

	if len(modules) > 0 {
		r.built = false
		r.order = nil
		r.phaseModules = [PHASE_SEQ_COUNT][]Module{}
	}

	return status.OkStatus()
}

// validateModuleLocked validates a module before registration.
//
// The caller must hold r.mu.
func (r *Registry) validateModuleLocked(m Module) status.Status {
	if moduleIsNil(m) {
		return status.InvalidArgumentErrorf("cannot register nil module")
	}

	name := m.Name()
	if name == "" {
		return status.InvalidArgumentErrorf(
			"module name must not be empty",
		)
	}

	if _, exists := r.modules[name]; exists {
		return status.AlreadyExistsErrorf(
			"module %q already registered", name,
		)
	}

	return status.OkStatus()
}

// moduleIsNil detects both nil interfaces and typed nil values.
func moduleIsNil(m Module) bool {
	if m == nil {
		return true
	}

	v := reflect.ValueOf(m)

	switch v.Kind() {
	case reflect.Chan,
		reflect.Func,
		reflect.Interface,
		reflect.Map,
		reflect.Pointer,
		reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

// build resolves module dependencies and constructs all phase chains.
//
// This method does not acquire locks or modify lifecycle state.
// Initialize calls it while holding the Registry token write lock,
// after Add has been excluded and the registry has entered SafeMode.
//
// Modules are appended to each phase in topological order.
// Only PHASE_EXECUTEABLE declarations are added to execution chains.
// PHASE_VARIABLE declarations do not enter execution chains.
//
// The caller must ensure that the registration structures are stable.
func (r *Registry) build() status.Status {
	order, err := r.topologicalOrderLocked()
	if err != nil {
		return status.FailedPreconditionErrorf(
			"cannot build module registry: %v", err,
		)
	}

	var phaseModules [PHASE_SEQ_COUNT][]Module

	for _, name := range order {
		m := r.modules[name]

		for _, phase := range m.Phases() {
			if phase.PhaseSeq >= PHASE_SEQ_COUNT {
				return status.InvalidArgumentErrorf(
					"module %q declares invalid phase sequence %d",
					name,
					phase.PhaseSeq,
				)
			}

			switch phase.ShouldRun {
			case PHASE_EXECUTEABLE:
				phaseModules[phase.PhaseSeq] = append(
					phaseModules[phase.PhaseSeq],
					m,
				)

			case PHASE_VARIABLE:
				// Variable providers are not part of execution chains.

			default:
				return status.InvalidArgumentErrorf(
					"module %q declares invalid phase mode %d",
					name,
					phase.ShouldRun,
				)
			}
		}
	}

	// Publish the completed build result only after all validation
	// and phase-chain construction have succeeded.
	r.order = order
	r.phaseModules = phaseModules
	r.built = true

	return status.OkStatus()
}

// Initialize builds the Registry and initializes all registered modules.
//
// Initialize is a one-shot operation. Concurrent calls wait for the
// first call to complete and receive the same result.
//
// The operation performs the following steps:
//
//  1. Acquire Registry.mu and the token write lock.
//  2. Transition from Prepare to SafeMode.
//  3. Release Registry.mu while retaining the token write lock.
//  4. Build dependency order and phase execution chains.
//  5. Release the token write lock.
//  6. Initialize modules in dependency order.
//  7. Record each successfully initialized module.
//  8. Transition to Initialized after all modules succeed.
//
// The token write lock prevents module services from entering while
// the Registry is being built or while its lifecycle state changes.
func (r *Registry) Initialize() status.Status {
	r.initOnce.Do(func() {
		r.lifecycleMu.Lock()
		defer r.lifecycleMu.Unlock()

		r.initErr = r.initialize()
	})

	return r.initErr
}

// initialize implements the one-shot initialization operation.
func (r *Registry) initialize() status.Status {
	// Use the same lock order as Add: Registry.mu, then LockToken.
	r.mu.Lock()
	r.phase.registryLock()

	if r.phase.Phase != RegistryPrepare {
		phase := r.phase.Phase

		r.phase.registryUnlock()
		r.mu.Unlock()

		return status.FailedPreconditionErrorf(
			"cannot initialize registry in phase %d",
			phase,
		)
	}

	// SafeMode prevents module services from running during initialization.
	r.phase.Phase = RegistrySafeMode

	// The token write lock now prevents Add from modifying the registry.
	// Registry.mu is no longer needed by build or module initialization.
	r.mu.Unlock()

	// Build is intentionally lock-free. The token write lock protects
	// the registry structures from concurrent registration and services.
	if st := r.build(); st.IsError() {
		r.setStartupErrorLocked(st)
		r.phase.Phase = RegistryFailed
		r.phase.registryUnlock()
		return st
	}

	// The registration structures and phase chains are now complete.
	// Release the token before invoking module initialization callbacks.
	r.phase.registryUnlock()

	for _, name := range r.order {
		if st := r.modules[name].Initialize(); !st.Ok() {
			r.setStartupErrorLocked(st)

			// Prevent new module services from entering.
			r.phase.registryLock()
			r.phase.Phase = RegistryFailed
			r.phase.registryUnlock()

			// Successfully initialized modules remain recorded.
			// Finalize will release them in reverse initialization order.
			return st
		}

		// Record the module immediately after successful initialization.
		r.initialized = append(r.initialized, name)
	}

	r.clearStartupErrorLocked()

	r.phase.registryLock()
	r.phase.Phase = RegistryInitialized
	r.phase.registryUnlock()

	return status.OkStatus()
}

// Finalize finalizes all successfully initialized modules in reverse
// initialization order.
//
// Finalize attempts cleanup regardless of the current Registry phase.
// Only modules recorded in initialized are finalized.
//
// Each module is removed from the initialized list before its
// Finalize callback is invoked. A failed callback does not prevent
// the remaining modules from being finalized.
func (r *Registry) Finalize() status.Status {
	r.finalizeOnce.Do(func() {
		r.lifecycleMu.Lock()
		defer r.lifecycleMu.Unlock()

		r.finalizeErr = r.finalize()
	})

	return r.finalizeErr
}

// finalize implements the one-shot finalization operation.
func (r *Registry) finalize() status.Status {
	// Prevent new module services from entering and wait for active
	// services to finish before starting module finalization.
	r.phase.registryLock()

	r.phase.Phase = RegistryFinalizing

	// Take ownership of the successfully initialized module list.
	// The lifecycle mutex guarantees Initialize cannot modify it here.
	initialized := r.initialized
	r.initialized = nil

	r.phase.registryUnlock()

	var firstErr status.Status

	// initialized is in initialization order.
	// Finalize in reverse order.
	for i := len(initialized) - 1; i >= 0; i-- {
		name := initialized[i]
		m := r.modules[name]

		if moduleIsNil(m) {
			continue
		}

		if st := m.Finalize(); !st.Ok() {
			if firstErr.Ok() {
				firstErr = st
			}
		}
	}

	// Complete the lifecycle transition under the exclusive lock.
	r.phase.registryLock()
	defer r.phase.registryUnlock()

	if !firstErr.Ok() {
		r.setStartupErrorLocked(firstErr)
		r.phase.Phase = RegistryFailed
		return firstErr
	}

	r.clearStartupErrorLocked()
	r.phase.Phase = RegistryFinalized

	return status.OkStatus()
}

// Get returns a registered module by name.
//
// This business API is only available in Initialized.
// The phase check and map lookup are protected by the same token
// read lock so that Finalize cannot begin between the two operations.
func (r *Registry) Get(name string) Module {
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	r.mustInitializedLocked()
	return r.modules[name]
}

// Has reports whether a module is registered.
func (r *Registry) Has(name string) bool {
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	r.mustInitializedLocked()

	_, ok := r.modules[name]
	return ok
}

// Len returns the number of registered modules.
func (r *Registry) Len() int {
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	r.mustInitializedLocked()
	return len(r.modules)
}

// Modules returns all registered modules in unspecified order.
func (r *Registry) Modules() []Module {
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	r.mustInitializedLocked()
	return r.modulesSnapshot()
}

// SortedModules returns all modules in dependency order.
func (r *Registry) SortedModules() []Module {
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	r.mustInitializedLocked()
	return r.sortedModulesSnapshot()
}

// Names returns module names in dependency order.
func (r *Registry) Names() []string {
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	r.mustInitializedLocked()
	return append([]string(nil), r.order...)
}

// PhaseModules returns the executable modules registered for a phase.
func (r *Registry) PhaseModules(phase PhaseSequence) []Module {
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	r.mustInitializedLocked()

	if phase >= PHASE_SEQ_COUNT {
		return nil
	}

	return append([]Module(nil), r.phaseModules[phase]...)
}

// AllPhaseModules returns copies of all phase execution chains.
func (r *Registry) AllPhaseModules() [PHASE_SEQ_COUNT][]Module {
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	r.mustInitializedLocked()
	return r.phaseModulesSnapshot()
}

// InternalGet returns a registered module by name.
//
// During Prepare, Registry.mu protects the registration map.
// After Prepare, the token read lock protects the lifecycle state
// and the registry lookup.
func (r *Registry) InternalGet(name string) Module {
	r.mu.RLock()

	r.phase.ModuleLock()
	phase := r.phase.Phase

	if phase == RegistryPrepare {
		r.phase.ModuleUnlock()
		defer r.mu.RUnlock()
		return r.modules[name]
	}

	r.mu.RUnlock()

	defer r.phase.ModuleUnlock()

	if !r.internalLookupAllowedLocked() {
		return nil
	}

	return r.modules[name]
}

// InternalHas reports whether a module is registered.
func (r *Registry) InternalHas(name string) bool {
	r.mu.RLock()

	r.phase.ModuleLock()
	phase := r.phase.Phase

	if phase == RegistryPrepare {
		r.phase.ModuleUnlock()
		defer r.mu.RUnlock()

		_, ok := r.modules[name]
		return ok
	}

	r.mu.RUnlock()

	defer r.phase.ModuleUnlock()

	if !r.internalLookupAllowedLocked() {
		return false
	}

	_, ok := r.modules[name]
	return ok
}

// InternalLen returns the number of registered modules.
func (r *Registry) InternalLen() int {
	r.mu.RLock()

	r.phase.ModuleLock()
	phase := r.phase.Phase

	if phase == RegistryPrepare {
		r.phase.ModuleUnlock()
		defer r.mu.RUnlock()
		return len(r.modules)
	}

	r.mu.RUnlock()

	defer r.phase.ModuleUnlock()

	if !r.internalLookupAllowedLocked() {
		return 0
	}

	return len(r.modules)
}

// InternalModules returns all registered modules in unspecified order.
func (r *Registry) InternalModules() []Module {
	r.mu.RLock()

	r.phase.ModuleLock()
	phase := r.phase.Phase

	if phase == RegistryPrepare {
		r.phase.ModuleUnlock()
		defer r.mu.RUnlock()
		return r.modulesSnapshot()
	}

	r.mu.RUnlock()

	defer r.phase.ModuleUnlock()

	if !r.internalLookupAllowedLocked() {
		return nil
	}

	return r.modulesSnapshot()
}

// InternalSortedModules returns modules in dependency order.
//
// Before initialization, it computes a temporary topological order
// without modifying Registry state.
func (r *Registry) InternalSortedModules() ([]Module, status.Status) {
	r.mu.RLock()

	r.phase.ModuleLock()
	phase := r.phase.Phase

	if phase != RegistryPrepare {
		r.mu.RUnlock()
		defer r.phase.ModuleUnlock()

		if !r.internalLookupAllowedLocked() {
			return nil, status.FailedPreconditionErrorf(
				"module registry is not available in phase %d",
				r.phase.Phase,
			)
		}

		return r.sortedModulesSnapshot(), status.OkStatus()
	}

	r.phase.ModuleUnlock()
	defer r.mu.RUnlock()

	if r.built {
		return r.sortedModulesSnapshot(), status.OkStatus()
	}

	order, err := r.topologicalOrderLocked()
	if err != nil {
		return nil, status.FailedPreconditionErrorf(
			"cannot sort modules: %v", err,
		)
	}

	return r.modulesForOrderLocked(order), status.OkStatus()
}

// InternalNames returns module names in dependency order.
//
// Before initialization, it computes a temporary topological order.
func (r *Registry) InternalNames() ([]string, status.Status) {
	r.mu.RLock()

	r.phase.ModuleLock()
	phase := r.phase.Phase

	if phase != RegistryPrepare {
		r.mu.RUnlock()
		defer r.phase.ModuleUnlock()

		if !r.internalLookupAllowedLocked() {
			return nil, status.FailedPreconditionErrorf(
				"module registry is not available in phase %d",
				r.phase.Phase,
			)
		}

		return append([]string(nil), r.order...), status.OkStatus()
	}

	r.phase.ModuleUnlock()
	defer r.mu.RUnlock()

	if r.built {
		return append([]string(nil), r.order...), status.OkStatus()
	}

	order, err := r.topologicalOrderLocked()
	if err != nil {
		return nil, status.FailedPreconditionErrorf(
			"cannot sort module names: %v", err,
		)
	}

	return order, status.OkStatus()
}

// InternalPhaseModules returns the executable modules registered for
// a phase.
//
// Before initialization, the registration lock protects the lookup.
// After Prepare, the token read lock protects the lookup.
func (r *Registry) InternalPhaseModules(
	phase PhaseSequence,
) []Module {
	if phase >= PHASE_SEQ_COUNT {
		return nil
	}

	r.mu.RLock()

	r.phase.ModuleLock()
	current := r.phase.Phase

	if current == RegistryPrepare {
		r.phase.ModuleUnlock()
		defer r.mu.RUnlock()

		return append([]Module(nil), r.phaseModules[phase]...)
	}

	r.mu.RUnlock()
	defer r.phase.ModuleUnlock()

	if !r.internalLookupAllowedLocked() {
		return nil
	}

	return append([]Module(nil), r.phaseModules[phase]...)
}

// InternalAllPhaseModules returns copies of all phase execution chains.
func (r *Registry) InternalAllPhaseModules() [PHASE_SEQ_COUNT][]Module {
	r.mu.RLock()

	r.phase.ModuleLock()
	current := r.phase.Phase

	if current == RegistryPrepare {
		r.phase.ModuleUnlock()
		defer r.mu.RUnlock()

		return r.phaseModulesSnapshot()
	}

	r.mu.RUnlock()
	defer r.phase.ModuleUnlock()

	if !r.internalLookupAllowedLocked() {
		return [PHASE_SEQ_COUNT][]Module{}
	}

	return r.phaseModulesSnapshot()
}

// Debug returns a snapshot of Registry state.
//
// It is available throughout the Registry lifecycle.
func (r *Registry) Debug() DebugSnapshot {
	r.mu.RLock()

	r.phase.ModuleLock()
	current := r.phase.Phase

	if current == RegistryPrepare {
		r.phase.ModuleUnlock()
		defer r.mu.RUnlock()

		return r.debugSnapshot()
	}

	r.mu.RUnlock()
	defer r.phase.ModuleUnlock()

	return r.debugSnapshot()
}

// mustInitializedLocked panics unless the Registry is Initialized.
//
// The caller must hold the token read lock.
func (r *Registry) mustInitializedLocked() {
	if r.phase.Phase != RegistryInitialized {
		panic(fmt.Sprintf(
			"module: business registry getter called in phase %d",
			r.phase.Phase,
		))
	}
}

// internalLookupAllowedLocked reports whether internal lookups are
// permitted in the current lifecycle phase.
//
// The caller must hold the token read lock.
func (r *Registry) internalLookupAllowedLocked() bool {
	switch r.phase.Phase {
	case RegistrySafeMode,
		RegistryInitialized,
		RegistryFinalizing,
		RegistryFinalized,
		RegistryFailed:
		return true
	default:
		return false
	}
}

// modulesSnapshot returns a copy of all registered modules.
//
// The caller must hold the appropriate Registry or token read lock.
func (r *Registry) modulesSnapshot() []Module {
	result := make([]Module, 0, len(r.modules))

	for _, m := range r.modules {
		result = append(result, m)
	}

	return result
}

// sortedModulesSnapshot returns modules in dependency order.
//
// The caller must hold the appropriate read lock.
func (r *Registry) sortedModulesSnapshot() []Module {
	return r.modulesForOrderLocked(r.order)
}

// modulesForOrderLocked converts a module-name order into a module slice.
//
// The caller must hold the appropriate Registry lock.
func (r *Registry) modulesForOrderLocked(order []string) []Module {
	result := make([]Module, 0, len(order))

	for _, name := range order {
		result = append(result, r.modules[name])
	}

	return result
}

// phaseModulesSnapshot returns copies of all phase execution chains.
func (r *Registry) phaseModulesSnapshot() [PHASE_SEQ_COUNT][]Module {
	var result [PHASE_SEQ_COUNT][]Module

	for i := range r.phaseModules {
		result[i] = append([]Module(nil), r.phaseModules[i]...)
	}

	return result
}

// debugSnapshot builds a DebugSnapshot.
//
// The caller must hold the appropriate read lock.
func (r *Registry) debugSnapshot() DebugSnapshot {
	snapshot := DebugSnapshot{
		Phase:        r.phase.Phase,
		ModuleNames:  make([]string, 0, len(r.modules)),
		StartupError: r.StartupError(),
	}

	for name := range r.modules {
		snapshot.ModuleNames = append(snapshot.ModuleNames, name)
	}

	for i := range r.phaseModules {
		for _, m := range r.phaseModules[i] {
			snapshot.PhaseModules[i] = append(
				snapshot.PhaseModules[i],
				m.Name(),
			)
		}
	}

	return snapshot
}

// topologicalOrderLocked computes a Kahn topological order.
//
// A module is emitted only after all of its dependencies.
// The relative order of unrelated modules is unspecified.
//
// The caller must ensure that the registration map is stable.
func (r *Registry) topologicalOrderLocked() ([]string, error) {
	inDegree := make(map[string]int, len(r.modules))
	dependents := make(map[string][]string, len(r.modules))

	for name, m := range r.modules {
		deps := m.Dependencies()

		seen := make(map[string]struct{}, len(deps))
		unique := make([]string, 0, len(deps))

		for _, dep := range deps {
			if _, exists := seen[dep]; exists {
				continue
			}

			seen[dep] = struct{}{}
			unique = append(unique, dep)
		}

		inDegree[name] = len(unique)

		for _, dep := range unique {
			if dep == name {
				return nil, fmt.Errorf(
					"module %q depends on itself", name,
				)
			}

			if _, exists := r.modules[dep]; !exists {
				return nil, fmt.Errorf(
					"module %q depends on unregistered module %q",
					name,
					dep,
				)
			}

			dependents[dep] = append(dependents[dep], name)
		}
	}

	ready := make([]string, 0, len(r.modules))

	for name, degree := range inDegree {
		if degree == 0 {
			ready = append(ready, name)
		}
	}

	order := make([]string, 0, len(r.modules))

	for len(ready) > 0 {
		name := ready[0]
		ready = ready[1:]

		order = append(order, name)

		for _, dependent := range dependents[name] {
			inDegree[dependent]--

			if inDegree[dependent] == 0 {
				ready = append(ready, dependent)
			}
		}
	}

	if len(order) != len(r.modules) {
		var cyclic []string

		for name, degree := range inDegree {
			if degree > 0 {
				cyclic = append(cyclic, name)
			}
		}

		return nil, fmt.Errorf(
			"dependency cycle detected among modules: %v",
			cyclic,
		)
	}

	return order, nil
}

// SetPrefix sets the configuration key prefix watched by the Registry.
func (r *Registry) SetPrefix(p string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.prefix = p
}

// Prefix returns the configuration key prefix watched by the Registry.
func (r *Registry) Prefix() string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.prefix
}

// ChangeValidate validates the configuration change for registered modules.
//
// The Registry invokes every module's ChangeValidate in dependency order.
// If any module fails validation, the operation stops immediately.
func (r *Registry) ChangeValidate(
	onlineConf *kconfig.ConfigView,
	loadConf *kconfig.ConfigView,
) status.Status {
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	if !r.internalLookupAllowedLocked() {
		return status.FailedPreconditionErrorf(
			"cannot validate configuration in registry phase %d",
			r.phase.Phase,
		)
	}

	for _, m := range r.sortedModulesSnapshot() {
		if st := m.ChangeValidate(onlineConf, loadConf); st.IsError() {
			return st
		}
	}

	return status.OkStatus()
}

// Apply applies the configuration change to registered modules.
//
// The Registry invokes every module's Apply in dependency order.
func (r *Registry) Apply(
	onlineConf *kconfig.ConfigView,
	loadConf *kconfig.ConfigView,
) {
	r.phase.ModuleLock()
	defer r.phase.ModuleUnlock()

	if !r.internalLookupAllowedLocked() {
		return
	}

	for _, m := range r.sortedModulesSnapshot() {
		m.Apply(onlineConf, loadConf)
	}
}

// setStartupErrorLocked records a startup error.
//
// The method name is retained for compatibility with existing internal
// call sites. startupErr is atomic and does not require Registry.mu.
func (r *Registry) setStartupErrorLocked(st status.Status) {
	if st.Ok() {
		r.startupErr.Store(nil)
		return
	}

	snapshot := st
	r.startupErr.Store(&snapshot)
}

// clearStartupErrorLocked clears the recorded startup error.
func (r *Registry) clearStartupErrorLocked() {
	r.startupErr.Store(nil)
}
