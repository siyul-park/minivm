# Fusion

Generated producer-consumer fusion for threaded execution.

## Ownership

| Concern | Owner |
|---|---|
| composition | `internal/codegen/lower.go` |
| domain lowerers | `internal/codegen/*.go` |
| patterns | `internal/codegen/pattern.go` |
| generation | `internal/codegen/generate.go`, `threader.go` |
| validation | `internal/codegen/validate.go` |
| runtime handlers | `interp/threaded.go` |
| native execution | `interp/` |

## Model

`catalog` orders patterns. `resolve` derives source kinds from opcode metadata. `compose` and standalone `lower` use the same `lowerers` table. Patterns select sequences and compile-time guards; they `MUST NOT` define opcode semantics.

Each opcode `MUST` have one `lowerers` entry and one semantic emitter.

Fusion state records stack checks, evaluation, ownership, materialization, and the first absorbed opcode.

Standalone execution `MUST` materialize the same values that fusion passes directly. Resident stack refs are consumed; local/global/upvalue/constant refs are borrowed until materialization.

The absorbed head advances threaded compilation by its width. Runtime results, stack/frame state, IPs, traps (except resource limits; see Trap offsets), control flow, and ownership therefore match unfused execution. NOP run compaction is separate dispatch compaction.

## Edges

A pattern step after a `br_if` sits on one of its edges. The fall-through edge continues in sequence. The taken edge sits at the branch target, which is a pattern step flagged `taken`. A step that repeats the `u16` immediate of an earlier step (`ref.cast` repeating the `ref.test` type) names that step, so the handler reuses the type the earlier step resolved.

| Edge | Checked | Frame IP after the handler |
|---|---|---|
| fall-through | with the sequence guard, at its sequential offset | start + pattern width |
| taken | after the offset is read, at `start` + width through the `br_if` + offset: bounds, opcode, immediate | the target + the bytes absorbed there |

- Each edge runs the steps it absorbed, then moves the frame. The edge without an absorbed step moves exactly as the unfused `br_if` does.
- A taken edge spends heat when its target is at or before the handler's first instruction, as a standalone `br_if` does when its target is not past it. A target inside the pattern's own head steps would differ in heat accounting only.
- When that spend parks the frame, it parks at the target and the absorbed steps are skipped, so the parked IP is the one unfused execution parks at and the target runs its standalone handler on resume.
- A mismatch at the target `MUST` return nil and mutate nothing; the instructions then thread unfused.
- Absorbing is safe because absorbed offsets stay threaded: a jump from elsewhere into an absorbed `ref.cast` runs its standalone handler.
- `dup` + `ref.test` omit the retain and release that cancel. The edge without the cast leaves the operand untouched; the edge with it leaves the cast operand, unboxed as standalone `ref.cast` does.
- An absorbed `ref.cast` follows a passed `ref.test` of its type (`instruction-set.md`, `REF_TEST`), so it cannot fail and emits only the unboxing of a scalar target's heap cell: no second type check and no trap.

## Trap offsets

A fused handler keeps the frame IP at its first instruction until it ends, so a trap is located after the fact and the non-faulting path writes nothing extra. A trace names the instruction that faulted, as unfused execution and the JIT do.

- Each `fusions` entry returns the offset of the pattern's trapping consumer or trailing `return` with its handler; `Compile` keeps the nonzero offsets in `threader.traps`, indexed by IP, and `Interpreter.compile` hands them to `Interpreter.traps`. A pattern whose trapping sources `commit` already advances the IP per source, so it records zero.
- A panic that reaches `dispatch` takes that offset when the frame still runs the fused code. This covers the consumer's own checks and every helper it calls (`arrayGet`, `arraySet`, `structGet`, `Heap.Add`, host functions).
- A fused producer that traps ahead of its consumer (stack overflow, slot bounds) panics `trapped` with its own offset instead; `lower.go` `fail` and `overflowAt` emit it. Standalone handlers panic plain.
- `dispatch` applies the offset once. A rethrow across an outer floor carries a zero offset.
- Fusion skips temporaries: a fused handler pushes no transient operands and reads a wide `i64.const` raw, without its box. Against `WithStack` and `WithHeapLimit`, it can therefore trap later than unfused execution, or not at all. Such a resource limit is the one exception to trap parity, and native code, which holds wide values unboxed, has the same exception: it reports the same frames at a possibly different instruction.
- The operands at a trap are the exception for container access: a fused `array.get`, `array.set` or `struct.get` traps before it has pushed them, so the stack holds fewer words than after the same trap in unfused code, natively compiled code included. The error and offset agree.

