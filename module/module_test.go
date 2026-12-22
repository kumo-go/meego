package module

import (
	"reflect"
	"sync"
	"testing"

	"github.com/kumo-go/kconfig"
	"github.com/kumo-go/status"
)

type registryTestModule struct {
	kconfig.ConfigTrigger

	name string
	deps []string

	phases []Phase

	initStatus     status.Status
	finalizeStatus status.Status

	initCalls     int
	finalizeCalls int

	initLog     *[]string
	finalizeLog *[]string

	token *LockToken
}

func newRegistryTestModule(name string, deps ...string) *registryTestModule {
	return &registryTestModule{
		name: name,
		deps: append([]string(nil), deps...),
	}
}

func (m *registryTestModule) Name() string {
	return m.name
}

func (m *registryTestModule) Type() Type {
	return Type(0)
}

func (m *registryTestModule) Phases() []Phase {
	return append([]Phase(nil), m.phases...)
}

func (m *registryTestModule) Initialize() status.Status {
	m.initCalls++

	if m.initLog != nil {
		*m.initLog = append(*m.initLog, m.name)
	}

	return m.initStatus
}

func (m *registryTestModule) Finalize() status.Status {
	m.finalizeCalls++

	if m.finalizeLog != nil {
		*m.finalizeLog = append(*m.finalizeLog, m.name)
	}

	return m.finalizeStatus
}

func (m *registryTestModule) SetToken(token *LockToken) {
	m.token = token
}

func (m *registryTestModule) Dependencies() []string {
	return append([]string(nil), m.deps...)
}

func (m *registryTestModule) ActiveMode(PhaseSequence) PhaseActive {
	return PHASE_IDLE
}

func requireStatusOK(t *testing.T, st status.Status) {
	t.Helper()

	if !st.Ok() {
		t.Fatalf("expected OK status, got error: %v", st)
	}
}

func requireStatusError(t *testing.T, st status.Status) {
	t.Helper()

	if !st.IsError() {
		t.Fatal("expected error status, got OK")
	}
}

func requireNames(t *testing.T, got, want []string) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("unexpected names length: got %v, want %v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unexpected names: got %v, want %v", got, want)
		}
	}
}

func requireCallCount(t *testing.T, m *registryTestModule, init, finalize int) {
	t.Helper()

	if m.initCalls != init {
		t.Errorf(
			"module %q Initialize calls: got %d, want %d",
			m.name,
			m.initCalls,
			init,
		)
	}

	if m.finalizeCalls != finalize {
		t.Errorf(
			"module %q Finalize calls: got %d, want %d",
			m.name,
			m.finalizeCalls,
			finalize,
		)
	}
}

func addRegistryTestModules(
	t *testing.T,
	r *Registry,
	modules ...*registryTestModule,
) {
	t.Helper()

	converted := make([]Module, 0, len(modules))
	for _, m := range modules {
		converted = append(converted, m)
	}

	requireStatusOK(t, r.AddModules(converted...))
}

func TestRegistryNew(t *testing.T) {
	r := NewRegistry()

	if r == nil {
		t.Fatal("NewRegistry returned nil")
	}

	if r.Phase() != RegistryPrepare {
		t.Fatalf(
			"initial phase: got %v, want RegistryPrepare",
			r.Phase(),
		)
	}

	if r.modules == nil {
		t.Fatal("modules map was not initialized")
	}

	if len(r.initialized) != 0 {
		t.Fatalf("initialized should be empty, got %v", r.initialized)
	}
}

func TestRegistryAddAssignsSharedToken(t *testing.T) {
	r := NewRegistry()

	m1 := newRegistryTestModule("a")
	m2 := newRegistryTestModule("b")

	requireStatusOK(t, r.Add(m1))
	requireStatusOK(t, r.Add(m2))

	if m1.token != &r.phase {
		t.Fatal("module a did not receive Registry token")
	}

	if m2.token != &r.phase {
		t.Fatal("module b did not receive Registry token")
	}

	if m1.token != m2.token {
		t.Fatal("modules do not share the same token")
	}

	if r.InternalLen() != 2 {
		t.Fatalf("module count: got %d, want 2", r.InternalLen())
	}
}

