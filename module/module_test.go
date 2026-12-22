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
	"reflect"
	"testing"

	"github.com/kumo-go/kconfig"
	"github.com/kumo-go/status"
)

type registryTestModule struct {
	name          string
	dependencies  []string
	phases        []Phase
	initializeErr status.Status
	finalizeErr   status.Status
	initializeLog *[]string
	finalizeLog   *[]string
}

func newRegistryTestModule(name string, deps []string, phases ...Phase) *registryTestModule {
	return &registryTestModule{
		name:         name,
		dependencies: deps,
		phases:       phases,
	}
}

func (m *registryTestModule) Name() string {
	return m.name
}

func (m *registryTestModule) Type() Type {
	return 0
}

func (m *registryTestModule) Phases() []Phase {
	return m.phases
}

func (m *registryTestModule) Initialize() status.Status {
	if m.initializeLog != nil {
		*m.initializeLog = append(*m.initializeLog, m.name)
	}
	return m.initializeErr
}

func (m *registryTestModule) Finalize() status.Status {
	if m.finalizeLog != nil {
		*m.finalizeLog = append(*m.finalizeLog, m.name)
	}
	return m.finalizeErr
}

func (m *registryTestModule) Dependencies() []string {
	return m.dependencies
}

func (m *registryTestModule) ActiveMode(PhaseSequence) PhaseActive {
	return PHASE_ACTIVE
}

func (m *registryTestModule) Prefix() string {
	return ""
}

func (m *registryTestModule) ChangeValidate(
	*kconfig.ConfigView,
	*kconfig.ConfigView,
) status.Status {
	return status.OkStatus()
}

func (m *registryTestModule) Apply(
	*kconfig.ConfigView,
	*kconfig.ConfigView,
) {
}

func TestRegistryAdd(t *testing.T) {
	r := NewRegistry()

	m := newRegistryTestModule("module-a", nil)

	if st := r.Add(m); !st.Ok() {
		t.Fatalf("Add() failed: %v", st)
	}

	if got := r.InternalLen(); got != 1 {
		t.Fatalf("InternalLen() = %d, want 1", got)
	}

	if got := r.InternalGet("module-a"); got != m {
		t.Fatal("InternalGet() returned an unexpected module")
	}
}

func TestRegistryAddRejectsNil(t *testing.T) {
	r := NewRegistry()

	var m *registryTestModule

	st := r.Add(m)
	if !st.IsError() {
		t.Fatal("Add(nil) should return an error")
	}

	if got := r.InternalLen(); got != 0 {
		t.Fatalf("module count = %d, want 0", got)
	}
}

func TestRegistryAddRejectsDuplicate(t *testing.T) {
	r := NewRegistry()

	if st := r.Add(newRegistryTestModule("module-a", nil)); !st.Ok() {
		t.Fatalf("first Add() failed: %v", st)
	}

	st := r.Add(newRegistryTestModule("module-a", nil))
	if !st.IsError() {
		t.Fatal("Add() with duplicate name should return an error")
	}

	if got := r.InternalLen(); got != 1 {
		t.Fatalf("module count = %d, want 1", got)
	}
}

func TestRegistryAddModulesAtomic(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("module-a", nil)
	b := newRegistryTestModule("module-a", nil)

	st := r.AddModules(a, b)
	if !st.IsError() {
		t.Fatal("AddModules() should reject duplicate names")
	}

	if got := r.InternalLen(); got != 0 {
		t.Fatalf("module count = %d, want 0", got)
	}
}

