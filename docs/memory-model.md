# Memory Model

Owns heap storage, reference ownership, reference counting, containers, and cycle collection, for contributors and embedders who hold VM references.

## Ownership

| Concern | Owner |
|---|---|
| Heap / RC | `types/heap.go` |
| Stack-code ownership | `interp/ops.go` for what an operation does, `internal/codegen/stack.go` for the depth checks and releases generated around one |
| Host heap API | `interp/host.go` |
| Heap object types and their ownership | `types/array.go`, `struct.go`, `map.go` |
| Boxed values | `types/boxed.go` |

## Model

The following `MUST` hold:

- Heap refs are stable indexes; `0` is permanent null.
- Only `KindRef` is reference-counted.
- Ref-containing heap values implement `types.Traceable`.
- Reference cleanup (`Heap.Dec`) is iterative.

`types.Heap` holds the slots, their counts, and the free lists; `interp.Interpreter` holds it by value and supplies `types.Hooks` for what the heap cannot own: `Exhaust` (flush the native tcache at the limit), `Fault` (corruption a collection finds), `Reject` (a host value whose `Refs` fails), `Finalize` (a function or closer), and `Collect` (metrics).

Native execution `MUST` preserve the stack-code ownership totals.

While native code runs, the tcache (`jit-internals.md`, Reserve) owns the structs and arrays it built ahead: each is a live slot of count 1 that no program value references. `HeapLen` and `RefCount` can read higher than stack execution would until the tcache is returned. It is returned at every return to the interpreter at native depth 0, so after `Run` the heap holds only what the program owns, and an array it returns is reused at once, not only at Reset, since no host could have loaded it; a heap limit counts cached slots, and reaching it returns the tcache before it fails.

## Transfers

| Operation | Result |
|---|---|
| `Alloc` | creates one owned ref |
| `Retain` / `DUP` | adds one owner |
| `Release` | removes one owner; zero triggers reclamation |
| stack push | takes ownership |
| stack load | borrows slot ownership |
| local/global/upvalue store | retains new, releases old |
| `CLOSURE_NEW` | the closure retains the function and each capture; the operands are released |
| `RETURN` | releases frame-owned values |
| native call to a borrowed parameter | caller keeps ownership; materialization restores it |
| native `RESUME` of a fresh body | moves the handle's reference to the prompt and the callee reference to the body's frame, as stack-code `RESUME` does; materialization rebuilds both |
| native `SUSPEND` and `RESUME` of a suspended body | moves the slots and stacks of the body's frame and of every frame above it into the handle's image and back, and the handle between the prompt and the clause, as stack-code `SUSPEND` and `RESUME` do; each unwinding activation retains the arguments it lent its callee, which the image's callee frame then owns, as materialization does, and its rewind releases them; an inner prompt's handle moves into the image with its reference, as stack-code `SUSPEND` captures it, and back to a native prompt on rewind; native code and Go share writing the image (`jit-internals.md`, Exits, Suspend); the handle suspended to is re-armed when the prompt holds its only reference, and otherwise Go moves the image to a new handle the prompt then owns and leaves the old one consumed with its other holders (`ExitSuspend`), as stack-code `SUSPEND` does |
| served `RESUME` or `RESUME_THROW` (`ExitResume`) | native code hands the values and the handle, each owned, to stack-code `RESUME`, which runs on a stand-in frame and leaves the results or the clause's values and handle owned in the callee frame's slots, as a served call leaves its results |
| value opcode (`interp/ops.go`) | borrows its operands and retains what it stores; a result belongs to the caller. The stack handler writes the results, then releases each operand that can name a heap cell, so a trap leaves every operand |
| `array.get`, `struct.get`, `array.new`, `struct.new`, `map.new` | as the container method it runs (Container Ownership), then the operands are released |

Transfers `MUST` preserve counts exactly. Native execution `MAY` borrow backing storage, but deopt/exits `MUST` restore interpreter ownership. It `MAY` also defer a release to its next exit (`jit-internals.md`, Release buffer), but never once the heap holds a value with a `Close`.

## Map Storage

`types/map.go` owns map storage. One `Map` serves every key type: it keeps its entries in an open-addressing table of four flat arrays that hold no Go pointers, so native code reads them without touching a Go map. A `Map` `MUST` come from `NewMap`; its zero value is not usable.