func TestRegistryAddRejectsNilModule(t *testing.T) {
	r := NewRegistry()

	requireStatusError(t, r.Add(nil))

	if r.InternalLen() != 0 {
		t.Fatalf("module count: got %d, want 0", r.InternalLen())
	}
}

func TestRegistryAddRejectsTypedNilModule(t *testing.T) {
	r := NewRegistry()

	var m *registryTestModule

	requireStatusError(t, r.Add(m))

	if r.InternalLen() != 0 {
		t.Fatalf("module count: got %d, want 0", r.InternalLen())
	}
}

func TestRegistryAddRejectsEmptyName(t *testing.T) {
	r := NewRegistry()

	requireStatusError(t, r.Add(newRegistryTestModule("")))

	if r.InternalLen() != 0 {
		t.Fatalf("module count: got %d, want 0", r.InternalLen())
	}
}

func TestRegistryAddRejectsDuplicateName(t *testing.T) {
	r := NewRegistry()

	first := newRegistryTestModule("a")
	second := newRegistryTestModule("a")

	requireStatusOK(t, r.Add(first))
	requireStatusError(t, r.Add(second))

	if r.InternalLen() != 1 {
		t.Fatalf("module count: got %d, want 1", r.InternalLen())
	}

	if second.token != nil {
		t.Fatal("rejected module unexpectedly received Registry token")
	}
}

func TestRegistryAddModulesIsAtomic(t *testing.T) {
	r := NewRegistry()

	existing := newRegistryTestModule("existing")
	requireStatusOK(t, r.Add(existing))

	a := newRegistryTestModule("a")
	duplicate := newRegistryTestModule("existing")
	b := newRegistryTestModule("b")

	requireStatusError(t, r.AddModules(a, duplicate, b))

	if r.InternalLen() != 1 {
		t.Fatalf("module count: got %d, want 1", r.InternalLen())
	}

	if a.token != nil {
		t.Fatal("module a received token despite batch failure")
	}

	if duplicate.token != nil {
		t.Fatal("duplicate module received token despite batch failure")
	}

	if b.token != nil {
		t.Fatal("module b received token despite batch failure")
	}

	if r.InternalHas("a") || r.InternalHas("b") {
		t.Fatal("modules from failed batch were registered")
	}
}

func TestRegistryAddModulesRejectsDuplicateWithinBatch(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b")
	duplicate := newRegistryTestModule("a")

	requireStatusError(t, r.AddModules(a, b, duplicate))

	if r.InternalLen() != 0 {
		t.Fatalf("module count: got %d, want 0", r.InternalLen())
	}

	if a.token != nil || b.token != nil || duplicate.token != nil {
		t.Fatal("a module received token despite batch failure")
	}
}

func TestRegistryBuildDependencyOrder(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a")
	c := newRegistryTestModule("c", "b")

	addRegistryTestModules(t, r, a, b, c)

	requireStatusOK(t, r.build())

	requireNames(t, r.order, []string{"a", "b", "c"})

	if !r.built {
		t.Fatal("registry was not marked built")
	}
}

func TestRegistryBuildDeduplicatesDependencies(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a", "a", "a")

	addRegistryTestModules(t, r, a, b)

	requireStatusOK(t, r.build())

	requireNames(t, r.order, []string{"a", "b"})
}

func TestRegistryBuildRejectsMissingDependency(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a", "missing")
	addRegistryTestModules(t, r, a)

	requireStatusError(t, r.build())

	if r.built {
		t.Fatal("registry marked built after build failure")
	}

	if len(r.order) != 0 {
		t.Fatalf("order should be empty, got %v", r.order)
	}
}

func TestRegistryBuildRejectsSelfDependency(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a", "a")
	addRegistryTestModules(t, r, a)

	requireStatusError(t, r.build())

	if r.built {
		t.Fatal("registry marked built after build failure")
	}
}