func TestRegistryBuildDependencyOrderAndPhaseChains(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule(
		"module-a",
		nil,
		Phase{
			PhaseSeq:  PHASE_REWRITE,
			ShouldRun: PHASE_EXECUTEABLE,
		},
	)

	b := newRegistryTestModule(
		"module-b",
		[]string{"module-a"},
		Phase{
			PhaseSeq:  PHASE_REWRITE,
			ShouldRun: PHASE_EXECUTEABLE,
		},
	)

	c := newRegistryTestModule(
		"module-c",
		nil,
		Phase{
			PhaseSeq:  PHASE_CONTENT,
			ShouldRun: PHASE_VARIABLE,
		},
	)

	if st := r.AddModules(b, a, c); !st.Ok() {
		t.Fatalf("AddModules() failed: %v", st)
	}

	if st := r.Build(); !st.Ok() {
		t.Fatalf("Build() failed: %v", st)
	}

	names, st := r.InternalNames()
	if !st.Ok() {
		t.Fatalf("InternalNames() failed: %v", st)
	}

	indexA := indexOf(names, "module-a")
	indexB := indexOf(names, "module-b")

	if indexA < 0 || indexB < 0 || indexA >= indexB {
		t.Fatalf("dependency order = %v, module-a must precede module-b", names)
	}

	rewriteModules := r.InternalPhaseModules(PHASE_REWRITE)
	if got, want := moduleNames(rewriteModules), []string{"module-a", "module-b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rewrite phase modules = %v, want %v", got, want)
	}

	contentModules := r.InternalPhaseModules(PHASE_CONTENT)
	if len(contentModules) != 0 {
		t.Fatalf("variable module must not enter executable phase chain: %v", moduleNames(contentModules))
	}

	if !r.built {
		t.Fatal("Build() should set built = true")
	}
}

func TestRegistryBuildRejectsMissingDependency(t *testing.T) {
	r := NewRegistry()

	if st := r.Add(newRegistryTestModule(
		"module-a",
		[]string{"missing"},
	)); !st.Ok() {
		t.Fatalf("Add() failed: %v", st)
	}

	st := r.Build()
	if !st.IsError() {
		t.Fatal("Build() should reject missing dependencies")
	}

	if r.built {
		t.Fatal("registry must not be built after Build() failure")
	}
}

func TestRegistryBuildRejectsDependencyCycle(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("module-a", []string{"module-b"})
	b := newRegistryTestModule("module-b", []string{"module-a"})

	if st := r.AddModules(a, b); !st.Ok() {
		t.Fatalf("AddModules() failed: %v", st)
	}

	st := r.Build()
	if !st.IsError() {
		t.Fatal("Build() should reject dependency cycles")
	}
}

func TestRegistryBuildRejectsInvalidPhase(t *testing.T) {
	r := NewRegistry()

	m := newRegistryTestModule(
		"module-a",
		nil,
		Phase{
			PhaseSeq:  PHASE_SEQ_COUNT,
			ShouldRun: PHASE_EXECUTEABLE,
		},
	)

	if st := r.Add(m); !st.Ok() {
		t.Fatalf("Add() failed: %v", st)
	}

	st := r.Build()
	if !st.IsError() {
		t.Fatal("Build() should reject invalid phase sequence")
	}
}

func TestRegistryInitializeRequiresBuild(t *testing.T) {
	r := NewRegistry()

	if st := r.Add(newRegistryTestModule("module-a", nil)); !st.Ok() {
		t.Fatalf("Add() failed: %v", st)
	}

	st := r.Initialize()
	if !st.IsError() {
		t.Fatal("Initialize() should fail before Build()")
	}

	if got := r.Phase(); got != RegistryPrepare {
		t.Fatalf("phase = %v, want RegistryPrepare", got)
	}
}

func TestRegistryInitializeDependencyOrder(t *testing.T) {
	r := NewRegistry()

	var initializeLog []string

	a := newRegistryTestModule("module-a", nil)
	b := newRegistryTestModule("module-b", []string{"module-a"})

	a.initializeLog = &initializeLog
	b.initializeLog = &initializeLog

	if st := r.AddModules(b, a); !st.Ok() {
		t.Fatalf("AddModules() failed: %v", st)
	}

	if st := r.Build(); !st.Ok() {
		t.Fatalf("Build() failed: %v", st)
	}

	if st := r.Initialize(); !st.Ok() {
		t.Fatalf("Initialize() failed: %v", st)
	}

	if want := []string{"module-a", "module-b"}; !reflect.DeepEqual(initializeLog, want) {
		t.Fatalf("initialize order = %v, want %v", initializeLog, want)
	}

	if got := r.Phase(); got != RegistryInitialized {
		t.Fatalf("phase = %v, want RegistryInitialized", got)
	}
}

