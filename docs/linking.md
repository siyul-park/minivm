# Linking

Owns how separately built programs become one runnable program: symbols, declarations, link order, entry construction, relocation, type identity, origins, and the text sections. Readers are front-end authors and library authors who produce or combine `program.Program`s.

## Ownership

| Concern | Owner |
|---|---|
| `Link`, `Symbol`, `Origin`, `Program.Lookup`, `Builder.Import`, `Builder.Export` | `program/` |
| symbol and declaration checks | `program/verify.go` (`verification.md`) |
| operand spaces that relocation rewrites | `instr/type.go` (`instruction-set.md`) |

## Symbols

A `Symbol` names one slot, `Index` of `Space`, with an uninterpreted `Name`. Only `const`, `global`, and `tag` slots link; types merge by structure and are never named.

| Table | Meaning |
|---|---|
| `Imports` | the slot is a declaration to resolve |
| `Exports` | the slot is a definition to offer |

The slot is an ordinary pool slot, so program code uses it with `const.get`, `closure.new`, `call`, `global.get`, and `suspend` before and after linking; link changes only the operand index.

| Space | Declaration at an import slot | Definition |
|---|---|---|
| `const` | a body-less function (`verification.md`) | a function with code or a host function; a non-function constant `MAY` be exported for `Lookup`, but no import resolves to it |
| `global` | the global slot, typed by `Globals` | the exporter's global slot |
| `tag` | a `*types.Tag` with the signature | the exporter's `*types.Tag` |

- An export `MAY` name an import slot of its own program; that re-exports the name and is followed to its definition.
- `verification.md` owns the rules on declarations, unique export names, and the `ErrUnresolved` that stops a program with `Imports` from running.

## Link Order

`program.Link(progs...)` is the only resolver.

1. Every input is verified, then cloned; inputs are never mutated.
2. Exports are collected by name; a name defined twice is `ErrDuplicate`, naming both inputs.
3. Each import resolves to the export of the same name, in any input order, so inputs may call each other.
4. The import and its definition `MUST` agree on space and, by `Equals`, on type, else `ErrIncompatible` naming the importing and the exporting input.
5. An import with no export, or a re-export cycle, is `ErrUnresolved`; the error lists every such import.
6. Constants, globals, and tags are concatenated in argument order. A declaration has no slot of its own and maps to its definition's slot. A `*types.Tag` pointer shared by two inputs is one slot.
7. Each final pool `MUST` hold at most 65536 entries, else `instr.ErrOperandRange`, checked before any operand is rewritten.
8. Every `instr.Type.Spaces` operand of every function, nested ones included, and of the top-level code is rewritten in place. Widths do not change, so branch offsets, handlers, and positions stay valid.
9. The result is verified.

The same inputs in the same order give the same program, `Origins` included. `Link()` with no inputs returns an empty program.

## Entry

Inputs are initialised in argument order and the last input is main.

| Part | Result |
|---|---|
| input before main with top-level code | a function constant named `init`: the input's top-level code, then `return`, with its `Locals`, `Handlers`, and `Positions`, placed after that input's constants |
| input without top-level code | no init |
| main | its `Locals`, `Handlers`, `Positions`, and stack; its code is preceded by `const.get k; call` for each init in order, and its handlers and positions shift by that prefix |

A top-level `return` ends only its init, values an init leaves on the stack are released by its `return`, and an exception an init raises is not caught by main.

## Type Identity

Two pool types are one entry when their `String()` is equal, field names included, so structs that differ only in field names stay distinct. `Parse`, `Builder.Type`, `CompactPass`, and `Link` share this identity. It keeps one pointer per type so the JIT's struct guard holds across inputs. A type object is never mutated; a type with a changed child is copied.

## Origins

`Program.Origins` holds one `Origin` per link input: the first constant, global, and tag slot that input holds. Empty means one input at 0. An origin of an input that already has `Origins` is the count of final slots that input's slots before it became, so a tag pointer the link shares does not move it. The VM never reads origins and `Verify` does not check them. A debugger maps a function slot to its input from them, then resolves `Position.Source` with that input's own source map: `Name`, `Positions`, and source IDs pass through unchanged.

## Text Form

```text
.constants
0000:	func(any)
	name "task.spawn"
0001:	func(i32) i32
	local.get 0
	return
.imports
0000:	const 0 task.spawn
.exports
0000:	const 1 main.run
.origins
0000:	constants=0 globals=0 tags=0
```

An entry is `<space> <index> <name>`; the name is the rest of the line. An origin is `constants=N globals=N tags=N`. A declaration is a `.constants` entry without a body.

## Host Access

```go
sym, ok := linked.Lookup("main.run") // Symbol{Space: instr.SpaceConst}
fn, err := vm.Const(sym.Index)
out := make([]types.Boxed, 1) // one per return of main.run
n, tag, err := vm.Invoke(ctx, fn, nil, out) // tag != nil: main.run suspended
```

A global export goes through `Interpreter.Global` and `SetGlobal`; a tag export is `linked.Tags[sym.Index]`.

## Related

- `verification.md`
- `instruction-set.md`
- `host-integration.md`
