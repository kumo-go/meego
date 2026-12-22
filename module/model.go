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
	"sync"

	"github.com/kumo-go/kconfig"
	"github.com/kumo-go/status"
)

// PhaseSequence identifies an HTTP request processing phase.
//
// A request passes through these phases in declaration order. Modules can
// participate in one or more phases by declaring them through Phases().
//
// The phase sequence defines the execution order between different phases.
// The relative execution order of modules within the same phase is determined
// by the module dependency order.
type PhaseSequence uint8

const (
	// PHASE_POST_READ runs after the complete request header has been read.
	// It is intended for processing that requires the complete request header
	// but must happen before server-level rewrite processing.
	PHASE_POST_READ PhaseSequence = iota

	// PHASE_SERVER_REWRITE runs server-level rewrite handlers.
	// It allows request processing rules to modify the request before
	// location configuration is selected.
	PHASE_SERVER_REWRITE

	// PHASE_FIND_CONFIG selects the location configuration for the request.
	// It resolves the request URI against the configured locations and
	// determines the configuration used by subsequent request phases.
	PHASE_FIND_CONFIG

	// PHASE_REWRITE runs location-level rewrite handlers.
	// It processes rewrite rules associated with the selected location.
	PHASE_REWRITE

	// PHASE_POST_REWRITE checks whether the URI has changed and whether
	// location configuration needs to be re-evaluated.
	// It supports request processing flows in which rewrite operations
	// require another location configuration lookup.
	PHASE_POST_REWRITE

	// PHASE_PRE_ACCESS runs before access control checks.
	// It is intended for preliminary request controls such as request
	// rate limiting and connection limiting.
	PHASE_PRE_ACCESS

	// PHASE_ACCESS runs access control handlers.
	// It performs request authorization and access restriction checks,
	// such as IP allowlist and denylist evaluation.
	PHASE_ACCESS

	// PHASE_POST_ACCESS processes the results of access control checks.
	// It provides a stage for handling or finalizing access control results
	// before request content processing begins.
	PHASE_POST_ACCESS

	// PHASE_PRE_CONTENT runs handlers before content generation.
	// It is intended for request preparation and content-selection operations
	// that must complete before a content handler is invoked.
	PHASE_PRE_CONTENT

	// PHASE_CONTENT generates the response content.
	// A content module handles the request and produces the response body
	// or otherwise completes the content-generation operation.
	PHASE_CONTENT

	// PHASE_LOG runs request logging handlers.
	// It is executed during request finalization and is intended for recording
	// request information and processing results.
	PHASE_LOG
	PHASE_SEQ_COUNT
)

// PhaseMode describes how a module participates in a phase.
//
// It distinguishes modules that execute as part of the request phase chain
// from modules that provide variable-resolution capabilities without being
// executed as ordinary phase handlers.
type PhaseMode int8

const (
	// PHASE_EXECUTEABLE indicates that the module participates in the
	// execution chain of the declared phase.
	// The registry includes the module in the corresponding phase chain,
	// and the request processor invokes it when that phase is executed.
	PHASE_EXECUTEABLE PhaseMode = iota

	// PHASE_VARIABLE indicates that the module provides variable-resolution
	// capabilities rather than executing as an ordinary phase handler.
	// Such a module remains registered and participates in the module
	// lifecycle, but is not added to the executable phase chain.
	PHASE_VARIABLE
)

// PhaseActive represents whether a module is active in a particular
// request processing phase.
//
// Phase activity is evaluated at request-processing time and is independent
// of the module's registered phase participation mode. A module may declare
// that it participates in a phase while remaining inactive for a particular
// request.
type PhaseActive int8

const (
	// PHASE_IDLE indicates that the module is inactive in the specified phase.
	// The request processor should skip the module for that phase.
	PHASE_IDLE PhaseActive = iota

	// PHASE_ACTIVE indicates that the module is active in the specified phase.
	// The request processor may invoke the module as part of that phase.
	PHASE_ACTIVE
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

// Phase declares a module's participation mode in a specific request phase.
//
// PhaseSeq identifies the request processing phase.
// ShouldRun specifies how the module participates in that phase:
//
//   - PHASE_EXECUTEABLE: the module is added to the executable phase chain.
//   - PHASE_VARIABLE: the module provides variable-resolution capabilities
//     and is not added to the executable phase chain.
//
// A module may declare multiple Phase entries to describe its participation
// in different phases.
type Phase struct {
	// PhaseSeq identifies the request processing phase.
	PhaseSeq PhaseSequence

	// ShouldRun specifies the module's participation mode in this phase.
	// It determines whether the module is included in the executable
	// phase chain or provides variable-resolution capabilities only.
	ShouldRun PhaseMode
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

	// Phases returns the phases in which the module participates.
	//
	// Each entry declares a phase sequence and the module's participation
	// mode in that phase. Modules may participate in multiple phases.
	//
	// The registry uses this declaration to construct the phase chains
	// after module dependency ordering has been resolved.
	Phases() []Phase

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

	// ActiveMode reports whether the module is active in the specified phase.
	//
	// This method is evaluated during request processing. It allows a module
	// to determine dynamically whether it should execute for the current
	// request and phase.
	//
	// PHASE_ACTIVE means the module is active and may be invoked.
	// PHASE_IDLE means the module should be skipped.
	//
	// This runtime state is independent of the static participation mode
	// declared in Phases().
	ActiveMode(PhaseSequence) PhaseActive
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
