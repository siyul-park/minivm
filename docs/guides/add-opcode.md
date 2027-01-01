# Add an Opcode

Adds or changes an opcode end to end, for contributors. `instruction-set.md` owns semantics; this guide owns the order of changes.

## Ownership

| Concern | Owner |
|---|---|
| opcode value | `instr/opcode.go` |
| mnemonic/width/stack effects | `instr/type.go` |
| verifier | `program/verify.go` |
| declaration and meaning | `interp/ops.go`, in the order of the instruction set |
| handler generation | `internal/codegen/` |
| generated tables | `interp/stack_ops.go`, `interp/register_ops.go` |
| native encoding | `internal/asm/arm64/`, `internal/asm/amd64/` |
| SSA operation, effects, verify rule | `internal/ssa/` |
| opcode↔operation table | `internal/transform/opcode.go` |
| tests | `interp/*_test.go`, owner tests |
| reference | `instruction-set.md` |

## Opcode

The agent `MUST` place the opcode in its family's group in `instr/opcode.go`. `iota` is the encoded byte, so later values shift; encoded values are not a stable format.

## Metadata

The agent `MUST` add one entry to `instr/type.go`:

```go
I32_MY_OP: {Mnemonic: "i32.my_op", Pop: []Kind{KindI32}, Push: []Kind{KindI32}},
```

The entry `MUST` declare fixed `Widths`, and `Spaces` for every operand that indexes a pool or frame slot (`docs/instruction-set.md` Operand Spaces); an opcode without `Spaces` loses its bounds check and is not relocated by the linker. The agent `MUST` leave stack effects dynamic when they depend on operands, constants, declared types, or runtime values.

## Verification

The agent `MUST` change `checker.step` only when metadata cannot validate the instruction. It `MUST` handle operand-dependent stack effects, type-indexed allocation, call/tail-call arity, counted constructors, and control/termination rules.

The verifier `MUST` reject statically malformed bytecode and `MUST` leave runtime-dependent behavior to runtime.

## Declaration

Every opcode is declared once: a handwritten Go function in `interp/ops.go` marked `//op:<mnemonic>`. Its signature says what `internal/codegen` generates; the generator fails on an opcode with no declaration, or two.

| Kind | Signature | Generated |
|---|---|---|
| value | a function over the operands, lowest on the stack first, such as `func i32Add(x, y int32) int32` | a handler of each tier, one per representation of the operands |
| stack | `func(c *stackCompiler) func(*Interpreter)`, which decodes the immediates and returns the handler | nothing: the table holds the function |
| register | `func(n *node, i *Interpreter) *node`, for an opcode that has a stack declaration | nothing: the table holds the function |

An opcode that computes a value from its operands is a value declaration. One that needs the frame, the stack, or immediates is a stack declaration, and also a register declaration where register code runs it itself.

A value signature reads:

| In the signature | Meaning |
|---|---|
| `i *Interpreter`, first | the function retains, boxes, allocates, or runs host code |
| `types.Type` or a `*types.…Type`, next, for an opcode that indexes a type | the immediate, resolved when the handler is built |
| a Go scalar | the decoded operand |
| a heap object type | the object a ref names; several functions of one opcode become a type switch, and no match is `ErrTypeMismatch` |
| `types.Boxed` | the word itself |
| result: a scalar, `types.Value`, `types.Boxed` | boxed; allocated; stored as it is, owned by the caller |
| second result `bool`; last result `error` | an `i1` pushed on top; the trap |

A value function `MUST` borrow its operands and never release one, retain what it stores, and leave everything as it was when it returns a trap or panics. A function generic over `types.Scalar` is one operation per typed array.

A stack handler `MUST` advance `c.ip` by the instruction's width when it is built, advance the frame's `ip` by it when it runs, check stack bounds, and balance the references it takes.

The agent `MUST` run `make generate` after changing a declaration, and `MUST NOT` edit a generated file. Generated output `MUST` contain no timestamps or absolute paths; `make check-generated` fails on stale output.

## Native

An opcode the native tier does not lower stays an `exec` and is handled by the existing exit/deopt path; nothing else changes. To lower one, the agent `MUST` in order:

1. add the SSA operation to `internal/ssa/operation.go`, named `domain.verb`, with its effects and its type and arity rule in `internal/ssa/verify.go`;
2. add its row to `internal/transform/opcode.go`, the one table relating opcode to operation, condition, and lanes;
3. add its unit, the function that lowers it, and its row in `units`: of `internal/jit/object` when the operation is on a reference, map, walker, or continuation and `object.Target` has every row it takes, else of `internal/jit/arm64/ops.go` and `internal/jit/amd64/ops.go`, both. A unit is the steps of the operation in order, and steps that units share live in `machine.go` or beside them.

A new lowering `MUST`:

- call `compile.Driver.Serve` before it emits a row when it cannot lower the operation as it stands;
- preserve the stack-code ownership and failure semantics;
- use the runtime contract in `jit-internals.md` rather than duplicate interpreter behavior.

See `jit-internals.md` and `units` in `internal/jit/object/object.go` and `internal/jit/<arch>/ops.go` for the current set.

## Tests

The agent `MUST` add runtime behavior to the existing opcode corpus when one row proves it. It `MUST` add verifier cases for rejected bytecode and architecture-specific tests for native contracts. It `MUST` follow `testing.md` for TDD and golden rules.

## Documentation

Update only the owner of changed facts:

| Fact | Owner |
|---|---|
| semantics/status | `instruction-set.md` |
| verification | `verification.md` |
| ownership | `memory-model.md` |
| representation/kinds | `value-representation.md` |
| JIT contract | `jit-internals.md` |

## Validation

The agent `MUST` run:

```bash
make check-generated
make lint
```

When native lowering is affected, the agent `MUST` run the affected targets' tests and benchmark gates; `make test-windows` runs the x86-64 ones from another machine (`testing.md`).

## Related

- `instruction-set.md`
- `verification.md`
- `jit-internals.md`
- `testing.md`
