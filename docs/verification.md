# Verification

Static validation of untrusted bytecode.

## Ownership

| Concern | Owner |
|---|---|
| verifier | `program/verify.go` |
| opcode metadata | `instr/type.go` |
| opcode semantics | `instruction-set.md` |
| runtime checks | `interp/threaded.go` |

`program.New` trusts input. `interp.New` and `interp.NewPool` verify a `program.Program.Clone` snapshot of their input and build from that snapshot, returning the `*program.VerifyError` on rejection; later mutation of the input program, including its function constants, does not change execution. Type objects (`Types`, function signatures) are shared with the snapshot and `MUST NOT` be mutated. `interp.MustNew` is the panicking form for known-good programs. `program.Verify` rejects a nil program with `ErrNil`.

## Contract

| Rule | Requirement |
|---|---|
| Admission | Malformed bytecode `MUST` be rejected before execution. |
| Independence | Verification `MUST NOT` depend on interpretation, `analysis`, or `pass`. |
| Structure | Boundaries, widths, targets, handler ranges, source positions, and termination `MUST` be valid. |
| Stack | Height and statically known kinds `MUST` be tracked conservatively. |
| Dynamic effects | Arity `MUST` resolve only from known operands/metadata and `MUST NOT` be guessed; an op whose count is a runtime value `MUST` end stack tracking on its path, leaving the rest to its runtime guard. |
| Runtime-dependent cases | Definite static mismatches `MUST` be rejected; remaining checks belong to runtime guards. |

## Checks

Order: structure → control flow → termination → stack → calls.

Dynamic arity `MUST` use statically known counts/metadata and never a guessed count. An op whose pop count is a runtime value (`array.new`, `map.new`, `closure.new`, `struct.new` of a non-struct type) ends stack tracking on its path; its runtime underflow guard covers the rest. Every function reachable from a constant is verified, including one nested in an array, map, or struct literal; it reports slot `j+1` of its top-level constant `j`. Errors `MUST` identify the location and violated rule. A constant `Array`, `Struct`, or `Map` bound to a heap or holding a reference other than null is rejected with `ErrConstantRef` at its top-level slot. Heap, dynamic refs, and host state remain runtime concerns.

## Casts

`REF_CAST` and the fall-through of `BR_ON_CAST_FAIL` push the operand typed by the cast's target, or unchanged for an `any` target; the branch edge of `BR_ON_CAST_FAIL` carries the stack before the pop.

| Target | Pushed value |
|---|---|
| a type other than `any` | the target's kind and type |
| `any` | an unknown kind, which satisfies any operand |

## Source Positions

Verification rejects with `ErrPosition` source positions (`instr.Position`, owned by `debugging.md`) whose IPs are not strictly ascending, lie off an instruction boundary, or reach `len(code)`; empty positions are valid.

## Related

- `instruction-set.md`
- `testing.md`
- `architecture.md`
