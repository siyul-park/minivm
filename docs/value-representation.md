# Value Representation

Owns the 64-bit `types.Boxed` word that holds a stack or global value, its kinds, and the native representation of each, for contributors and embedders who read or build values.

## Ownership

| Concern | Owner |
|---|---|
| Boxed layout | `types/boxed.go` |
| Kinds | `instr/kind.go` |
| Runtime types | `types/value.go` (`Type`) |
| Host conversion | `interp/codec.go`, `encode.go`, `decode.go` |
| Native representation: type to register class | `internal/jit/compile` (`vreg`) |
| Native word of a boxed value | `types/boxed.go` (`Boxed.Word`, `BoxWord`) |
| Native representation: lowering | `internal/jit/arm64` |

## Boxed Layout

minivm uses NaN boxing.

```text
63      52 51 49 48                               0
┌─────────┬───────┬────────────────────────────────┐
│  0x7FF  │  Kind │            payload              │
└─────────┴───────┴────────────────────────────────┘
           3 bits              49 bits
```

- Non-NaN values are `f64`; other values use quiet-NaN tags.
- `KindRef` stores a reference word.
- Tag `111` is reserved.
- `KindAny` is never a tag: the verifier uses it for an operand of any kind, and `MapType.KeyKind` for an `any` key.

A boxed NaN keeps its sign but not its payload:

- A positive `f64` NaN boxes as `BoxedNaN` (`0x7FF0000000000001`), whose tag is `KindF64`: a positive quiet NaN, such as ARM64's default NaN or Go's `math.NaN()`, would read as a tagged kind. A negative NaN never reads as a tag and keeps its bits. `BoxF64` and `BoxWord` canonicalize.
- Stack code boxes after every `f64` op, so every op reads a positive NaN as `BoxedNaN`. Native code keeps an `f64` in a register and yields the same bits: it canonicalizes a positive NaN wherever it boxes a register and wherever the payload could reach a result (the operand of `neg`, the magnitude of `copysign`, the operands of `i64.reinterpret_f64` and `f64.to_f32`). Every other `f64` op with one NaN operand keeps it positive or does not expose its payload.
- Exception: an `add`, `sub`, `mul`, or `div` of a positive and a negative NaN gives stack code's signaling `BoxedNaN` but native code's other operand, since a quiet hardware NaN loses ARM64's signaling-first propagation. IEEE 754 leaves that NaN unspecified.
- Native code stores an `f64` array element or struct field raw, so a host reading one may see an unspecified NaN payload; every read through the VM boxes or reinterprets it and sees stack code's bits.

| Kind | Payload |
|---|---|
| `KindF64` | IEEE-754 `float64` |
| `KindF32` | low 32 bits |
| `KindI64` | inline signed 49-bit integer |
| `KindRef` | heap index and value bit |
| `KindI32` | signed 32-bit integer |
| `KindI8` | signed 8-bit integer |
| `KindI1` | `0` or `1` |

## Reference Words

```text
63      52 51 49 48        33  32  31                 0
┌─────────┬───────┬───────────┬───┬────────────────────┐
│  0x7FF  │  Ref  │     0     │ V │     heap index     │
└─────────┴───────┴───────────┴───┴────────────────────┘
```

V, bit 32, says how the reference compares: a clear V makes a pointer, which compares by identity, and a set V a value reference, which compares by content. V belongs to the word, not to the object or its type, so one object can be reached both ways. `Boxed.ToValue` sets V, `Boxed.ToPointer` clears it, and `Boxed.ByValue` reads it; all three leave a null and a non-reference alone. In bytecode, `ref.to_value` and `ref.to_pointer` set and clear it, and `Heap.Forms` decides which forms an object has (`instruction-set.md`). Reference counting and object access read the heap index only. `types.Ref` holds the index only, so a reference that passes through it (`Unbox`) comes back a pointer. `Interpreter.Copy` keeps V on every word it copies.

## Zero

A non-parameter local, a global, a `STRUCT_NEW_DEFAULT` field, and an `ARRAY_NEW_DEFAULT` element start as `types.Zero` of their declared kind, so a `ref` or `any` slot is null. Null is exactly `BoxedNull` in every slot; `REF_IS_NULL` compares the whole word with it. Every tier observes the same words.

## Arrays

An array type has one representation. An array of a scalar element type is a `types.TypedArray`. A `types.Array` holds the elements of a reference element type only, and `types.NewArray` panics for a scalar one. Every source of an array, constant literals and marshaled Go arrays included, follows this; a null element of such a literal or Go array is zero in a scalar array.

## Computational Types

`i1`, `i8`, and `i32` share one 32-bit computational lane while retaining distinct runtime kinds.

```text
i8 & i8 → i8
i1 ^ i1 → i1
i8 + i8 → i32
comparison / eqz → i1
```

Constant folding `MUST` preserve the declared result kind.

Verification lets one of the three go where another is declared. The place decides: storing into it gives the value the declared kind, as `types.BoxWord` boxes its low 32 bits. An `i8` keeps the low byte, sign-extended, an `i1` is whether the value is nonzero, and an `i32` keeps the value. The places are parameters, results, captures, locals, globals, struct fields, array elements, and the values a `suspend` or a `resume` passes, of guest and host functions alike. A `local.tee` or `global.tee` leaves what the slot then holds. The results of a `return_call` have no frame left to convert them, so verification wants them of the kind the function declares (`verification.md`), and those of a callee of unknown type keep the kind the callee gave them. An `any` place keeps the kind the value has, so a mixed `select` stored there keeps the kind of the operand it chose.

