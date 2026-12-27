# Memory Model

Heap storage, reference ownership, RC, cycle collection.

## Ownership

| Concern | Owner |
|---|---|
| Heap / RC | `types/heap.go` |
| Threaded ownership | `interp/threaded.go` |
| Host heap API | `interp/host.go` |
| Heap object types and their ownership | `types/array.go`, `struct.go`, `map.go` |
| Boxed values | `types/boxed.go` |

## Model

- Heap refs are stable indexes; `0` is permanent null.
- Only `KindRef` is reference-counted.
- Ref-containing heap values `MUST` implement `types.Traceable`.
- `Heap.Dec` is iterative.
- `types.Heap` holds the slots, their counts, the free list, and the struct and array free lists; `interp.Interpreter` embeds it by value and reaches its runtime through `Hooks` (`Exhaust`, `Fault`, `Finalize`, `Collect`).

Native execution MUST preserve the threaded ownership totals.

While native code runs, the tcache (`jit-internals.md`, Reserve) owns the structs and arrays it built ahead: each is a live slot of count 1 that no program value references. `HeapLen` and `RefCount` can read higher than threaded execution would until the tcache is returned. It is returned at every return to the interpreter at native depth 0, so after `Run` the heap holds only what the program owns, and an array it returns is reused at once, not only at Reset, since no host could have loaded it; a heap limit counts cached slots, and reaching it returns the tcache before it fails.

## Transfers

| Operation | Result |
|---|---|
| `Alloc` | creates one owned ref |
| `Retain` / `DUP` | adds one owner |
| `Release` | removes one owner; zero triggers reclamation |
| stack push | takes ownership |
| stack load | borrows slot ownership |
| local/global/upvalue store | retains new, releases old |
| `CLOSURE_NEW` | transfers function/capture ownership |
| `RETURN` | releases frame-owned values |
| native call to a borrowed parameter | caller keeps ownership; materialization restores it |
| native `RESUME` of a fresh body | moves the handle's reference to the prompt and the callee reference to the body's frame, as threaded `RESUME` does; materialization rebuilds both |
| native `SUSPEND` and `RESUME` of a suspended body | moves the slots and stacks of the body's frame and of every frame above it into the handle's image and back, and the handle between the prompt and the clause, as threaded `SUSPEND` and `RESUME` do; each unwinding activation retains the arguments it lent its callee, which the image's callee frame then owns, as materialization does, and its rewind releases them; an inner prompt's handle moves into the image with its reference, as threaded `SUSPEND` captures it, and back to a native prompt on rewind; native code and Go share writing the image (`jit-internals.md`, Exits, Suspend); the handle suspended to is re-armed when the prompt holds its only reference, and otherwise Go moves the image to a new handle the prompt then owns and leaves the old one consumed with its other holders (`ExitSuspend`), as threaded `SUSPEND` does |
| served `RESUME` or `RESUME_THROW` (`ExitResume`) | native code hands the values and the handle, each owned, to threaded `RESUME`, which runs on a stand-in frame and leaves the results or the clause's values and handle owned in the callee frame's slots, as a served call leaves its results |
| value opcode (`interp/ops.go`) | borrows its operands and retains what it stores; a result belongs to the caller. The exact handler writes the results, then releases each operand that can name a heap cell, so a trap leaves every operand |
| `array.get`, `struct.get`, `array.new`, `array.append`, `map.new` | as the container method it runs (Container Ownership) |

Transfers `MUST` preserve counts exactly. Native execution `MAY` borrow backing storage, but deopt/exits `MUST` restore interpreter ownership.

## Map Storage

`types/map.go` owns map storage. One `Map` serves every key type: it keeps its entries in an open-addressing table of four flat arrays that hold no Go pointers, so native code reads them without touching a Go map. A `Map` `MUST` come from `NewMap`; its zero value is not usable.

The key kind (`MapType.KeyKind`, which is `KindAny` for an `any` key) fixes how a key is stored and compared. `value-representation.md`, Map Key Words, owns the table word each key kind stores and how it matches.

An `i64` key outside the inline range is an `I64` heap cell the map holds a reference to: `Store` and `Swap` adopt the incoming cell, which other owners may share, and release one whose value fits inline. `Range` lends the cell; `map.iter` hands out fresh copies. `Accepts` is the check before a key enters: a scalar fits unless the map is keyed by a reference type, and a reference fits a `string` map when it is a `String`, an `i64` map when it is an `I64`, and any other reference-keyed map always; an `any` map also takes a scalar.