func TestRegistryInitializeFailure(t *testing.T) {
	r := NewRegistry()

	var initializeLog []string

	a := newRegistryTestModule("module-a", nil)
	b := newRegistryTestModule("module-b", []string{"module-a"})

	a.initializeLog = &initializeLog
	b.initializeLog = &initializeLog
	b.initializeErr = status.InvalidArgumentErrorf("initialize failed")

	if st := r.AddModules(a, b); !st.Ok() {
		t.Fatalf("AddModules() failed: %v", st)
	}

	if st := r.Build(); !st.Ok() {
		t.Fatalf("Build() failed: %v", st)
	}

	st := r.Initialize()
	if !st.IsError() {
		t.Fatal("Initialize() should return the module initialization error")
	}

	if got := r.Phase(); got != RegistryFailed {
		t.Fatalf("phase = %v, want RegistryFailed", got)
	}

	if !r.StartupError().IsError() {
		t.Fatal("StartupError() should contain the initialization error")
	}

	if want := []string{"module-a", "module-b"}; !reflect.DeepEqual(initializeLog, want) {
		t.Fatalf("initialize order = %v, want %v", initializeLog, want)
	}

	// Repeated Initialize must not invoke modules again.
	if st := r.Initialize(); !st.IsError() {
		t.Fatal("repeated Initialize() should return the recorded error")
	}

	if want := []string{"module-a", "module-b"}; !reflect.DeepEqual(initializeLog, want) {
		t.Fatalf("modules initialized again: %v", initializeLog)
	}
}

func TestRegistryInitializeIsIdempotent(t *testing.T) {
	r := NewRegistry()

	var initializeLog []string

	m := newRegistryTestModule("module-a", nil)
	m.initializeLog = &initializeLog

	if st := r.Add(m); !st.Ok() {
		t.Fatalf("Add() failed: %v", st)
	}

	if st := r.Build(); !st.Ok() {
		t.Fatalf("Build() failed: %v", st)
	}

	for i := 0; i < 2; i++ {
		if st := r.Initialize(); !st.Ok() {
			t.Fatalf("Initialize() call %d failed: %v", i+1, st)
		}
	}

	if want := []string{"module-a"}; !reflect.DeepEqual(initializeLog, want) {
		t.Fatalf("initialize calls = %v, want %v", initializeLog, want)
	}
}

func TestRegistryFinalizeReverseDependencyOrder(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("module-a", nil)
	b := newRegistryTestModule("module-b", []string{"module-a"})
	c := newRegistryTestModule("module-c", []string{"module-b"})

	a.finalizeLog = &finalizeLog
	b.finalizeLog = &finalizeLog
	c.finalizeLog = &finalizeLog

	if st := r.AddModules(a, b, c); !st.Ok() {
		t.Fatalf("AddModules() failed: %v", st)
	}

	if st := r.Build(); !st.Ok() {
		t.Fatalf("Build() failed: %v", st)
	}

	if st := r.Initialize(); !st.Ok() {
		t.Fatalf("Initialize() failed: %v", st)
	}

	if st := r.Finalize(); !st.Ok() {
		t.Fatalf("Finalize() failed: %v", st)
	}

	if want := []string{"module-c", "module-b", "module-a"}; !reflect.DeepEqual(finalizeLog, want) {
		t.Fatalf("finalize order = %v, want %v", finalizeLog, want)
	}

	if got := r.Phase(); got != RegistryFinalized {
		t.Fatalf("phase = %v, want RegistryFinalized", got)
	}
}