The key kind (`MapType.KeyKind`, which is `KindAny` for an `any` key) fixes how a key is stored and compared. `value-representation.md`, Map Key Words, owns the table word each key kind stores and how it matches.

An `i64` key outside the inline range is an `I64` heap cell, which the map shares with its other owners: a miss retains it, and a cell whose value fits inline becomes the inline word, which has no count. `Range` lends the cell; `map.iter` hands out fresh copies. `Accepts` is the check before a key enters: a scalar fits unless the map is keyed by a reference type, and a reference fits a `string` map when it is a `String`, an `i64` map when it is an `I64`, and any other reference-keyed map always; an `any` map also takes a scalar.

| Part | Contract |
|---|---|
| Capacity | a power of two, at least 8 |
| Hash | the key's base hash (its word, the content hash of a `String`, or the integer in a wide `I64` cell) xor a random per-table seed, times a fixed constant; the top bits pick the home slot and the seven bits below them the tag. The seed survives rehash and `Clone`, so keys crafted to collide for the bare constant spread out; it never affects iteration order |
| Slot | key word, then `Boxed` value word, in `slots`; control byte `empty` (0), `dead` (1, a tombstone), or `full` (`0x80` with the tag) in `ctrl`; probing is linear and passes every slot whose control byte is not the key's tag. An insert takes the first tombstone on its probe, else the empty slot that ended it |
| Order | `order[:used]` lists the slot of every insert since the last rehash, the rehash's own re-inserts first, and `pos[slot]` is the position of the slot's latest insert; position `p` is live while slot `order[p]` is full and `pos[order[p]]` is `p` |
| Load | `used`, which bounds live entries plus tombstones, stays at or below three quarters of capacity; an insert past that rehashes the live entries, in order, into fresh arrays, doubling them when live entries exceed three eighths and keeping the size otherwise |

Native code serves maps of every key kind (`i1`, `i8`, `i32`, `i64`, `f32`, `f64`, `string`, `any`); the rare keys bridge (`jit-internals.md`, Maps). A reference key takes the reference counts `Store` and `Delete` do: a miss holds one more reference to the key, a hit none, and a delete releases the stored key, then the value, then the incoming key. It reads and writes the table through `jit.OffsetMap*`, and `MUST` choose the same slot, write the same control byte, append the same `order` entry, write the same `pos` word, and make the same `count` and `used` updates as `Store`, `Delete`, and `Load`, and `MUST NOT` rehash: an insert past the load takes the Go `Store`. It `MUST NOT` write `gen`, `epoch`, a slice header, or `seed`.

## Container Ownership

A value that holds references counts them itself: an `Array`, a `Struct`, a `Map`, a `Closure`, and an `Error`. A method borrows every word it is given: it retains what it stores, makes the change, and then releases what the change removed, so a finalizer (`io.Closer.Close`) that reaches the container sees it whole. A word a method returns is lent while the container still holds it; a word the container no longer holds (`SwapIndex`, `SwapField`, `Swap`, `LoadAndDelete`) comes with its reference. `null` is never counted: `Heap.Retain` and `Heap.Release` skip it, as does the release of a reclaimed or replaced value's references. A container lives in the heap its constructor is given; `Heap.Add` takes a value with the references it holds and releases them when it refuses the value, and `Interpreter.Alloc`, `Push`, and `Store` return `ErrTypeMismatch` for a container of another heap. A host view holds no reference, so a word it returns comes with one. `Map.Zero` is null or a scalar, and `UPVAL_SET` writes a closure's upvalue slot as an opcode writes a local, with its own retain and release.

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

Nothing else copies and is `ErrTypeMismatch`: a continuation that has run or is suspended, a walker, a continuation whose body is a Go function made by `NewContinuation`, which holds no callee to copy, an error, which is mutable, a host view (a constant one included, which stays visible through `const.get`), a value with a `Close`, which each heap's finalizer would run, and a `Traceable` host value, whose `Refs` name addresses of `src`, such as a task future or channel. A host value shared across interpreters, `HostFunction` included, `MUST` be safe for concurrent use. A value reached twice is copied once, so sharing and cycles survive. A failed copy, `ErrTypeMismatch` or `ErrHeapExhausted`, leaves the receiver no reference to the partial copy: the copier releases its reference to each copy it made, and a container the copy had already linked into a cycle is garbage until the next collection frees it.

## Representation