| Part | Contract |
|---|---|
| Capacity | a power of two, at least 8 |
| Hash | the key's base hash (its word, the content hash of a `String`, or the integer in a wide `I64` cell) xor a random per-table seed, times a fixed constant; the top bits pick the home slot and the seven bits below them the tag. The seed survives rehash and `Clone`, so keys crafted to collide for the bare constant spread out; it never affects iteration order |
| Slot | key word, then `Boxed` value word, in `slots`; control byte `empty` (0), `dead` (1, a tombstone), or `full` (`0x80` with the tag) in `ctrl`; probing is linear and passes every slot whose control byte is not the key's tag. An insert takes the first tombstone on its probe, else the empty slot that ended it |
| Order | `order[:used]` lists the slot of every insert since the last rehash, the rehash's own re-inserts first, and `pos[slot]` is the position of the slot's latest insert; position `p` is live while slot `order[p]` is full and `pos[order[p]]` is `p` |
| Load | `used`, which bounds live entries plus tombstones, stays at or below three quarters of capacity; an insert past that rehashes the live entries, in order, into fresh arrays, doubling them when live entries exceed three eighths and keeping the size otherwise |

Native code serves maps of every key kind (`i1`, `i8`, `i32`, `i64`, `f32`, `f64`, `string`, `any`); the rare keys bridge (`jit-internals.md`, Maps). A reference key takes the reference counts `Store` and `Delete` do: a miss holds one more reference to the key, a hit none, and a delete releases the stored key, then the value, then the incoming key. It reads and writes the table through `jit.OffsetMap*`, and `MUST` choose the same slot, write the same control byte, append the same `order` entry, write the same `pos` word, and make the same `count` and `used` updates as `Store`, `Delete`, and `Load`, and `MUST NOT` rehash: an insert past the load takes the Go `Store`. It `MUST NOT` write `gen`, `epoch`, a slice header, or `seed`.

## Container Ownership

An `Array`, `Struct`, or `Map` owns the references its words hold and releases them through the heap it is bound to. A constructor binds the container to the heap it is given. A container built with a nil heap is unbound, and `Heap.Adopt` binds it without changing a count; `Interpreter.Alloc`, `Push`, and `Store` adopt through it, and `Heap.Add` takes only a container already bound to its heap. Those three return `ErrTypeMismatch` for a container bound to another heap. An unbound container panics with `ErrDetached` when it must reach a heap: to release a reference, or, for a map, to read a reference key.

Every method finishes its structural change before it releases anything, so a finalizer (`io.Closer.Close`) that reaches the container sees it whole. `Heap.Retain` counts `null`; `Heap.Release`, and the release of a reclaimed or replaced value's references, skip it, so `null`'s count never falls and a `null` word is never owed a release.

| `Array` method | Ownership |
|---|---|
| `NewArray(heap, typ, size)` | `size` zero values: a reference element is the `null` word |
| `Index` | borrows |
| `SetIndex` | takes the new word, releases the replaced one |
| `SwapIndex` | takes the new word; the replaced one moves to the caller |
| `Fill(v, from, n)` | takes one reference to `v` and adds `n-1`; `n` not positive releases `v`; releases the replaced words |
| `Copy(at, src, from, n)` | retains the copied words, `null` included, and releases the replaced words; `src` may be the array itself |
| `Append` | takes the words |
| `Delete` | the removed word moves to the caller; the vacated word becomes `null` |
| `Clone` | a bound copy retains every reference, `null` included; an unbound copy shares its words |

| `Struct` method | Ownership |
|---|---|
| `Field`, `FieldByName` | borrows |
| `SetField` | takes the new word; a reference field releases the replaced one |
| `SwapField` | reference field: takes the new word; the replaced one moves to the caller |
| `Raw`, `SetRaw` | the stored word, uncounted; `SetRaw` `MUST NOT` name a reference field |
| `Clone` | as `Array.Clone` |

| `Map` method | Key | Value |
|---|---|---|
| `Load` | borrowed | borrowed |
| `Store` | taken; a hit keeps the first key and releases the incoming one | taken; a hit releases the replaced value |
| `Swap` | taken as `Store` | taken; a hit returns the replaced value to the caller unreleased |
| `LoadAndDelete` | borrowed; the stored key is released | moves to the caller |
| `Delete` | borrowed; the stored key is released | released |
| `Clear` | every key released once | every value released once |
| `Clone` | a bound copy retains every ref, `null` included | same |

