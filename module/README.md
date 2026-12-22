# Module

`module` is the framework's foundational module management layer. It is responsible for module definitions, registration, dependency management, lifecycle management, and organizing HTTP request processing phases.

This layer defines the common module contract and functional extension interfaces. It does not implement specific Web business logic. Higher layers provide concrete functionality by implementing these interfaces and determine how modules are used and organized.

## 1. Module Interface

All modules must implement the `Module` interface:

```go
type Module interface {
    Name() string
    Type() Type
    Phases() []Phase

    Initialize() status.Status
    finalize() status.Status

    Dependencies() []string
    ActiveMode(PhaseSequence) PhaseActive

    kconfig.ConfigTrigger
}
```

Responsibilities of each method:

| Method | Description |
|---|---|
| `Name()` | Returns the unique module name, used for registration and dependency references. |
| `Type()` | Returns the module's functional type. |
| `Phases()` | Declares the request processing phases in which the module participates and its participation mode. |
| `Initialize()` | Initializes the module. |
| `finalize()` | Releases module resources. |
| `Dependencies()` | Declares the module's dependencies. |
| `ActiveMode()` | Determines whether the module is active in a specified phase for the current request. |
| `Prefix()` | Returns the configuration Trigger's debugging identifier. |
| `ChangeValidate()` | Validates a configuration change. |
| `Apply()` | Applies a configuration change. |

`Module` is the common interface implemented by all modules. Specific functional modules extend it with additional interfaces.

## 2. Module Types and Functional Interfaces

### 2.1 Type

`Type` identifies the functional category of a module.

Module type and request phase participation are independent concepts:

- `Type` describes the category of functionality a module provides.
- Functional interfaces define the specific operations a module supports.
- `Phases()` describes the request processing phases in which the module participates.

Returning a particular `Type` does not automatically provide the corresponding functionality. A module must implement the appropriate functional interface.

### 2.2 Functional Interface Composition

Specific functional interfaces are defined by the framework and embed the base `Module` interface.

For example:

```go
type Variable interface {
    Module

    Get(r *http.Request) (string, status.Status)
}
```

A module implementing `Variable` must implement both the complete `Module` contract and the common `Get` method.

Different modules can provide different variables while following the same interface definition. Callers do not need to know their internal implementations.

Filters follow the same interface composition pattern:

```go
type Filter interface {
    Module

    Filter(r *http.Request) status.Status
}
```

The framework defines the parameters and return values of functional interfaces. Module implementers must follow these common method signatures.

## 3. Variable: Variable Computation Operators

A Variable is a computation operator, not a regular HTTP request handler.

A module implements the common Variable interface to provide variable computation capabilities. When resolving a variable, the framework looks up the corresponding module and invokes its computation method.

### 3.1 HTTP Header Variable Example

```go
type HeaderVariableModule struct {
    // Module implementation fields
}

func (m *HeaderVariableModule) Get(
    r *http.Request,
) (string, status.Status) {
    return r.Header.Get("Content-Type"), status.OkStatus()
}
```

### 3.2 MIME Variable Example

```go
type MimeVariableModule struct {
    // Module implementation fields
}

func (m *MimeVariableModule) Get(
    r *http.Request,
) (string, status.Status) {
    return r.Header.Get("Content-Type"), status.OkStatus()
}
```

These examples illustrate the interface pattern. The actual MIME parsing logic can be implemented according to specific requirements.

### 3.3 Invocation Flow

1. The upper layer defines a concrete Variable module.
2. The module implements the common `Variable` interface.
3. The upper layer registers the variable and its corresponding module.
4. The framework establishes the mapping between variables and modules.
5. When a variable is referenced, the framework looks up the corresponding module.
6. The framework invokes `Get(r)` to perform the computation.
7. The framework handles the computation result and returned status.

A Variable does not join the regular HTTP phase execution chain. Instead, it declares its variable computation capability through `PHASE_VARIABLE`.

```go
func (m *HeaderVariableModule) Phases() []Phase {
    return []Phase{
        {
            PhaseSeq:  PHASE_PRE_CONTENT,
            ShouldRun: PHASE_VARIABLE,
        },
    }
}
```