## Supported Patterns

Current patterns include:

- primitive constants/locals feeding primitive operations;
- constant calls and closure creation;
- slot reads, `ref.null`, `dup`, and non-string constants feeding `drop`, `ref.is_null`, or `ref.is_null` + `br_if`;
- `dup` + `ref.test` + `br_if` and `dup` + `ref.test` + `i32.eqz` + `br_if`, absorbing the `ref.cast` of the same type that follows on the edge that holds it (see Edges);
- typed slot reads, typed scalar constants, scalar immediates, and non-trapping binary operations feeding `return`, which materializes the value as unfused code does and then retires the frame;
- conditional branches and scalar comparisons;
- constant aggregate indexes;
- non-trapping arithmetic stored into typed locals;
- typed-array `LOCAL_GET`/`GLOBAL_GET`/`UPVAL_GET` containers feeding `array.get`/`array.set`;
- typed-array constants feeding `array.get`;
- concrete `StructType` containers feeding constant-index `struct.get`.

Typed-array stores cover `bool`, `int8`, `int32`, `int64`, `float32`, `float64`; refs remain unfused. Containers are borrowed, so fused stores perform no container retain/release.

`struct.get` specializes the declared field kind at threading time. Runtime checks still validate ref kind, concrete type, bounds, and field kind.

Specialized-type misses `MUST` use the same interpreter methods as standalone handlers.

## Declared types

Container fusion selects on the slot's **declared** type: a typed-array or concrete `StructType` local, global, upvalue, or constant. A slot declared `TypeRef` (or `any`) never fuses, however consistently it holds one representation at runtime. Threading does not speculate on observed types: runtime speculation belongs to the native tier, whose container lowering guards the observed representation (`guard.shape`) and deopts on a miss (`jit-internals.md`). A front end `SHOULD` therefore declare the concrete slot type wherever it can prove one; a `TypeRef` slot opts out of container fusion and runs the generic handlers.

## Compilation

Threading checks the opcode-indexed table with a local cursor. A miss `MUST` mutate nothing. A match installs one direct handler and advances compile-time IP by the first opcode width; absorbed offsets remain separately threaded.

Exact mode disables fusion. Runtime guards retain bounds, segmentation, type, and underflow checks. Trapping numeric operations `MUST` materialize completed sources before the trap.

## JIT

Threaded fusion remains in the interpreter. Native code consumes the resulting bytecode semantics and does not own fusion.

## Generation

`make generate` updates `interp/threaded.go` and `interp/register_ops.go`; `make check-generated` detects stale output. Generated output `MUST` contain no timestamps or absolute paths.

An opcode change `MUST` use one `lowerers` entry. Patterns `MAY` select sequences and compile-time guards but `MUST NOT` add runtime pattern objects, callbacks, synthetic opcodes, code strings, or target logic.

A fused source `MAY` borrow a ref only while the sequence fully consumes it. Borrowed refs `MUST NOT` cross stack, frame, global/upvalue, call, suspend, or control-flow boundaries. `REF_NULL` `MAY` omit balanced ownership work; `DUP` `MAY` omit temporary ownership when locally consumed.

## Related

- `instruction-set.md`
- `memory-model.md`
- `jit-internals.md`