Indexes behave like Go indexing: an index out of range panics. The interpreter checks every index before it calls a method.

## Map Iteration

A walk over a map (`Range`, `map.iter`) yields entries in insertion order for every map, constants and host-map copies included: an update keeps the entry's place, and a key deleted and stored again goes last. A host-map copy takes the order Go's map range gives. Under mutation, `map.iter` `MUST` produce every entry present for the whole walk exactly once and `MUST NOT` produce a key deleted before the walk reaches it. It also produces every entry inserted during the walk, once: a rehash ends the table's `epoch` with the order positions it dropped, and the walk follows the epochs to its place in the new order, so it never reads an entry the table gave up. A walk that inserts a new key at every step therefore never ends. A table has no epoch until its first walk; after that every rehash records one, and a walk left unfinished keeps the epochs after its own reachable. `map.clear` ends every walk, which then yields nothing more.

`map.iter` over a `HostMap` walks a snapshot copy taken when the walker is made, so later changes to the Go map are not seen. A key that is a wide `i64` is boxed into a fresh `I64` cell for each element, owned by the receiver of the suspension. A key or value that is a reference is retained for the receiver.

## Array Iteration

`array.iter` reads the array's length at every step, so an element appended during the walk is walked too. A delete of the element just yielded, or of an earlier one, shifts the rest down and skips the element that followed. A `HostArray` is walked live, through the Go slice the host owns.

## Continuations

A continuation is a heap object whose state is one of fresh, suspended, running, or consumed.

| State | Owns |
|---|---|
| fresh | one reference to its callee, or to a container for a built-in walker |
| suspended | an image of the suspended body: its stack values, the callee of each frame that owns it, and each inner continuation it captured with its frames; plus the callee or container of a body in Go |
| running | nothing; the frames and stack are the interpreter's, and the running prompt owns one reference to the handle |
| consumed | nothing |

`Continuation.Refs` reports the owned references of a continuation that is not running, so the collector sees the image.

`RESUME` consumes the continuation it takes. At the next suspension the same handle is re-armed, its image rewritten and its state suspended, when the prompt holds the only reference to it. If another reference exists, such as a local, a global, or a queue slot, the suspension makes a new handle that takes the image, and the old handle becomes consumed. The resumer receives the handle under the reference the resume consumed, or the new handle's. A body that returns, throws out of the continuation, or traps ends it consumed and releases its image. A resume of a running handle traps `ErrContinuationRunning`; of a consumed one, `ErrContinuationConsumed`.

A suspension searches prompts innermost first and captures the frames, operand stack, and inner prompts above the prompt that takes its tag.

## Copy

`Interpreter.Copy(src, v)` brings the graph one value reaches from the heap of `src` into the heap of the receiver, so a value crosses between interpreters of one `Pool`. Each heap keeps its own slot and its own count over a Go value both point at, and Go's collector owns the Go value's lifetime across heaps. Both interpreters `MUST` come from one snapshot of a program, which is the interpreters of one `Pool`: a function's constant index and a tag mean the same only then, and two pools never share a snapshot, even over one program or one without constants. `src` `MAY` be the receiver, which copies within one heap. The calling goroutine `MUST` own both interpreters while `Copy` runs. The caller owns one reference to the result in the receiver and keeps its own to `v`.

A container is bound to one heap and holds addresses of it, so `Copy` builds a new one and recurses; a value that holds no address and is immutable, or is opaque, is shared.

| Value | Copy |
|---|---|
| scalar, null | the same word |
| string, wide `i64` | shared: a new slot over the same Go value |
| function, host function | shared: the constant of the receiver that holds the same Go object at the same address, else a new slot over that object, never a clone |
| any other host value that is not `Traceable` and has no `Close` | shared |
| array, typed array, struct, map | a new container filled with copies, a map in insertion order |
| closure | a new closure over the function and copies of its upvalues |
| fresh continuation | a new fresh continuation over a copy of its callee; a guest `CONT_NEW` over a host function is copied, and the host function is shared |

Nothing else copies and is `ErrTypeMismatch`: a continuation that has run or is suspended, a walker, a continuation whose body is a Go function made by `NewContinuation`, which holds no callee to copy, an error, which is mutable, a host view (a constant one included, which stays visible through `const.get`), a value with a `Close`, which each heap's finalizer would run, and a `Traceable` host value, whose `Refs` name addresses of `src`, such as a task future or channel. A host value shared across interpreters, `HostFunction` included, `MUST` be safe for concurrent use. A value reached twice is copied once, so sharing and cycles survive. A failed copy, `ErrTypeMismatch` or `ErrHeapExhausted`, leaves the receiver no reference to the partial copy: the one reference to the partial root is released, and a container the copy had already linked into a cycle is garbage until the next collection frees it.