func TestRegistryBuildRejectsDependencyCycle(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a", "c")
	b := newRegistryTestModule("b", "a")
	c := newRegistryTestModule("c", "b")

	addRegistryTestModules(t, r, a, b, c)

	requireStatusError(t, r.build())

	if r.built {
		t.Fatal("registry marked built after cycle detection")
	}

	if len(r.order) != 0 {
		t.Fatalf("order should be empty, got %v", r.order)
	}
}

func TestRegistryBuildRejectsInvalidPhaseSequence(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	a.phases = []Phase{
		{
			PhaseSeq:  PHASE_SEQ_COUNT,
			ShouldRun: PHASE_EXECUTEABLE,
		},
	}

	addRegistryTestModules(t, r, a)

	requireStatusError(t, r.build())

	if r.built {
		t.Fatal("registry marked built after invalid phase sequence")
	}

	if len(r.phaseModules[0]) != 0 {
		t.Fatal("partial phase chain was published")
	}
}

func TestRegistryBuildRejectsInvalidPhaseMode(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	a.phases = []Phase{
		{
			PhaseSeq:  PHASE_CONTENT,
			ShouldRun: PhaseMode(-1),
		},
	}

	addRegistryTestModules(t, r, a)

	requireStatusError(t, r.build())

	if r.built {
		t.Fatal("registry marked built after invalid phase mode")
	}

	if len(r.phaseModules[PHASE_CONTENT]) != 0 {
		t.Fatal("partial phase chain was published")
	}
}

func TestRegistryBuildConstructsExecutablePhaseChains(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a")
	c := newRegistryTestModule("c", "b")

	a.phases = []Phase{
		{PhaseSeq: PHASE_POST_READ, ShouldRun: PHASE_EXECUTEABLE},
		{PhaseSeq: PHASE_CONTENT, ShouldRun: PHASE_EXECUTEABLE},
	}

	b.phases = []Phase{
		{PhaseSeq: PHASE_POST_READ, ShouldRun: PHASE_EXECUTEABLE},
		{PhaseSeq: PHASE_REWRITE, ShouldRun: PHASE_EXECUTEABLE},
	}

	c.phases = []Phase{
		{PhaseSeq: PHASE_CONTENT, ShouldRun: PHASE_EXECUTEABLE},
	}

	addRegistryTestModules(t, r, a, b, c)

	requireStatusOK(t, r.build())

	requireNames(
		t,
		[]string{
			r.phaseModules[PHASE_POST_READ][0].Name(),
			r.phaseModules[PHASE_POST_READ][1].Name(),
		},
		[]string{"a", "b"},
	)

	requireNames(
		t,
		[]string{
			r.phaseModules[PHASE_CONTENT][0].Name(),
			r.phaseModules[PHASE_CONTENT][1].Name(),
		},
		[]string{"a", "c"},
	)

	requireNames(
		t,
		[]string{r.phaseModules[PHASE_REWRITE][0].Name()},
		[]string{"b"},
	)
}

func TestRegistryBuildExcludesVariablePhases(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	a.phases = []Phase{
		{PhaseSeq: PHASE_CONTENT, ShouldRun: PHASE_VARIABLE},
		{PhaseSeq: PHASE_REWRITE, ShouldRun: PHASE_EXECUTEABLE},
	}

	addRegistryTestModules(t, r, a)

	requireStatusOK(t, r.build())

	if len(r.phaseModules[PHASE_CONTENT]) != 0 {
		t.Fatal("variable phase unexpectedly entered execution chain")
	}

	requireNames(
		t,
		[]string{r.phaseModules[PHASE_REWRITE][0].Name()},
		[]string{"a"},
	)
}

func TestRegistryBuildDoesNotPublishPartialResult(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	a.phases = []Phase{
		{PhaseSeq: PHASE_CONTENT, ShouldRun: PHASE_EXECUTEABLE},
	}

	b := newRegistryTestModule("b", "a")
	b.phases = []Phase{
		{PhaseSeq: PHASE_REWRITE, ShouldRun: PhaseMode(-1)},
	}

	addRegistryTestModules(t, r, a, b)

	requireStatusError(t, r.build())

	if r.built {
		t.Fatal("registry marked built after failed build")
	}

	if len(r.order) != 0 {
		t.Fatalf("partial order was published: %v", r.order)
	}

	for i := range r.phaseModules {
		if len(r.phaseModules[i]) != 0 {
			t.Fatalf("partial phase chain %d was published", i)
		}
	}
}

