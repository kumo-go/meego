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
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"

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
	RegistryFailed
)

// Registry manages module registration, dependency ordering,
// phase chains, and registry lifecycle state.
//
// A Registry belongs to one Server. It does not initialize or finalize
// modules; those operations are managed by the server startup lifecycle.
type Registry struct {
	mu sync.RWMutex

	prefix string
	phase  atomic.Uint32

	modules map[string]Module
	order   []string
	built   bool

	phaseModules [PHASE_SEQ_COUNT][]Module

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
func NewRegistry() *Registry {
	r := &Registry{
		modules: make(map[string]Module),
	}
	r.phase.Store(uint32(RegistryPrepare))
	return r
}

// Phase returns the current Registry phase.
func (r *Registry) Phase() RegistryPhase {
	return RegistryPhase(r.phase.Load())
}

// SetPhase updates the Registry lifecycle phase.
//
// The transition graph is controlled by the server startup lifecycle.
// Once the Registry leaves Prepare, it cannot return to Prepare.
//
// Initialized requires Build to have completed successfully.
func (r *Registry) SetPhase(next RegistryPhase) status.Status {
	if next > RegistryFailed {
		return status.InvalidArgumentErrorf(
			"invalid registry phase: %d", next,
		)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	current := RegistryPhase(r.phase.Load())

	if current != RegistryPrepare && next == RegistryPrepare {
		return status.FailedPreconditionErrorf(
			"registry cannot return to Prepare from phase %d", current,
		)
	}

	if next == RegistryInitialized && !r.built {
		return status.FailedPreconditionErrorf(
			"registry must be built before entering Initialized",
		)
	}

	r.phase.Store(uint32(next))
	return status.OkStatus()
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
// Add is only allowed during Prepare. Calling it in any other phase
// is a programming error and causes a panic.
func (r *Registry) Add(m Module) status.Status {
	r.mu.Lock()
	defer r.mu.Unlock()

	if RegistryPhase(r.phase.Load()) != RegistryPrepare {
		panic("module: cannot add module after registry preparation")
	}

	if st := r.validateModuleLocked(m); st.IsError() {
		return st
	}

	name := m.Name()
	r.modules[name] = m
	r.built = false
	r.order = nil
	r.phaseModules = [PHASE_SEQ_COUNT][]Module{}

	return status.OkStatus()
}

// AddModules registers multiple modules atomically.
//
// If any module is invalid or duplicated, none of the modules are added.
func (r *Registry) AddModules(modules ...Module) status.Status {
	r.mu.Lock()
	defer r.mu.Unlock()

	if RegistryPhase(r.phase.Load()) != RegistryPrepare {
		panic("module: cannot add modules after registry preparation")
	}

	names := make(map[string]struct{}, len(modules))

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

	for _, m := range modules {
		r.modules[m.Name()] = m
	}

	if len(modules) > 0 {
		r.built = false
		r.order = nil
		r.phaseModules = [PHASE_SEQ_COUNT][]Module{}
	}

	return status.OkStatus()
}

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

func moduleIsNil(m Module) bool {
	if m == nil {
		return true
	}

	v := reflect.ValueOf(m)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface,
		reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

// Build resolves module dependencies and constructs all phase chains.
//
// Modules are appended to each phase in topological order.
// Only PHASE_EXECUTEABLE declarations are added to execution chains.
// PHASE_VARIABLE declarations do not enter execution chains.
func (r *Registry) Build() status.Status {
	r.mu.Lock()
	defer r.mu.Unlock()

	if RegistryPhase(r.phase.Load()) != RegistryPrepare {
		return status.FailedPreconditionErrorf(
			"registry can only be built during Prepare",
		)
	}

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

	r.order = order
	r.phaseModules = phaseModules
	r.built = true

	return status.OkStatus()
}

// Get returns a registered module by name.
//
// This business API is only available after initialization.
// Calling it in any other phase causes a panic.
func (r *Registry) Get(name string) Module {
	r.mustInitialized()
	return r.modules[name]
}

// Has reports whether a module is registered.
func (r *Registry) Has(name string) bool {
	r.mustInitialized()
	_, ok := r.modules[name]
	return ok
}

// Len returns the number of registered modules.
func (r *Registry) Len() int {
	r.mustInitialized()
	return len(r.modules)
}

// Modules returns all registered modules in unspecified order.
func (r *Registry) Modules() []Module {
	r.mustInitialized()
	return r.modulesSnapshot()
}

// SortedModules returns all modules in dependency order.
func (r *Registry) SortedModules() []Module {
	r.mustInitialized()
	return r.sortedModulesSnapshot()
}

// Names returns module names in dependency order.
func (r *Registry) Names() []string {
	r.mustInitialized()
	return append([]string(nil), r.order...)
}

// PhaseModules returns the executable modules registered for a phase.
func (r *Registry) PhaseModules(phase PhaseSequence) []Module {
	r.mustInitialized()

	if phase >= PHASE_SEQ_COUNT {
		return nil
	}

	return append([]Module(nil), r.phaseModules[phase]...)
}

// AllPhaseModules returns copies of all phase execution chains.
func (r *Registry) AllPhaseModules() [PHASE_SEQ_COUNT][]Module {
	r.mustInitialized()

	var result [PHASE_SEQ_COUNT][]Module
	for i := range r.phaseModules {
		result[i] = append([]Module(nil), r.phaseModules[i]...)
	}
	return result
}

// InternalGet returns a registered module by name.
//
// It is available throughout the Registry lifecycle.
func (r *Registry) InternalGet(name string) Module {
	if r.isInitialized() {
		return r.modules[name]
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.modules[name]
}

// InternalHas reports whether a module is registered.
func (r *Registry) InternalHas(name string) bool {
	if r.isInitialized() {
		_, ok := r.modules[name]
		return ok
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	_, ok := r.modules[name]
	return ok
}

// InternalLen returns the number of registered modules.
func (r *Registry) InternalLen() int {
	if r.isInitialized() {
		return len(r.modules)
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return len(r.modules)
}

// InternalModules returns all registered modules in unspecified order.
func (r *Registry) InternalModules() []Module {
	if r.isInitialized() {
		return r.modulesSnapshot()
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.modulesSnapshot()
}

// InternalSortedModules returns modules in dependency order.
//
// Before Build, it computes a temporary topological order without
// modifying Registry state.
func (r *Registry) InternalSortedModules() ([]Module, status.Status) {
	if r.isInitialized() {
		return r.sortedModulesSnapshot(), status.OkStatus()
	}

	r.mu.RLock()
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
// Before Build, it computes a temporary topological order.
func (r *Registry) InternalNames() ([]string, status.Status) {
	if r.isInitialized() {
		return append([]string(nil), r.order...), status.OkStatus()
	}

	r.mu.RLock()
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

// InternalPhaseModules returns the executable modules registered for a phase.
func (r *Registry) InternalPhaseModules(
	phase PhaseSequence,
) []Module {
	if phase >= PHASE_SEQ_COUNT {
		return nil
	}

	if r.isInitialized() {
		return append([]Module(nil), r.phaseModules[phase]...)
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return append([]Module(nil), r.phaseModules[phase]...)
}

// InternalAllPhaseModules returns copies of all phase execution chains.
func (r *Registry) InternalAllPhaseModules() [PHASE_SEQ_COUNT][]Module {
	if r.isInitialized() {
		return r.phaseModulesSnapshot()
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.phaseModulesSnapshot()
}

// Debug returns a snapshot of Registry state.
//
// It is available throughout the Registry lifecycle.
func (r *Registry) Debug() DebugSnapshot {
	if r.isInitialized() {
		return r.debugSnapshot()
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.debugSnapshot()
}

func (r *Registry) mustInitialized() {
	if !r.isInitialized() {
		panic(fmt.Sprintf(
			"module: business registry getter called in phase %d",
			r.Phase(),
		))
	}
}

func (r *Registry) isInitialized() bool {
	return RegistryPhase(r.phase.Load()) == RegistryInitialized
}

func (r *Registry) modulesSnapshot() []Module {
	result := make([]Module, 0, len(r.modules))
	for _, m := range r.modules {
		result = append(result, m)
	}
	return result
}

func (r *Registry) sortedModulesSnapshot() []Module {
	return r.modulesForOrderLocked(r.order)
}

func (r *Registry) modulesForOrderLocked(order []string) []Module {
	result := make([]Module, 0, len(order))
	for _, name := range order {
		result = append(result, r.modules[name])
	}
	return result
}

func (r *Registry) phaseModulesSnapshot() [PHASE_SEQ_COUNT][]Module {
	var result [PHASE_SEQ_COUNT][]Module

	for i := range r.phaseModules {
		result[i] = append([]Module(nil), r.phaseModules[i]...)
	}

	return result
}

func (r *Registry) debugSnapshot() DebugSnapshot {
	snapshot := DebugSnapshot{
		Phase:        RegistryPhase(r.phase.Load()),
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
// Caller must hold r.mu or r.mu.RLock.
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

func (r *Registry) SetPrefix(p string) {
	r.prefix = p
}

// Prefix returns the configuration key prefix watched by the registry.
//
// It returns an empty prefix because the registry delegates prefix
// matching to its registered modules.
func (r *Registry) Prefix() string {
	return r.prefix
}

// ChangeValidate validates the configuration change for registered modules.
//
// The registry invokes every module's ChangeValidate in dependency order.
// If any module fails validation, the operation stops immediately.
func (r *Registry) ChangeValidate(
	onlineConf *kconfig.ConfigView,
	loadConf *kconfig.ConfigView,
) status.Status {
	for _, m := range r.sortedModulesSnapshot() {
		if st := m.ChangeValidate(onlineConf, loadConf); st.IsError() {
			return st
		}
	}

	return status.OkStatus()
}

// Apply applies the configuration change to registered modules.
//
// The registry invokes every module's Apply in dependency order.
func (r *Registry) Apply(
	onlineConf *kconfig.ConfigView,
	loadConf *kconfig.ConfigView,
) {
	for _, m := range r.sortedModulesSnapshot() {
		m.Apply(onlineConf, loadConf)
	}
}

// Initialize initializes all registered modules in dependency order.
//
// The registry enters SafeMode before initialization starts. It enters
// Initialized only after every module has been initialized successfully.
func (r *Registry) Initialize() status.Status {
	r.mu.Lock()
	defer r.mu.Unlock()

	phase := RegistryPhase(r.phase.Load())

	if phase != RegistryPrepare {
		if phase == RegistryFailed {
			if st := r.startupErr.Load(); st != nil {
				return *st
			}
			return status.OkStatus()
		}
		return status.OkStatus()
	}

	if !r.built {
		return status.FailedPreconditionErrorf(
			"module registry has not been built",
		)
	}

	r.phase.Store(uint32(RegistrySafeMode))

	for _, name := range r.order {
		if st := r.modules[name].Initialize(); !st.Ok() {
			r.setStartupErrorLocked(st)
			r.phase.Store(uint32(RegistryFailed))
			return st
		}
	}

	r.clearStartupErrorLocked()
	r.phase.Store(uint32(RegistryInitialized))

	return status.OkStatus()
}

// Finalize finalizes all initialized modules in reverse dependency order.
//
// The registry enters SafeMode before finalization starts. It enters
// Finalized only after every module has been finalized successfully.
func (r *Registry) Finalize() status.Status {
	r.mu.Lock()
	defer r.mu.Unlock()

	phase := RegistryPhase(r.phase.Load())

	switch phase {
	case RegistryPrepare:
		return status.OkStatus()

	case RegistryFailed:
		if st := r.startupErr.Load(); st != nil {
			return *st
		}
		return status.OkStatus()

	case RegistryInitialized:
		// Continue with finalization.

	default:
		// SafeMode and Finalized are idempotent.
		return status.OkStatus()
	}

	r.phase.Store(uint32(RegistrySafeMode))

	var firstErr status.Status

	for i := len(r.order) - 1; i >= 0; i-- {
		if st := r.modules[r.order[i]].Finalize(); !st.Ok() {
			if firstErr.Ok() {
				firstErr = st
			}
		}
	}

	if !firstErr.Ok() {
		r.setStartupErrorLocked(firstErr)
		r.phase.Store(uint32(RegistryFailed))
		return firstErr
	}

	r.clearStartupErrorLocked()
	r.phase.Store(uint32(RegistryFinalized))

	return status.OkStatus()
}

func (r *Registry) setStartupErrorLocked(st status.Status) {
	if st.Ok() {
		r.startupErr.Store(nil)
		return
	}

	snapshot := st
	r.startupErr.Store(&snapshot)
}

func (r *Registry) clearStartupErrorLocked() {
	r.startupErr.Store(nil)
}