## Representation

A heap object keeps its Go representation type for its lifetime and, for a struct, array, or map, its declared type (`Type().Equals`). A scalar cell, a `String`, a `Function`, a `Closure`, and a continuation are immutable: `Interpreter.Store` returns `ErrTypeMismatch` for any of them as the target, and for a value that would change another slot's representation. A map keys a string by its cell, and native code reads a scalar cell once and keeps its value raw, so neither may change under an alias. Optimizer guards on a shape rely on this. A value borrowed by `Load` keeps it too: a host changes a container only through its methods, while it holds a counted reference.

A finalizer (`io.Closer.Close`) runs as host code with the VM mid-instruction: it `MUST NOT` write a local or a global (`SetLocal`, `SetGlobal`, and a call of a VM function return `ErrHostCall`), since optimized code holds both across a release.

## Reference Counting

`types.Heap` owns the slots, counts, free lists, and collection (`Interpreter.Heap`). `Inc(addr, n)` adds owners. `Dec(addr)` removes one; zero clears the slot, recycles the index, and iteratively releases child refs. The `Interpreter` host API validates an address, then calls these unchecked methods; the interpreter supplies `types.Hooks` for what the heap cannot own: finalizing a function or closer, flushing the native tcache when the limit is reached, faulting on corruption, and the collection metrics.

Counts cover heap edges plus frame, global, stack, temporary, continuation, and host owners.

A slot the unwinder can see owns what it holds, or holds nothing that counts. A trap releases every value left on the stack, so an instruction releases an operand only past its last check, or clears the slot before the release (`unboxI64`).

## Traceable

```go
Refs(dst []types.Ref) []types.Ref
```

Implementations `MUST` append child refs without mutating existing entries and `MUST` allocate nothing for no-child traversal.

## Cycle Collection

Trial deletion subtracts heap-to-heap edges from exact counts, marks from externally owned objects, reclaims unmarked allocated objects, then repairs surviving counts.

Heap indexes never move. Collection runs adaptively and before the hard heap limit. After construction, the heap first collects when it holds `max(capacity, baseline + 64)` slots, capped at the limit. After `Reset`, and after every collection, it collects when it holds the live slots plus `max(live - baseline, 64)`, capped at the limit.

## Strings

Published strings are immutable. Concatenation `MAY` reuse interpreter-local append storage; writes `MUST` occur beyond published lengths, and reallocation `MUST` preserve old storage.

## Reset and Host

`Reset` invalidates runtime objects and may reuse cleared generic-array storage; reused headers `MUST` have no prior type or contents.

Constants load through one path at construction and at `Reset`. A constant `Array`, `Struct`, or `Map` `MUST` be unbound and hold no reference word except null, wide i64 keys and values included, because an address names a slot of some other heap; `program.Verify` rejects one with `ErrConstantRef`, and nested references go through `ArrayLiteral`, `StructLiteral`, and `MapLiteral`. Each interpreter `MUST` own a copy of every mutable constant (arrays, structs, maps, errors), so mutation never reaches the program or another interpreter, and `Reset` `MUST` reload them at unchanged heap addresses with initial contents and no ref into the dynamic region.

Host-backed views (`HostArray`, `HostStruct`, `HostMap`) are the exception: they address Go memory and are not cloned, so a host view used as a constant stays shared with the host and with other interpreters, and `Reset` `MUST NOT` be expected to restore what writes through it changed. Their write methods (`SetField`, `SetElement`, `Fill`, `Append`, `HostMap.Set` and `Delete`) and `HostMap.Get` copy what they are passed and release nothing: the caller keeps its reference.

Host refs use the same retain/release model. Host values `MUST NOT` implicitly own VM refs; a value returned by `Marshal` owns the refs it holds until the VM takes it. A host value that is `types.Traceable` owns exactly the refs its `Refs` reports. A scheduler, such as `task`, also owns refs `Refs` does not report, for example a parked task's continuation; the collector counts them as external roots. `tasks.md` Ownership owns who releases each. Per-API ownership belongs to `host-integration.md`.

## Related

- `host-integration.md`
- `value-representation.md`
- `jit-internals.md`
