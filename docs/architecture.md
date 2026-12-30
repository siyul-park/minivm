# Architecture

Package ownership, dependencies, execution flow, and the current interpreter runtime boundary.

## Instruction Levels

| Level | Owner | Meaning |
|---|---|---|
| Bytecode | `instr` | VM semantics and encoding |
| SSA | `internal/ssa` | compiler state and control flow |
| Machine | `internal/asm/<arch>` | target instructions |

Bytecode is what the VM executes, SSA is the meaning to optimize, and the machine form lowers SSA meaning to target instructions. Semantics originate in bytecode; SSA and machine forms refine representation, not meaning.

## Package Ownership

| Package | Owns |
|---|---|
| `instr` | opcode vocabulary, widths, encoding, metadata |
| `types` | VM values, kinds, boxed values, heap types |
| `program` | bytecode, builders, linking, verification boundary |
| `interp` | runtime state, stack and register code with their compilers, host calls |
| `task` | async task scheduler over continuations (`interp.Scheduler`): scopes, channels, `Blocking`, worker isolates |
| `internal/codegen` | the generated handler tables of the stack and register tiers, from the declarations in `interp/ops.go` |
| `internal/cfg` | control-flow graph of bytecode: blocks, edges, loop headers |
| `internal/graph` | CFG analysis |
| `internal/ssa` | SSA IR and verification |
| `internal/transform` | opcode typing, bytecode↔SSA conversion, SSA transforms, JIT feedback model |
| `internal/abi` | calls a Go func of scalar params and results through Go's register ABI without reflection (`Assign`, `Call`) |
| `internal/asm` | machine IR, register allocation, encoding, linking, executable memory |
| `internal/asm/arm64` | ARM64 encoding |
| `internal/jit` | native runtime contract shared by the interpreter and the compiler (`Context`): native stack and entry/exit trampoline (`State`, `Enter`, `Resume`); publishes and invalidates native code (`Code`, `Cache`) |
| `internal/jit/compile` | SSA to machine rows: block layout, value registers, edge moves, loop budget; compiles a unit and queues compiles (`Compile`, `Queue`) |
| `internal/jit/arm64` | ARM64 lowering of SSA operations; the runtime's register roles (`Ctx`, `Machine.Reserve`) |
| `pass` | pass API, lifecycle, pipelines, analysis cache |
| `analysis` | reusable read-only facts |
| `optimize` | optimization composition |
| `prof` | execution sampling, metrics, aggregation |
| `debug` | debugging policy |
| `cli` | command parsing and presentation |

Behavior `MUST` follow dominant ownership, not import convenience; an owner `MUST` be extended before adding a coordinator.

## Dependencies

- `instr` and `internal/graph` `MUST` remain leaf-like.
- `internal/cfg` `MUST` import only `instr` and `internal/graph`: the verifier builds on it.
- `internal/ssa` and `internal/transform` `MUST NOT` depend on runtime or target packages.
- A compiler whose result is Go handlers `MUST` be in `interp` (`stackCompiler`, `registerCompiler`); one whose result is machine code has packages of its own.
- `internal/asm` `MUST` remain below the runtime and compiler layers and `MUST NOT` own any runtime convention: native stack, entry, exit, suspension, or pinned registers.
- `internal/jit` MUST NOT import `interp`.
- ARM64 encoding MUST stay under `internal/asm/arm64`.
- `internal/jit/compile` MUST NOT name a physical register or target instruction; `internal/jit/arm64` MUST NOT walk SSA control flow.
- The native compiler MUST NOT become a dependency of `internal/ssa*` or `internal/transform`.
- `program.Verify` `MUST` stay independent of runtime and optimization policy.

## Execution

```text
program → Link? → optimize? → interp.New (Verify of a Clone) → interpreter ⇄ native
```

Stack code is the semantic baseline. A function runs in one of three tiers; `interp`'s `function.handlers[tier][ip]` holds what runs a frame there, the highest tier that has a handler is the active one, and a tier that declines a frame runs the one below.

| Tier | Operands live in | Code | Made | Owner |
|---|---|---|---|---|
| stack | the VM stack | a handler per instruction | when the function is bound | `interp`: `ops.go`, `stack.go`, `stack_ops.go` |
| register | the registers of a frame | linked nodes, each a handler | for a function with a loop at its first entry, else its second | `interp`: `ops.go`, `register.go`, `register_ops.go`; a function too costly to compile stays in stack code |
| native | machine registers, ARM64 | `jit.Code` | once work at a native entry reaches `WithThreshold`; the JIT is on by default | `internal/jit/compile`, `internal/jit/arm64`; entered by `interp` (`jit.go`, `policy.go`) |

Native code returns to stack code at what it does not support.

The tiers share these words:

| Word | Meaning |
|---|---|
| leave | pop a frame |
| deopt | go on in the tier below at an instruction a tier does not run |
| restore | resume the image of a suspended continuation |
| suspend | capture the frames up to a prompt into the image of a continuation |
| materialize | make frames held outside the VM stack stack frames |

## Budget

Every tier runs on one budget. A call, a resume, and every transfer to an earlier instruction (a taken back edge, a `RESUME` clause that branches back) cost one unit, as does every caught throw, whose catch may lie earlier; each instruction adds a sixteenth. Native code counts the SSA operations it emits instead, so its units differ (`jit-internals.md` Ledger, Ticks). When a share is spent the frame leaves its code and `dispatch` refills it: the only safepoint, where cancellation, fuel, the hook, and the profiler run. Every loop spends, so none runs past a safepoint.

## Runtime

`interp.Interpreter` owns stack, frames, globals, the embedded `types.Heap` (heap/RC), stack dispatch, tracing, and native installation. Interpreters with the JIT on build their JIT runtime at the first Run and a `jit.Context` at the first native entry; pooled interpreters share published code and compile state through `Pool`.

Execution is single-goroutine-owned. Background compilation consumes immutable input and `MUST NOT` mutate live interpreter state.

## Invariants

The following invariants `MUST` hold:

- Heap index `0` is permanent null.
- Only `KindRef` participates in reference counting.
- Heap indexes are stable; reference cleanup is iterative.
- A frame distinguishes function address from callable reference.
- External bytecode is verified before execution.
- Debugger mode disables JIT and preserves bytecode boundaries.

## Native Boundary

The native tier consumes `internal/transform`, `internal/ssa`, and `internal/asm`; `internal/jit` owns the native stack and trampoline, and `interp` owns when to enter, exit service, materialization, and compile policy.

## Related

- `jit-internals.md`
- `coding-patterns.md`
- `memory-model.md`
- `value-representation.md`
