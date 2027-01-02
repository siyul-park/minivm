# Verification

Owns static verification of untrusted bytecode: what it admits, rejects, and leaves to runtime, for embedders and contributors who rely on or change it.

## Ownership

| Concern | Owner |
|---|---|
| verifier | `program/verify.go` |
| opcode metadata | `instr/type.go` |
| opcode semantics | `instruction-set.md` |
| runtime checks | `interp/ops.go` for what an operation does, `internal/codegen/stack.go` for the depth checks and releases generated around one |

`program.New` trusts input. `interp.New` and `interp.NewPool` verify a `program.Program.Clone` snapshot of their input and build from that snapshot, returning the `*program.VerifyError` on rejection, or `ErrUnresolved` for a program that still has imports; later mutation of the input program, including its function constants, does not change execution. Type objects (`Types`, function signatures) are shared with the snapshot and `MUST NOT` be mutated. `interp.MustNew` is the panicking form for known-good programs. `program.Verify` rejects a nil program with `ErrNil`.

## Contract

| Rule | Requirement |
|---|---|
| Admission | Malformed bytecode `MUST` be rejected before execution. |
| Independence | Verification `MUST NOT` depend on interpretation, `pass`, or `internal/transform`. |
| Structure | Boundaries, widths, targets, handler ranges, source positions, and termination `MUST` be valid. |
| Stack | Height and statically known kinds `MUST` be tracked conservatively. |
| Dynamic effects | Arity `MUST` resolve only from known operands/metadata and `MUST NOT` be guessed; a call whose callee is known only at run time, or a container opcode naming a type of another sort, `MUST` end stack tracking on its path, leaving the rest to its runtime guard. |
| Runtime-dependent cases | Definite static mismatches `MUST` be rejected; remaining checks belong to runtime guards. |

## Checks

Order: structure → control flow → termination → stack → calls.

Every operand index is bounds-checked against its pool or frame from `instr.Type.Spaces` (`instruction-set.md` Operand Spaces).

Dynamic arity `MUST` use statically known counts/metadata and never a guessed count. `array.new` and `map.new` take as many elements or entries as their count operand says, and `closure.new` the captures of the function constant it names; a constant that is no function is `ErrTypeMismatch`. A callee known only at run time and a `struct.new`, `array.new`, or `map.new` of a type of another sort end stack tracking on their path; the runtime underflow guard covers the rest. `array.new`, `map.new`, and `array.new_default` leave their declared type, and `closure.new` its function's, for a later check (Declared Types). Code reached only through an instruction that cannot be typed is not checked. Where paths join, their states merge into a weaker one, and a path that arrives after the join was checked is not followed with its own. So a refusal is always on a real path, and code whose callee the check cannot type may pass. Every function `Program.Values` yields is verified, including one nested in an array, map, or struct literal; it reports slot `j+1` of its top-level constant `j`. Errors `MUST` identify the location and violated rule. An `Array`, `Struct`, or `Map` constant is rejected with `ErrConstantRef` at its top-level slot; a program spells one as its literal. Heap, dynamic refs, and host state remain runtime concerns.

## Declared Types

Where an operand meets a declared type and both are statically known, they `MUST` agree; otherwise `ErrTypeMismatch`, and too few operands are `ErrStackUnderflow`.

| Instruction | Operands | Declared types |
|---|---|---|
| `local.set`, `local.tee`, `upval.set`, `global.set`, `global.tee` | the value | the slot's |
| `call`, `return_call` | the arguments | the callee's params |
| `closure.new` | the captures | the captures of the function it names |
| `resume` | the values | the continuation's params |
| `suspend` | the values | the tag's params |
| `return` | the results | the function's results; top-level code declares none |
| `return_call` in a function | the callee's results | the function's results, equal in number, a scalar of the same kind: no frame is left to convert it |
| `struct.new` of a struct type | the fields | the field types |
| `array.new` of an array type | the elements | the element |
| `map.new` of a map type | the keys and values | the key and element |
| `array.set` on a typed array | the index and the value | `i32` and the element |
| `array.append` on a typed array | the value | the element |
| `map.get`, `map.lookup`, `map.delete`, `map.set` on a typed map | the key, and the value of `map.set` | the key and element |

An operand agrees when:

- the declaration is `any`, or the operand is unknown;
- both are scalars of one representation (`i1` and `i8` are `i32`);
- of the operand's static type and the declaration, either casts to the other (`Type.Cast`). A static type bounds its value from above, so a mismatch is definite only when no value of that type can have the declared one: an `any` may hold anything, and a struct type also covers structs that add fields after its own. Function, continuation, array, and map types are exact.

An unknown operand, and every write the table does not list, is left to the runtime guards.

## Symbols and Declarations

| Rule | Error |
|---|---|
| a symbol has a non-empty name, a linkable space (`const`, `global`, `tag`), and an index inside its pool | `ErrSymbol` |
| a slot is imported at most once | `ErrSymbol` |
| a const import names a top-level constant that is a `*types.Function` with no code | `ErrSymbol` |
| export names are unique within a program, whatever their space | `ErrDuplicate` |
| a function with no code sits only at a top-level constant that is a const import slot; a literal holds none | `ErrUndefined` at slot `j+1` |

A declaration is typed by its own signature, so code that calls it verifies before linking, and a program with `Imports` passes `Verify`. It runs nowhere: `program.Snapshot`, which `interp.New` and `interp.NewPool` call, returns `ErrUnresolved` naming every import. `linking.md` owns resolution.

## Casts

`REF_CAST` pushes the operand typed by the cast's target, or unchanged for an `any` target. `REF_TO_VALUE` and `REF_TO_POINTER` leave the operand's type and kind.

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