## I64

`KindI64` covers:

```text
-2^48 <= v <= 2^48 - 1
```

Larger signed values `MUST` use heap-backed `types.I64` objects and `KindRef`.

`BoxI64` accepts only inline values. The interpreter performs heap promotion; native ARM64 `MAY` compute raw `i64` values until a boxing boundary.

## Boxing API

| Function | Result |
|---|---|
| `BoxI1` | `KindI1` |
| `BoxI8` | `KindI8` |
| `BoxI32` | `KindI32` |
| `BoxI64` | inline `KindI64` |
| `BoxF32` | `KindF32` |
| `BoxF64` | `KindF64` |
| `BoxRef` | `KindRef` |

`Boxed.Word` returns a value's native word and `BoxWord` boxes one of a given kind; they own the kind-to-word rule for SSA constants, bridged results, and exit-map values. A wide `i64` word is promoted by the caller before `BoxWord`.

Unboxing methods: `I32`, `I8`, `I64`, `F32`, `F64`, `Ref`, `Bool`. Callers `MUST` check `Kind()` unless the contract proves the kind.

## Map Key Words

A map key is one table word whose form depends on the map's key kind (`memory-model.md`, Map Storage, owns the table that holds it):

| Key kind | Table word |
|---|---|
| `i1`, `i8`, `i32` | the value zero-extended to its own width: `i1` 0 or 1, `i8` the low byte, `i32` the low 32 bits |
| `i64` | all 64 bits when the value fits the inline range, else the `Boxed` ref of an `I64` cell the map holds |
| `f32`, `f64` | the raw bits (`f32` in the low 32); `-0` is stored as `+0` |
| `string`, other reference types | the `Boxed` word |
| `any` (`KindAny`) | the `Boxed` word; `i8` and `i32` retag to `i32`, `i1` to `i32` 0 or 1 (any nonzero payload is 1), and floats follow the float rule |

A map keeps the key word it was first stored with, V included, and iteration returns that word.

Keys compare as `types.Heap.Equal` does in every `types.Map`, and `ref.eq` and `ref.ne` apply the same rule to their operands in every execution tier:

| Operands | Equal when |
|---|---|
| scalars | their Go values are equal: `-0` equals `+0`, a `NaN` equals nothing, and `i1`, `i8`, and `i32` are one integer kind |
| `String`, `I64` cell | the content or integer is equal, whatever V is; an `I64` cell also equals its inline integer |
| two pointers | they are the same word |
| a pointer and a value reference | never, even for one object |
| two value references to structs or arrays | the types are equal and so are all fields or elements, each compared by its own word under these rules |
| two value references to `types.Keyer`s | `Keyer.Equal` says so |
| two value references to anything else | they are the same word |

A value reference holding a `NaN` equals nothing, itself included.

The hash of a key is its base hash: the table word, except the content hash `String.Hash` (which mixes the process `Hashkey`) for a `String`, the value for a wide `I64` cell, a hash of the content for a value reference to a struct, array, or `Keyer` (a struct and an array mix their field or element hashes in order with `Hashkey`, a `Keyer` uses its `Hash`), and the entry's order position for a `NaN` or a value reference holding one. No key finds such an entry, so each store adds one that only `map.clear` removes, and those entries spread across the table instead of sharing one probe.

A comparison or hash has a budget: each struct, array of references, field, and reference element costs one, and so does every 64 bytes of a `String` or of a scalar array's elements. Visiting a field or element past the budget, as a value reference that holds itself does, panics with `types.ErrCompareLimit` before the map changes. A `String` or scalar array is compared and hashed whole, so one is within the budget at any length, alone or as the last field or element.

## Native Representation

| Static type | Native representation |
|---|---|
| `i1`, `i8`, `i32` | 32-bit integer lane |
| `i64` | 64-bit integer lane |
| `f32` | 32-bit float lane |
| `f64` | 64-bit float lane |
| `ref` | boxed 64-bit value |

Native code boxes only at VM-slot boundaries. Narrow and `f32` values use the low 32 bits; `f64` and `ref` use the full word. An `i64` slot is guarded before unboxing because a promoted value is a `KindRef`; `guard.kind` of a boxed `ref` word unboxes it as its result's scalar kind, falling through only when the word is an inline word of exactly that kind; a `Ref`-tagged word deopts, since a heap cell has an identity a raw value would lose (a wide `i64`'s `I64` cell included: its count and address), and a word of another kind would misread as inline; a wide native `i64` boxes through `ExitBox` (see `jit-internals.md`'s Exits section) rather than deopting.

An SSA constant (`ssa.Operation.Const`) is its result type's native word, `Boxed.Word` of the constant. For a non-ref kind that word is unboxed; `types.Boxed` appears only at the pool boundary and in the materializer. A `ref` constant's native word is already the boxed 64-bit value, since refs travel as boxed words.

Every interpreter, container, storage, or host boundary `MUST` restore the exact boxed representation and ownership.

## Related

- `memory-model.md`
- `jit-internals.md`
- `host-integration.md`