This phase declaration indicates that the module provides variable functionality. It does not mean that the framework automatically invokes `Get()` once during that phase. Actual computation is triggered on demand by the variable resolution mechanism.

## 4. Filter: Request Filters

A Filter is a request processing filter that follows a middleware-style invocation model.

Unlike Variable, which performs on-demand computation, a Filter is invoked by the framework during its designated request processing phase. It returns a `status.Status` to communicate the processing result.

### 4.1 HTTP Header Filter Example

```go
type HeaderFilterModule struct {
    // Module implementation fields
}

func (m *HeaderFilterModule) Filter(
    r *http.Request,
) status.Status {
    if r.Header.Get("X-Blocked") != "" {
        return status.ErrorStatus(/* corresponding error */)
    }

    return status.OkStatus()
}
```

This is an interface usage example. The actual Status construction methods depend on the API provided by the `status` package.

### 4.2 Phase Declaration

```go
func (m *HeaderFilterModule) Phases() []Phase {
    return []Phase{
        {
            PhaseSeq:  PHASE_PRE_ACCESS,
            ShouldRun: PHASE_EXECUTEABLE,
        },
    }
}
```

`PHASE_EXECUTEABLE` indicates that the module joins the execution chain for the corresponding phase and is invoked by the framework during request processing.

### 4.3 Invocation Flow

1. The Web layer defines the filters and their rules.
2. Each concrete filter implements the common `Filter` interface.
3. The Web layer registers the filter modules.
4. Registry organizes the phase execution chains based on each module's `Phases()`.
5. When a request enters the corresponding phase, the framework checks the module's `ActiveMode()`.
6. If the module is active, the framework invokes `Filter(r)`.
7. The framework processes the subsequent request flow according to the returned `status.Status`.

Specific filter rules, registration configuration, and usage policies are defined by the Web layer. The foundational Module layer only defines the common interfaces and dispatch mechanism.

## 5. HTTP Request Phases

HTTP request processing consists of an ordered sequence of phases.

`PhaseSequence` defines the phase identifiers and their execution order.

| Phase | Description |
|---|---|
| `PHASE_POST_READ` | Processing after the request headers have been fully read. |
| `PHASE_SERVER_REWRITE` | Server-level URI rewriting. |
| `PHASE_FIND_CONFIG` | Finding the Location configuration based on the request URI. |
| `PHASE_REWRITE` | Location-level URI rewriting. |
| `PHASE_POST_REWRITE` | Checking for URI changes and re-evaluating the Location configuration when necessary. |
| `PHASE_PRE_ACCESS` | Processing before access checks. |
| `PHASE_ACCESS` | Request access control and authorization. |
| `PHASE_POST_ACCESS` | Processing after access checks. |
| `PHASE_PRE_CONTENT` | Preparation before content generation. |
| `PHASE_CONTENT` | Response content generation. |
| `PHASE_LOG` | Logging at the end of request processing. |

The execution order is defined by `PhaseSequence`. A module can participate in one or more phases.

### 5.1 Phase

```go
type Phase struct {
    PhaseSeq  PhaseSequence
    ShouldRun PhaseMode
}
```

- `PhaseSeq`: The request processing phase in which the module participates.
- `ShouldRun`: The module's participation mode in that phase.

A module declares its phase participation by returning one or more `Phase` values from `Phases()`.

### 5.2 PhaseMode

`PhaseMode` describes how a module participates in a phase.

| Mode | Meaning |
|---|---|
| `PHASE_EXECUTEABLE` | The module joins the execution chain for the corresponding phase and is invoked by the request processor. |
| `PHASE_VARIABLE` | The module provides variable computation capabilities and does not join the regular phase execution chain. |

The two modes represent different invocation mechanisms:

- Executable modules are driven by request processing phases.
- Variable modules are invoked on demand by the variable resolution mechanism.

### 5.3 PhaseActive

`PhaseActive` indicates whether a module is active in a specific phase for the current request.

| State | Meaning |
|---|---|
| `PHASE_ACTIVE` | The module is active in the specified phase for the current request. |
| `PHASE_IDLE` | The module is inactive in the specified phase for the current request. |