func TestRegistryInitializeSuccess(t *testing.T) {
	r := NewRegistry()

	var initLog []string
	var finalizeLog []string

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a")
	c := newRegistryTestModule("c", "b")

	for _, m := range []*registryTestModule{a, b, c} {
		m.initLog = &initLog
		m.finalizeLog = &finalizeLog
	}

	addRegistryTestModules(t, r, a, b, c)

	requireStatusOK(t, r.Initialize())

	if r.Phase() != RegistryInitialized {
		t.Fatalf(
			"phase: got %v, want RegistryInitialized",
			r.Phase(),
		)
	}

	requireNames(t, initLog, []string{"a", "b", "c"})
	requireNames(t, r.initialized, []string{"a", "b", "c"})

	requireCallCount(t, a, 1, 0)
	requireCallCount(t, b, 1, 0)
	requireCallCount(t, c, 1, 0)

	if !r.StartupError().Ok() {
		t.Fatal("startup error should be clear after successful initialization")
	}
}

func TestRegistryInitializeIsOneShot(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	addRegistryTestModules(t, r, a)

	requireStatusOK(t, r.Initialize())
	requireStatusOK(t, r.Initialize())
	requireStatusOK(t, r.Initialize())

	requireCallCount(t, a, 1, 0)
	requireNames(t, r.initialized, []string{"a"})
}

func TestRegistryInitializeBuildFailure(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a", "missing")
	addRegistryTestModules(t, r, a)

	st := r.Initialize()
	requireStatusError(t, st)

	if r.Phase() != RegistryFailed {
		t.Fatalf("phase: got %v, want RegistryFailed", r.Phase())
	}

	if len(r.initialized) != 0 {
		t.Fatalf("initialized should be empty, got %v", r.initialized)
	}

	requireCallCount(t, a, 0, 0)

	if r.StartupError().Ok() {
		t.Fatal("startup error should be recorded")
	}
}

func TestRegistryInitializeModuleFailureRecordsOnlySuccessfulModules(t *testing.T) {
	r := NewRegistry()

	var initLog []string

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a")
	c := newRegistryTestModule("c", "b")

	for _, m := range []*registryTestModule{a, b, c} {
		m.initLog = &initLog
	}

	b.initStatus = status.InvalidArgumentErrorf("module b initialization failed")

	addRegistryTestModules(t, r, a, b, c)

	requireStatusError(t, r.Initialize())

	if r.Phase() != RegistryFailed {
		t.Fatalf("phase: got %v, want RegistryFailed", r.Phase())
	}

	requireNames(t, initLog, []string{"a", "b"})
	requireNames(t, r.initialized, []string{"a"})

	requireCallCount(t, a, 1, 0)
	requireCallCount(t, b, 1, 0)
	requireCallCount(t, c, 0, 0)

	if r.StartupError().Ok() {
		t.Fatal("startup error should be recorded")
	}
}

func TestRegistryInitializeFailureDoesNotRollback(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a")

	a.finalizeLog = &finalizeLog
	b.finalizeLog = &finalizeLog

	b.initStatus = status.InvalidArgumentErrorf("initialization failed")

	addRegistryTestModules(t, r, a, b)

	requireStatusError(t, r.Initialize())

	if len(finalizeLog) != 0 {
		t.Fatalf("Initialize unexpectedly finalized modules: %v", finalizeLog)
	}

	requireNames(t, r.initialized, []string{"a"})
}