A heap object keeps its Go representation type for its lifetime and, for a struct, array, or map, its declared type (`Type().Equals`). A scalar cell, a `String`, a `Function`, a `Closure`, and a continuation are immutable: `Interpreter.Store` returns `ErrTypeMismatch` for any of them as the target, and for a value that would change another slot's representation. A map keys a string by its cell, and native code reads a scalar cell once and keeps its value raw, so neither may change under an alias. Optimizer guards on a shape rely on this. A value borrowed by `Load` keeps it too: a host changes a container only through its methods, while it holds a counted reference. A typed array is a slice, so every one crossing to or from the host (`Load`, `Store`, `Alloc`, `Push`, `Pop`, `Retain`) takes a header of its own over the same elements: `array.append` grows the heap's header, in place in native code, and never the length of a slice the host holds. A value read straight from `Heap().At` is the heap's own header.

Which wide `i64` values share an `I64` cell is not promised: stack, register, and native code may box equal values in one cell or in several, so the number of cells and their counts (`HeapLen`, `RefCount`, and when a heap limit trips) may differ between them. Their values never do, and `ref.eq` compares them by value. Native code may also leave out a struct that only serves as a lookup's key (`pass-system.md`, Lookup keys), so a heap limit may trip, and a collection run, later than in stack code.

A finalizer (`io.Closer.Close`) `MUST NOT` write a local or a global, since optimized code holds both across a release; `host-integration.md`, Host Functions, owns what it may call.

## Reference Counting

`Inc(addr, n)` adds owners. `Dec(addr)` removes one; zero clears the slot, recycles the index, and releases child refs. The `Interpreter` host API validates an address, then calls these unchecked methods.

Counts cover heap edges plus frame, global, stack, temporary, continuation, and host owners.

A slot the unwinder can see owns what it holds, or holds nothing that counts. A trap releases every value left on the stack, so an instruction releases an operand only past its last check, or clears the slot before the release (`unboxI64`).

## Traceable

```go
Refs(dst []types.Ref) []types.Ref
```

Implementations `MUST` append child refs without mutating existing entries and `MUST` allocate nothing for no-child traversal. A host value's `Refs` that panics or names no slot is dropped from the walk, so a release always completes, and is reported as a panic of `Close` is (`host-integration.md`).

## Cycle Collection

Trial deletion subtracts heap-to-heap edges from exact counts, marks from externally owned objects, reclaims unmarked allocated objects, then repairs surviving counts.

Heap indexes never move. Collection runs adaptively and before the hard heap limit. After construction, the heap first collects when it holds `max(capacity, baseline + 64)` slots, capped at the limit. After `Reset`, and after every collection, it collects when it holds the live slots plus `max(live - baseline, 64)`, capped at the limit.

## Strings

Published strings are immutable. Concatenation `MAY` reuse interpreter-local append storage; writes `MUST` occur beyond published lengths, and reallocation `MUST` preserve old storage.

## Reset and Host

`Reset` invalidates runtime objects and may reuse cleared generic-array storage; reused headers `MUST` have no prior type or contents.

Constants load through one path at construction and at `Reset`. An `Array`, `Struct`, or `Map` lives in one heap, so it is not a constant: `program.Verify` rejects one with `ErrConstantRef`, and a program spells it as an `ArrayLiteral`, `StructLiteral`, or `MapLiteral`. Each interpreter `MUST` own a copy of every mutable constant (arrays, structs, maps, errors), so mutation never reaches the program or another interpreter, and `Reset` `MUST` reload them at unchanged heap addresses with initial contents and no ref into the dynamic region.

Host-backed views (`HostArray`, `HostStruct`, `HostMap`) are the exception: they address Go memory and are not cloned, so a host view used as a constant stays shared with the host and with other interpreters, and `Reset` `MUST NOT` be expected to restore what writes through it changed. Their methods borrow what they are passed, as Container Ownership states.

Host refs use the same retain/release model. Host values `MUST NOT` implicitly own VM refs; a value returned by `Marshal` owns the refs it holds until the VM takes it. A host value that is `types.Traceable` owns exactly the refs its `Refs` reports. A scheduler, such as `task`, also owns refs `Refs` does not report, for example a parked task's continuation; the collector counts them as external roots. `tasks.md` Ownership owns who releases each. Per-API ownership belongs to `host-integration.md`.

## Related

- `host-integration.md`
- `value-representation.md`
- `jit-internals.md`