For example:

```go
func (m *HeaderFilterModule) ActiveMode(
    phase PhaseSequence,
) PhaseActive {
    if phase == PHASE_PRE_ACCESS && m.enabled {
        return PHASE_ACTIVE
    }

    return PHASE_IDLE
}
```

`ActiveMode()` provides a runtime decision during request processing.

### 5.4 Relationship Between the Three Concepts

| Concept | Question answered |
|---|---|
| `PhaseSequence` | In which phase does the module participate? |
| `PhaseMode` | How does the module participate? |
| `PhaseActive` | Is the module active for the current request? |

`Phases()` declares static phase participation, while `ActiveMode()` determines runtime activation.

A module can declare participation in the Access phase but return `PHASE_IDLE` for a particular request. The request processor then skips that module.

## 6. Module Dependencies and Execution Order

Modules declare their dependencies through `Dependencies()`.

For example:

```go
func (m *ModuleB) Dependencies() []string {
    return []string{"module-a"}
}
```

This indicates that `module-b` depends on `module-a`.

Registry performs a topological sort based on the dependency relationships.

Dependency order determines:

- Module initialization order.
- Relative execution order of modules within the same phase.
- Configuration change validation and application order.

For example:

```text
module-a
   |
   v
module-b
   |
   v
module-c
```

The execution order is:

```text
module-a -> module-b -> module-c
```

A dependency must be initialized before the module that depends on it. Modules within the same phase follow the dependency order.

Different phases are executed according to the order defined by `PhaseSequence`.

## 7. Registry

Registry is the centralized management entry point for modules.

All modules are registered with Registry. Modules do not independently register or manage other modules.

Registry is responsible for:

- Module registration and uniqueness checks.
- Module dependency resolution.
- Module topological sorting.
- Phase module collection construction.
- Module lifecycle management.
- Unified delegation of configuration change Triggers.

### 7.1 Registering Modules

```go
registry := module.NewRegistry()

registry.Add(headerVariable)
registry.Add(mimeVariable)
registry.Add(headerFilter)
```

`Add()` only registers modules. It does not initialize them.

### 7.2 Building Registry

```go
if st := registry.Build(); st.IsError() {
    return st
}
```

`Build()` is responsible for:

1. Validating module registration information.
2. Checking dependency relationships.
3. Performing a topological sort based on `Dependencies()`.
4. Organizing phase module collections based on `Phases()`.
5. Preparing the module management structures required for subsequent initialization and request processing.

`Build()` only constructs the management structures. It does not invoke module `Initialize()` methods.

## 8. Registry Lifecycle

The Registry lifecycle is explicitly managed by mainline.

Creation, registration, building, initialization, and finalization are independent steps. Module initialization must not happen implicitly inside `Add()` or `Build()`.

### 8.1 Initialization

Mainline explicitly invokes:

```go
if st := registry.Initialize(); st.IsError() {
    return st
}
```

Registry's `Initialize()` is responsible for:

1. Checking that Registry has been built.
2. Iterating through modules in topological dependency order.
3. Invoking each module's `Initialize()` method.
4. Initializing the corresponding Phase Slots based on the modules' phase declarations.
5. Organizing modules into the runtime phase execution structures.
6. Marking Registry as ready after successful initialization.

Module initialization must be completed before request processing begins.

### 8.2 Initialization Failure

If a module fails to initialize:

1. Stop initializing subsequent modules immediately.
2. Finalize all modules that have already been initialized successfully, in reverse dependency order.
3. Cleanup failures must not overwrite the original initialization error.
4. Registry must not enter the Ready state.

This prevents Registry from retaining partially initialized runtime state.

### 8.3 Finalization

When the application shuts down, mainline explicitly invokes:

```go
if st := registry.Finalize(); st.IsError() {
    return st
}
```

`Finalize()` is responsible for:

1. Stopping new request processing.
2. Iterating through modules in reverse initialization order.
3. Invoking each module's `finalize()` method.
4. Releasing Phase Slots and runtime resources managed by Registry.
5. Marking Registry as stopped.