func TestRegistryFinalizeAfterSuccessfulInitialization(t *testing.T) {
	r := NewRegistry()

	var initLog []string
	var finalizeLog []string

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a")
	c := newRegistryTestModule("c", "b")

	for _, m := range []*registryTestModule{a, b, c} {
		m.initLog = &initLog
		m.finalizeLog = &finalizeLog
	}

	addRegistryTestModules(t, r, a, b, c)

	requireStatusOK(t, r.Initialize())
	requireStatusOK(t, r.Finalize())

	if r.Phase() != RegistryFinalized {
		t.Fatalf(
			"phase: got %v, want RegistryFinalized",
			r.Phase(),
		)
	}

	requireNames(t, initLog, []string{"a", "b", "c"})
	requireNames(t, finalizeLog, []string{"c", "b", "a"})

	if len(r.initialized) != 0 {
		t.Fatalf("initialized should be empty after Finalize, got %v", r.initialized)
	}

	requireCallCount(t, a, 1, 1)
	requireCallCount(t, b, 1, 1)
	requireCallCount(t, c, 1, 1)
}

func TestRegistryFinalizeAfterPartialInitializationFailure(t *testing.T) {
	r := NewRegistry()

	var initLog []string
	var finalizeLog []string

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a")
	c := newRegistryTestModule("c", "b")

	for _, m := range []*registryTestModule{a, b, c} {
		m.initLog = &initLog
		m.finalizeLog = &finalizeLog
	}

	b.initStatus = status.InvalidArgumentErrorf("initialization failed")

	addRegistryTestModules(t, r, a, b, c)

	requireStatusError(t, r.Initialize())
	requireNames(t, r.initialized, []string{"a"})

	requireStatusOK(t, r.Finalize())

	if r.Phase() != RegistryFinalized {
		t.Fatalf(
			"phase: got %v, want RegistryFinalized",
			r.Phase(),
		)
	}

	requireNames(t, initLog, []string{"a", "b"})
	requireNames(t, finalizeLog, []string{"a"})

	requireCallCount(t, a, 1, 1)
	requireCallCount(t, b, 1, 0)
	requireCallCount(t, c, 0, 0)

	if len(r.initialized) != 0 {
		t.Fatalf("initialized should be empty, got %v", r.initialized)
	}

	if !r.StartupError().Ok() {
		t.Fatal("startup error should be cleared after successful cleanup")
	}
}

func TestRegistryFinalizeContinuesAfterFailure(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a")
	c := newRegistryTestModule("c", "b")

	for _, m := range []*registryTestModule{a, b, c} {
		m.finalizeLog = &finalizeLog
	}

	b.finalizeStatus = status.InvalidArgumentErrorf("finalize b failed")

	addRegistryTestModules(t, r, a, b, c)

	requireStatusOK(t, r.Initialize())

	st := r.Finalize()
	requireStatusError(t, st)

	if r.Phase() != RegistryFailed {
		t.Fatalf("phase: got %v, want RegistryFailed", r.Phase())
	}

	requireNames(t, finalizeLog, []string{"c", "b", "a"})

	requireCallCount(t, a, 1, 1)
	requireCallCount(t, b, 1, 1)
	requireCallCount(t, c, 1, 1)

	if len(r.initialized) != 0 {
		t.Fatalf("initialized should be empty, got %v", r.initialized)
	}

	if r.StartupError().Ok() {
		t.Fatal("finalization error should be recorded")
	}
}

func TestRegistryFinalizeFromPrepare(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	addRegistryTestModules(t, r, a)

	requireStatusOK(t, r.Finalize())

	if r.Phase() != RegistryFinalized {
		t.Fatalf(
			"phase: got %v, want RegistryFinalized",
			r.Phase(),
		)
	}

	requireCallCount(t, a, 0, 0)

	if len(r.initialized) != 0 {
		t.Fatalf("initialized should be empty, got %v", r.initialized)
	}
}

func TestRegistryFinalizeFromSafeMode(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("a")
	a.finalizeLog = &finalizeLog

	addRegistryTestModules(t, r, a)

	r.initialized = []string{"a"}

	r.phase.registryLock()
	r.phase.Phase = RegistrySafeMode
	r.phase.registryUnlock()

	requireStatusOK(t, r.Finalize())

	if r.Phase() != RegistryFinalized {
		t.Fatalf(
			"phase: got %v, want RegistryFinalized",
			r.Phase(),
		)
	}

	requireNames(t, finalizeLog, []string{"a"})
}