func TestRegistryFinalizeContinuesAfterFailure(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("module-a", nil)
	b := newRegistryTestModule("module-b", []string{"module-a"})
	c := newRegistryTestModule("module-c", []string{"module-b"})

	a.finalizeLog = &finalizeLog
	b.finalizeLog = &finalizeLog
	c.finalizeLog = &finalizeLog

	b.finalizeErr = status.InvalidArgumentErrorf("finalize failed")

	if st := r.AddModules(a, b, c); !st.Ok() {
		t.Fatalf("AddModules() failed: %v", st)
	}

	if st := r.Build(); !st.Ok() {
		t.Fatalf("Build() failed: %v", st)
	}

	if st := r.Initialize(); !st.Ok() {
		t.Fatalf("Initialize() failed: %v", st)
	}

	st := r.Finalize()
	if !st.IsError() {
		t.Fatal("Finalize() should return the module finalization error")
	}

	if want := []string{"module-c", "module-b", "module-a"}; !reflect.DeepEqual(finalizeLog, want) {
		t.Fatalf("finalize order = %v, want %v", finalizeLog, want)
	}

	if got := r.Phase(); got != RegistryFailed {
		t.Fatalf("phase = %v, want RegistryFailed", got)
	}

	if !r.StartupError().IsError() {
		t.Fatal("StartupError() should contain the finalization error")
	}

	// Failed is terminal: repeated Finalize must not invoke modules again.
	if st := r.Finalize(); !st.IsError() {
		t.Fatal("repeated Finalize() should return the recorded error")
	}

	if want := []string{"module-c", "module-b", "module-a"}; !reflect.DeepEqual(finalizeLog, want) {
		t.Fatalf("modules finalized again: %v", finalizeLog)
	}
}

func TestRegistryFinalizeBeforeInitialize(t *testing.T) {
	r := NewRegistry()

	if st := r.Finalize(); !st.Ok() {
		t.Fatalf("Finalize() before Initialize() should succeed: %v", st)
	}

	if got := r.Phase(); got != RegistryPrepare {
		t.Fatalf("phase = %v, want RegistryPrepare", got)
	}
}

func TestRegistryFinalizeIsIdempotent(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	m := newRegistryTestModule("module-a", nil)
	m.finalizeLog = &finalizeLog

	if st := r.Add(m); !st.Ok() {
		t.Fatalf("Add() failed: %v", st)
	}

	if st := r.Build(); !st.Ok() {
		t.Fatalf("Build() failed: %v", st)
	}

	if st := r.Initialize(); !st.Ok() {
		t.Fatalf("Initialize() failed: %v", st)
	}

	for i := 0; i < 2; i++ {
		if st := r.Finalize(); !st.Ok() {
			t.Fatalf("Finalize() call %d failed: %v", i+1, st)
		}
	}

	if want := []string{"module-a"}; !reflect.DeepEqual(finalizeLog, want) {
		t.Fatalf("finalize calls = %v, want %v", finalizeLog, want)
	}
}

func TestRegistryStartupError(t *testing.T) {
	r := NewRegistry()

	if !r.StartupError().Ok() {
		t.Fatal("StartupError() should initially be OK")
	}

	expected := status.InvalidArgumentErrorf("startup failed")

	if st := r.SetStartupError(expected); !st.Ok() {
		t.Fatalf("SetStartupError() failed: %v", st)
	}

	if !r.StartupError().IsError() {
		t.Fatal("StartupError() should return the recorded error")
	}

	if st := r.SetStartupError(status.OkStatus()); !st.Ok() {
		t.Fatalf("clearing StartupError() failed: %v", st)
	}

	if !r.StartupError().Ok() {
		t.Fatal("StartupError() should be cleared")
	}
}

func indexOf(values []string, target string) int {
	for i, value := range values {
		if value == target {
			return i
		}
	}
	return -1
}

func moduleNames(modules []Module) []string {
	names := make([]string, 0, len(modules))
	for _, m := range modules {
		names = append(names, m.Name())
	}
	return names
}