A dependent module must be finalized before the module it depends on.

### 8.4 Complete Lifecycle

```text
mainline
   |
   v
NewRegistry
   |
   v
Add / AddModules
   |
   v
Build
   |
   +-- Validate modules
   +-- Resolve dependencies
   +-- Topological sort
   +-- Build phase module collections
   |
   v
Initialize
   |
   +-- Initialize modules in dependency order
   +-- Initialize Phase Slots
   +-- Build runtime phase execution structures
   |
   v
Registry Ready
   |
   v
HTTP Request Processing
   |
   v
Finalize
   |
   +-- Stop request processing
   +-- Finalize modules in reverse dependency order
   +-- Release Phase Slots
   |
   v
Registry Stopped
```

### 8.5 Complete mainline Example

```go
registry := module.NewRegistry()

// Register modules.
if st := registry.AddModules(
    headerVariable,
    mimeVariable,
    headerFilter,
); st.IsError() {
    return st
}

// Build module registry.
if st := registry.Build(); st.IsError() {
    return st
}

// Initialize modules and phase slots.
if st := registry.Initialize(); st.IsError() {
    return st
}

// Start request processing using the initialized registry.

// Shutdown.
if st := registry.Finalize(); st.IsError() {
    return st
}
```

Mainline is responsible for invoking the lifecycle entry points. It does not initialize or finalize individual modules directly.

## 9. Configuration Changes

Registry implements `kconfig.ConfigTrigger` and is registered with the configuration manager as a single Trigger.

Individual modules do not need to register their own Triggers with kconfig.

Registry delegates configuration change callbacks to all modules in dependency order.

### 9.1 ChangeValidate

Configuration validation proceeds as follows:

1. Registry invokes `ChangeValidate()` on all modules in dependency order.
2. If any module fails validation, Registry immediately returns the error.
3. No module's `Apply()` method is invoked if validation fails.

### 9.2 Apply

After all modules pass validation:

1. Registry invokes `Apply()` on all modules in the same order.
2. Only after all modules have completed application does the configuration manager publish the new Online configuration.

Initial configuration loading and subsequent configuration changes use the same processing flow.

### 9.3 Prefix

`Prefix()` is a debugging identifier for the configuration Trigger. It is not used for configuration matching.

## 10. Responsibilities of the Foundation Layer and Web Layer

The Module layer defines module management mechanisms and common functional interfaces. The Web layer defines, registers, and uses concrete functionality.

| Responsibility | Module Foundation Layer | Web Layer |
|---|---|---|
| Base module interface | Defines | Implements |
| Functional extension interfaces | Defines common contracts | Implements concrete functionality |
| Variable | Defines computation interface and invocation contract | Defines variables and usage |
| Filter | Defines filter interface and invocation contract | Defines filters and rules |
| HTTP Request Phases | Defines phases and dispatch mechanism | Selects phases for concrete modules |
| Module registration | Provides Registry | Registers required modules |
| Lifecycle | Provides unified management entry points | Explicitly invokes them from mainline |
| Configuration changes | Provides unified delegation mechanism | Implements concrete configuration handling |

The foundation layer does not depend on the Web layer.

The Web layer can define concrete modules such as HTTP Header Variables, MIME Variables, and Header Filters according to its requirements. It can also extend other module types without modifying the foundational module management mechanism.

## 11. Design Constraints

- All modules must implement the common `Module` interface.
- Specific functionality is provided through framework-defined extension interfaces.
- Modules providing the same category of functionality must follow the same method signatures.
- Variable modules act as computation operators and are looked up and invoked on demand by the framework.
- Filter modules act as request filters and are invoked by the framework in designated phases.
- `Phases()` declares a module's static phase participation.
- `ActiveMode()` determines whether a module is active for the current request.
- Module dependencies determine initialization order and execution order within the same phase.
- `Build()` does not initialize modules.
- Module initialization must be explicitly triggered by mainline.
- Registry centrally manages module initialization, Phase Slots, and finalization.
- Configuration changes follow a two-stage process: validate all modules first, then apply changes to all modules.
- Module lifecycle management is independent of request phase execution.