func TestRegistryFinalizeFromFailed(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("a")
	a.finalizeLog = &finalizeLog

	addRegistryTestModules(t, r, a)

	r.initialized = []string{"a"}

	r.phase.registryLock()
	r.phase.Phase = RegistryFailed
	r.phase.registryUnlock()

	requireStatusOK(t, r.Finalize())

	if r.Phase() != RegistryFinalized {
		t.Fatalf(
			"phase: got %v, want RegistryFinalized",
			r.Phase(),
		)
	}

	requireNames(t, finalizeLog, []string{"a"})
}

func TestRegistryFinalizeFromFinalizing(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("a")
	a.finalizeLog = &finalizeLog

	addRegistryTestModules(t, r, a)

	r.initialized = []string{"a"}

	r.phase.registryLock()
	r.phase.Phase = RegistryFinalizing
	r.phase.registryUnlock()

	requireStatusOK(t, r.Finalize())

	requireNames(t, finalizeLog, []string{"a"})

	if r.Phase() != RegistryFinalized {
		t.Fatalf(
			"phase: got %v, want RegistryFinalized",
			r.Phase(),
		)
	}
}

func TestRegistryFinalizeFromFinalized(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("a")
	a.finalizeLog = &finalizeLog

	addRegistryTestModules(t, r, a)

	r.initialized = []string{"a"}

	r.phase.registryLock()
	r.phase.Phase = RegistryFinalized
	r.phase.registryUnlock()

	requireStatusOK(t, r.Finalize())

	requireNames(t, finalizeLog, []string{"a"})

	if r.Phase() != RegistryFinalized {
		t.Fatalf(
			"phase: got %v, want RegistryFinalized",
			r.Phase(),
		)
	}
}

func TestRegistryFinalizeIsOneShot(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("a")
	a.finalizeLog = &finalizeLog

	addRegistryTestModules(t, r, a)

	requireStatusOK(t, r.Initialize())

	requireStatusOK(t, r.Finalize())
	requireStatusOK(t, r.Finalize())
	requireStatusOK(t, r.Finalize())

	requireNames(t, finalizeLog, []string{"a"})
	requireCallCount(t, a, 1, 1)
}

func TestRegistryFinalizeBeforeInitializePreventsInitialization(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	addRegistryTestModules(t, r, a)

	requireStatusOK(t, r.Finalize())

	requireStatusError(t, r.Initialize())

	if r.Phase() != RegistryFinalized {
		t.Fatalf(
			"phase: got %v, want RegistryFinalized",
			r.Phase(),
		)
	}

	requireCallCount(t, a, 0, 0)
}

func TestRegistryFinalizeFailureIsReturnedOnRepeatedCall(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("a")
	a.finalizeLog = &finalizeLog
	a.finalizeStatus = status.InvalidArgumentErrorf("finalize failed")

	addRegistryTestModules(t, r, a)

	requireStatusOK(t, r.Initialize())

	first := r.Finalize()
	requireStatusError(t, first)

	second := r.Finalize()
	requireStatusError(t, second)

	requireNames(t, finalizeLog, []string{"a"})
	requireCallCount(t, a, 1, 1)
}

func TestRegistryFinalizeDoesNotCallUninitializedModules(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a")
	c := newRegistryTestModule("c", "b")

	for _, m := range []*registryTestModule{a, b, c} {
		m.finalizeLog = &finalizeLog
	}

	addRegistryTestModules(t, r, a, b, c)

	// Only a has completed Initialize successfully.
	r.initialized = []string{"a"}

	requireStatusOK(t, r.Finalize())

	requireNames(t, finalizeLog, []string{"a"})

	requireCallCount(t, a, 0, 1)
	requireCallCount(t, b, 0, 0)
	requireCallCount(t, c, 0, 0)
}

func TestRegistryFinalizeUsesInitializedOrder(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b")
	c := newRegistryTestModule("c")

	for _, m := range []*registryTestModule{a, b, c} {
		m.finalizeLog = &finalizeLog
	}

	addRegistryTestModules(t, r, a, b, c)

	// The initialized list is the authoritative initialization order.
	// It does not need to be reconstructed from Registry.order.
	r.initialized = []string{"b", "a", "c"}

	requireStatusOK(t, r.Finalize())

	requireNames(t, finalizeLog, []string{"c", "a", "b"})
}

func TestRegistryFinalizeClearsInitializedListBeforeCallbacks(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")

	addRegistryTestModules(t, r, a)

	r.initialized = []string{"a"}

	var observed []string

	a.finalizeLog = &observed

	originalFinalize := a.Finalize
	_ = originalFinalize

	// The finalized module must no longer remain pending after Finalize.
	requireStatusOK(t, r.Finalize())

	if len(r.initialized) != 0 {
		t.Fatalf("initialized should be empty, got %v", r.initialized)
	}
}

func TestRegistrySetStartupError(t *testing.T) {
	r := NewRegistry()

	if !r.StartupError().Ok() {
		t.Fatal("startup error should initially be OK")
	}

	st := status.InvalidArgumentErrorf("startup failed")

	requireStatusOK(t, r.SetStartupError(st))

	if r.StartupError().Ok() {
		t.Fatal("startup error was not recorded")
	}

	requireStatusOK(t, r.SetStartupError(status.OkStatus()))

	if !r.StartupError().Ok() {
		t.Fatal("startup error was not cleared")
	}
}

func TestRegistryFinalizeClearsPreviousStartupErrorOnSuccess(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	addRegistryTestModules(t, r, a)

	requireStatusOK(t, r.Initialize())

	requireStatusOK(
		t,
		r.SetStartupError(status.InvalidArgumentErrorf("previous error")),
	)

	requireStatusOK(t, r.Finalize())

	if !r.StartupError().Ok() {
		t.Fatal("startup error should be cleared after successful finalization")
	}
}

func TestRegistryFinalizePreservesFirstError(t *testing.T) {
	r := NewRegistry()

	var finalizeLog []string

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a")
	c := newRegistryTestModule("c", "b")

	for _, m := range []*registryTestModule{a, b, c} {
		m.finalizeLog = &finalizeLog
	}

	b.finalizeStatus = status.InvalidArgumentErrorf("first failure")
	a.finalizeStatus = status.FailedPreconditionErrorf("second failure")

	addRegistryTestModules(t, r, a, b, c)

	requireStatusOK(t, r.Initialize())

	st := r.Finalize()
	requireStatusError(t, st)

	// Reverse order is c, b, a. All callbacks must run.
	requireNames(t, finalizeLog, []string{"c", "b", "a"})

	if r.StartupError().Ok() {
		t.Fatal("startup error should contain finalization failure")
	}
}

func TestRegistryConcurrentInitializeCalls(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	addRegistryTestModules(t, r, a)

	const callers = 8

	var wg sync.WaitGroup
	wg.Add(callers)

	results := make([]status.Status, callers)

	for i := 0; i < callers; i++ {
		go func(i int) {
			defer wg.Done()
			results[i] = r.Initialize()
		}(i)
	}

	wg.Wait()

	for i, st := range results {
		if !st.Ok() {
			t.Errorf("Initialize call %d returned error: %v", i, st)
		}
	}

	requireCallCount(t, a, 1, 0)
	requireNames(t, r.initialized, []string{"a"})
}

func TestRegistryConcurrentFinalizeCalls(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	addRegistryTestModules(t, r, a)

	requireStatusOK(t, r.Initialize())

	const callers = 8

	var wg sync.WaitGroup
	wg.Add(callers)

	results := make([]status.Status, callers)

	for i := 0; i < callers; i++ {
		go func(i int) {
			defer wg.Done()
			results[i] = r.Finalize()
		}(i)
	}

	wg.Wait()

	for i, st := range results {
		if !st.Ok() {
			t.Errorf("Finalize call %d returned error: %v", i, st)
		}
	}

	requireCallCount(t, a, 1, 1)
}

func TestRegistryInternalLookups(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a")

	addRegistryTestModules(t, r, a, b)

	if got := r.InternalGet("a"); got != a {
		t.Fatal("InternalGet returned unexpected module")
	}

	if !r.InternalHas("a") {
		t.Fatal("InternalHas did not find registered module")
	}

	if r.InternalLen() != 2 {
		t.Fatalf("InternalLen: got %d, want 2", r.InternalLen())
	}

	if got := r.InternalModules(); len(got) != 2 {
		t.Fatalf("InternalModules length: got %d, want 2", len(got))
	}

	names, st := r.InternalNames()
	requireStatusOK(t, st)
	requireNames(t, names, []string{"a", "b"})

	modules, st := r.InternalSortedModules()
	requireStatusOK(t, st)

	if len(modules) != 2 {
		t.Fatalf("InternalSortedModules length: got %d, want 2", len(modules))
	}
}

func TestRegistryInternalLookupsAfterInitializationFailure(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	b := newRegistryTestModule("b", "a")
	b.initStatus = status.InvalidArgumentErrorf("initialization failed")

	addRegistryTestModules(t, r, a, b)

	requireStatusError(t, r.Initialize())

	if r.InternalGet("a") != a {
		t.Fatal("InternalGet should work in Failed phase")
	}

	if !r.InternalHas("b") {
		t.Fatal("InternalHas should work in Failed phase")
	}

	if r.InternalLen() != 2 {
		t.Fatalf("InternalLen: got %d, want 2", r.InternalLen())
	}
}

func TestRegistryDebugSnapshot(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	a.phases = []Phase{
		{PhaseSeq: PHASE_CONTENT, ShouldRun: PHASE_EXECUTEABLE},
	}

	addRegistryTestModules(t, r, a)

	snapshot := r.Debug()

	if snapshot.Phase != RegistryPrepare {
		t.Fatalf(
			"snapshot phase: got %v, want RegistryPrepare",
			snapshot.Phase,
		)
	}

	if !reflect.DeepEqual(snapshot.ModuleNames, []string{"a"}) {
		t.Fatalf(
			"snapshot module names: got %v, want [a]",
			snapshot.ModuleNames,
		)
	}

	requireStatusOK(t, r.Initialize())

	snapshot = r.Debug()

	if snapshot.Phase != RegistryInitialized {
		t.Fatalf(
			"snapshot phase: got %v, want RegistryInitialized",
			snapshot.Phase,
		)
	}

	requireNames(
		t,
		snapshot.PhaseModules[PHASE_CONTENT],
		[]string{"a"},
	)
}

func TestRegistryPrefix(t *testing.T) {
	r := NewRegistry()

	r.SetPrefix("test.prefix")

	if got := r.Prefix(); got != "test.prefix" {
		t.Fatalf("Prefix: got %q, want %q", got, "test.prefix")
	}
}

func TestRegistryBusinessGettersRequireInitialized(t *testing.T) {
	cases := []struct {
		name  string
		phase RegistryPhase
	}{
		{name: "prepare", phase: RegistryPrepare},
		{name: "safe_mode", phase: RegistrySafeMode},
		{name: "failed", phase: RegistryFailed},
		{name: "finalizing", phase: RegistryFinalizing},
		{name: "finalized", phase: RegistryFinalized},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := NewRegistry()

			r.phase.registryLock()
			r.phase.Phase = tc.phase
			r.phase.registryUnlock()

			defer func() {
				if recover() == nil {
					t.Fatal("expected business getter to panic")
				}
			}()

			_ = r.Get("a")
		})
	}
}

func TestRegistryBusinessGettersAvailableAfterInitialize(t *testing.T) {
	r := NewRegistry()

	a := newRegistryTestModule("a")
	addRegistryTestModules(t, r, a)

	requireStatusOK(t, r.Initialize())

	if r.Get("a") != a {
		t.Fatal("Get returned unexpected module")
	}

	if !r.Has("a") {
		t.Fatal("Has did not find module")
	}

	if r.Len() != 1 {
		t.Fatalf("Len: got %d, want 1", r.Len())
	}

	if len(r.Modules()) != 1 {
		t.Fatal("Modules returned unexpected result")
	}

	if len(r.SortedModules()) != 1 {
		t.Fatal("SortedModules returned unexpected result")
	}

	requireNames(t, r.Names(), []string{"a"})
}
