# Host Integration

Owns how a Go host calls the VM and is called by it, and who owns each value and heap ref, for embedders choosing among the codec, host-function, and manual-ref APIs.

## Layers

Use the first layer that fits; descend only for the stated need.

| Order | Layer | APIs | Use |
|---|---|---|---|
| 1 | Codec | `Registry`, `Interpreter.Marshal`, `Interpreter.Unmarshal` | Go values and funcs in either direction; the default path |
| 2 | Host function | `HostFunction`, `NewHostFunction`, `Continuation`, `NewContinuation`, `Interpreter.Invoke`, `Interpreter.Resume`, `Interpreter.Throw`, `Scheduler`, `WithScheduler`, `types.Boxed` | hot paths, calls that need no conversion, and a Go body the guest resumes and suspends |
| 3 | Manual refs | `Alloc`, `Retain`, `Release`, `Load`, `Store` | holding refs across calls |

Runnable examples for each layer are in `interp/example_test.go`.

## Codec

`Marshal` and `Unmarshal` use cached per-type codecs. A panic in a conversion returns as an error in both directions.

| Direction | Go | VM |
|---|---|---|
| `Marshal` | func | `HostFunction`; a `context.Context` first param is the active `Run` context and is not a VM param; a trailing `error` result is not a VM result |
| `Unmarshal` | VM function | typed Go func, called through `Invoke` with the context of its leading `context.Context` param, or `context.Background()` without one; a Go func cannot suspend, so a suspension that reaches its `Invoke` is thrown `ErrUnhandledTag` where it suspended, as a guest suspension with no prompt to reach traps, and the callee's handlers and `finally` bodies run; one it does not catch fails the call with `ErrUnhandledTag` |
| `Unmarshal` | continuation whose every suspension carries one value under one tag, such as a `MAP_ITER`, `ARRAY_ITER`, or `STRING_ITER` walker | `iter.Seq[V]` over the borrowed handle, which `MUST` outlive it: each loop resumes it through `Resume`, under the active `Run` context, or `context.Background()` outside `Run`, and yields each suspended value until it returns; a consumed or running continuation, a failed resume, a second tag, or a failed conversion panics |

A `Marshal`ed func becomes callable by `Alloc` then `SetGlobal`, or as a program constant.

On arm64, a `Marshal`ed func whose params and results are all primitive scalars (`bool`, integers, floats) with no custom conversion is called through Go's register ABI without reflection; it allocates nothing but a heap cell for each i64 result too wide to box. Any other call goes through `reflect.Value.Call`.

The reflect path's per-call scratch (argument slots, argument list, result holders, decoder and encoder) is pooled and reused, and primitive params and results convert without boxing. A call still allocates for the reflected result and anything the conversion must build: string results, i64 results too wide to box, extra results, and slice, map, pointer, struct and function params. A `HostFunction` written directly skips the reflection and the conversion, so it is the cheaper layer on a path that calls per iteration; `benchmarks.md` owns the measured cost.

An unmarshalled Go func returns a failed call as its trailing `error`. A func type without a trailing `error` panics on failure, so typed callbacks `SHOULD` declare one.

| Go | VM |
|---|---|
| `bool` | `I1` |
| `int8` | `I8` |
| `int16` / `int32` / `uint8` / `uint16` / `uint32` | `I32` |
| `int` / `int64` / `uint` / `uint64` / `uintptr` | `I64` |
| `float32` / `float64` | `F32` / `F64` |
| `string` | string ref |
| `[]T` | live host-array view |
| `[N]T` | VM array |
| `map[K]V` | live host-map view |
| exported struct | VM struct |
| struct with unexported fields | host-struct view |
| function | host-function ref |
| `any` | as the concrete type |
| `types.Value` | passthrough |
| `types.Boxed` | unboxed value; in a slot, the word as given |

## Reference Forms

A reference word in a slot, such as a struct field, array element, map key or value, or func param or result, is a value reference or a pointer (`value-representation.md`, Reference Words and Map Key Words, owns how each compares). A conversion picks the form from the Go value:

| Go value | Form |
|---|---|
| a `types.Keyer`, new, or already in the heap and named by its Go value | value |
| a copied struct or `[N]T`, `complex64`, `complex128` | value |
| a pointer, also to a struct or `[N]T`; a slice, map, or func; a struct exposed as a view | pointer |
| a `types.Boxed` | as given |
| a `types.Ref`, or any other `types.Value` object | pointer |
| the value an interface holds | as in a slot of its own type; a scalar is inline |

A pointer to a Go scalar or string converts to what it points at. Each conversion of a pointer makes its own view, so two conversions of one Go pointer are unequal. A `Marshaler` of a struct, array, or complex type keeps the form of a `types.Boxed` or `types.Ref` it returns; any other VM struct or array it returns is a value reference. A copied struct or array holds what its own fields convert to, so a slice, map, or opaque struct in it is a live view that compares by identity. Forms compare by VM type: two Go types with one VM type, such as two structs of equal fields or `int32` and `uint32`, give equal values, and `HostMap.Clone` keeps one entry for equal `any` keys. A `HostMap` whose key type is a copied struct, array, or complex holds no pointer: one finds and deletes nothing, and storing it is `ErrTypeMismatch`. Any other key decodes into the Go key type and compares as Go does, so the forms inside a key are ignored and a `types.Keyer` pointer is found by identity; `HostMap.Clone` compares by the forms above.

A `HostFunction` with an `any` param receives a scalar inline, so it `MUST` check `Boxed.Kind` before `Boxed.Ref`.

A host type compares by content by implementing `types.Keyer`: `Equal` values `MUST` hash equally, and `Hash` and `Equal` `MUST NOT` call the VM and `MUST` be safe for concurrent use.

The form belongs to the word, not the object:

| API | Form |
|---|---|
| `Marshal` | none: the result is a `types.Value`, so a host that builds `types.BoxRef(addr)` from it adds `ToValue` itself |
| `Push`, constant loading | value for a `types.Keyer`, else pointer; a `types.Boxed` is kept |
| `Load`, `Pop`, `Alloc` | none: they name objects and addresses |
| `PopBoxed`, `Peek`, `Global`, `Local`, `Const` | the word's |
| `Unmarshal` | ignored |

## Ownership

| API | Contract |
|---|---|
| `Marshal` | transfers the heap refs the result holds to the caller |
| `Unmarshal` | borrows the VM value; the Go value holds no VM ref |
| `HostFunction.Fn` params | borrowed for the call; `Fn` `MUST NOT` retain the slice |
| `HostFunction.Fn` results | the caller's slice, borrowed for the call; each `KindRef` word `Fn` sets in `results[:n]` is one owned ref of its own, transferred to the caller, or with a suspension to the prompt that takes it; returning a param means `Retain`ing it first |
| `Alloc` | transfers a concrete value to a new slot and returns one caller-owned ref, and releases what the value holds when the heap is full; an existing ref gains an owner |
| `Retain` | adds one caller-owned ref |
| `Copy` | copies a value of another interpreter of the same program into this heap and returns one caller-owned ref; `v` keeps its ref in the source (`memory-model.md` Copy) |
| `Release` | drops one caller-owned ref |
| `Load` | borrows; the count is unchanged |
| `Store` | transfers a concrete value of the slot's representation (Go type and declared type) to the slot and releases the replaced value; any other value is `ErrTypeMismatch`, and so is any value stored over an immutable target (Representation in `memory-model.md`) |
| `Push` | transfers the value or its ref to the stack |
| `Pop` | releases the stack ref and returns the detached value; a struct that release frees is not kept for reuse, so the host may keep it past later allocations |
| `PopBoxed` | transfers the stack ref to the caller |
| `SetGlobal` / `SetLocal` | transfer a different ref to the slot and release the replaced ref; `SetLocal` inside a host function or a finalizer is `ErrHostCall`, since the optimizer assumes only a call writes a caller local, and `SetGlobal` inside a finalizer is too |
| `Global` / `Local` / `Const` | borrow; the slot keeps its ref |
| `Continuation.Fn` params | borrowed for the call; `Fn` `MUST NOT` retain the slice |
| `Continuation.Fn` results | as `HostFunction.Fn`'s: `Fn` writes `results[:n]` and returns `n`, each `KindRef` word one owned ref of its own, transferred to the resumer; a non-nil error, a panic, or a count of values the type or tag does not take ends the continuation |
| `Invoke` | borrows `fn`; transfers `params`, released with the stack or on refusal; writes the values to the caller's `results[:n]` as `Resume` does, a suspension's continuation included |
| `Resume` | transfers `cont` and `params`, released with the stack or on refusal; writes the values to the caller's `results[:n]`, each `KindRef` word one owned ref, a suspension's continuation included, under `cont`'s reference unless another one is left (one-shot) |
| `Throw` | as `Resume`, with `exc` in place of `params` |

A value from `Marshal` owns the refs of its fields until the VM takes it. The caller `MUST` hand it to `Push`, `Alloc`, or `Store`, or drop it with `Alloc` then `Release`. Values with no refs, such as scalars, strings, slices, maps, and funcs, need nothing.

`Pop` frees the refs a value holds with its last reference, so read them before `Pop` or `Retain` them.

An exception that escapes `Run`, `Invoke`, `Resume`, or `Throw` is released before the call returns, its payload included. The returned error keeps the code, message, and frames; its `Value` names a released slot, so read the payload in a guest handler.

## Containers

A host builds a VM container with the interpreter's heap: `types.NewArray(vm.Heap(), typ, size)` and `Append`, `types.NewStruct(vm.Heap(), typ, fields...)`, `types.NewMap(vm.Heap(), types.NewMapType(key, elem), capacity)`, or `types.NewClosure(vm.Heap(), typ, fn, upvals...)`. One rule covers them: release what you made, never what you were lent. A container retains what it stores, so a reference made with `Alloc` is released after the store, and one read with `Index`, `Field`, or `Load` is not released; `SwapIndex`, `SwapField`, `Swap`, and `LoadAndDelete` give the old word with its reference. `Alloc` takes a container with what it holds and releases that when the heap is full; a container dropped without `Alloc` keeps its counts, so `Alloc` and `Release` it, or do not build it. A container of another interpreter is `ErrTypeMismatch`. A host `MAY` change a container through its methods while it holds a counted ref to it.

A host view (`HostArray`, `HostStruct`, `HostMap`) holds no reference, so a word it returns, such as from `Index`, `Field`, or `Load`, is one the caller releases. `HostArray.Clone` and `HostMap.Clone` return VM containers that are copies of the Go value; the map iterates in Go's order. `memory-model.md`, Container Ownership, states the rule.

## Host Functions

`HostFunction` bridges `CALL` to Go:

```go
func(vm *interp.Interpreter, params, results []types.Boxed) (n int, tag *types.Tag, err error)
```

`NewHostFunction` constructs it; `Typ` and `Fn` are public. `Invoke`, `Resume`, `Throw`, and `Continuation.Fn` share this shape: outputs go to `results[:n]`, as `io.Reader` reads. Native code that calls a host function stays native: the call is served through the same path as a VM callee, without a deopt, unless the host function suspends, which materializes its native callers and continues in stack code (`jit-internals.md` Served calls). The caller sizes `params` to `len(Typ.Params)` and `results` to at least `len(Typ.Returns)`; the built-in wrappers report `ErrTypeMismatch` for `params` of another length or `results` too short.

| `Fn` returns | `n` | The call |
|---|---|---|
| `tag == nil` | `len(Typ.Returns)` | returns `results[:n]` |
| `tag != nil` | `len(tag.Type.Params)` | suspends with `tag` over `results[:n]`, as `SUSPEND` does at the `CALL`: the handler search, an unhandled tag, and a host call's floor apply. A resume delivers the tag's returns as the call's returns, so `tag.Type.Returns` `MUST` equal `Typ.Returns` |
| any other | | raises `ErrTypeMismatch` at the `CALL`, as a wrong count ends a `Continuation.Fn`; the VM releases `results[:n]` |

The VM's `results` hold `max(len(Typ.Returns), p)` values, `p` the most params a tag of the program carries, so a suspension with a tag of the program fits; a tag with more params cannot be written.

`Fn` `MUST NOT` keep either slice after it returns. The slices never overlap, so `Fn` `MAY` write a result before it reads a param. Params are borrowed and results are owned. On success `Fn` `MUST` set every `results[k]` for `k < n`; each `KindRef` word it writes carries one owned ref of its own, so `Fn` `MUST` `Retain` a param before it writes that param's word as a result. The caller releases every argument, including one passed twice. On error the results hold no ref `Fn` owns, since `Fn` releases what it wrote, and the caller ignores them. A panic propagates: the VM zeroed the results before the call, and on a panic the words in `results` are the VM's, as the arguments are, each `KindRef` word released once when a guest handler catches the panic or by `Reset` or `Close`. Because the slices live on the VM stack, a VM call made from inside `Fn` runs above both, and `Push`, `Pop`, and `Peek` see the stack with the results reserved above the arguments, so `Fn` `MUST NOT` use them. Host functions `MUST NOT` call `vm.Run`.

A value's `Close` (`io.Closer`) runs when the VM frees the value, from an instruction that releases, such as a dropped global or array element, from `Reset`, or from a collection, and so can run in the middle of such an instruction. It runs as host code: `SetLocal` inside it is `ErrHostCall`, as in a host function, and so are `SetGlobal` and a call of a VM function, which a host function may make. The optimizer keeps locals and globals across a release, so `Close` `MUST NOT` write them. A panic in `Close` is no guest exception, since `Close` may run anywhere a count ends: the release completes, no guest handler sees the panic, and the run ends at its next safepoint, as a cancelled one does. The outermost call returns it, joined to any other error: `Run`, `Invoke`, `Resume`, or `Throw`, and outside a run `Pop`, `Release`, `Store`, `SetLocal`, `SetGlobal`, `Reset`, or `Close`, which still take effect, or return it beside their own error when they refuse. One that `Alloc`, `Push`, or a method of `Heap` runs outside a run waits for the next of these calls. `Pool.Put` leaves it to `Pool.Close`. Each failure is a `*interp.ReleaseError`, which names the value's type. `Pending` reads the failures that wait, which a `Scheduler` `SHOULD` check between two calls. One in a worker of the task scheduler ends the `Run` that lent the worker, as one in its own interpreter does. A host value whose `Refs` panics or names no slot is reported the same way, once for the value however often a collection reads it; its refs that name a slot are released.

A non-nil error ends the call and is raised as a VM trap with code `TrapCodeHostError`. A guest `try` region covering the call catches it as an `Error` value whose `Frames` are those an uncaught error would report. An uncaught error ends `Run` with a `*RuntimeError` that wraps it, so `errors.Is` finds the host error.

## Host Continuations

`Continuation` is a one-shot resumable computation whose body is Go; `NewContinuation(typ, fn)` constructs it, `Typ` is its function type, and a guest resumes it with `RESUME` as it resumes a `CONT_NEW` continuation. The built-in `MAP_ITER`, `ARRAY_ITER`, and `STRING_ITER` walkers are `Fn` bodies.

```go
func(vm *interp.Interpreter, params, results []types.Boxed) (n int, tag *types.Tag, err error)
```

`Fn` has the shape, `results` window, and ownership of `HostFunction.Fn`. Unlike a host function, a body runs on after a suspension: a later resume calls `Fn` again with the delivered values. A `CONT_NEW` over a host function runs it once, and a resume after its suspension returns the delivered values, as the suspended call would.

| Call | `params` | Return |
|---|---|---|
| first resume | the params of `Typ` | `tag == nil`: `Typ`'s returns in `results[:n]`, the continuation ends |
| later resume | the returns of the tag the previous call suspended with | `tag != nil`: the tag's params in `results[:n]`, the continuation suspends |

A suspension propagates past a `RESUME` without a clause for its tag, as for a guest body.

## Scheduler

`WithScheduler(s)` runs the top-level code of `Run` as a continuation, so the top level can suspend and a scheduler such as `task` can serve it. Without one, a suspension that reaches the top level is `ErrUnhandledTag` and nothing here applies.

```go
type Scheduler interface {
	Run(ctx context.Context, i *Interpreter, root types.Boxed) ([]types.Boxed, error)
}
```

| Aspect | Contract |
|---|---|
| root | a fresh continuation over the module code that takes nothing; its returns are whatever values the top-level code leaves, any number up to the `results` the scheduler resumes it with (Guest Calls), which a type cannot state, so the scheduler `MUST NOT` give root to guest code |
| loop | the scheduler continues root with `Resume` and `Throw`, as the host root, until it returns; `Run` is idle meanwhile, so `Invoke`, `Resume`, `Throw`, `Copy`, and the heap API work |
| locals | root starts with the locals the host set on the module frame before `Run`, as an unscheduled top level reads them, taking over their references; the module frame's own slots are zero afterward |
| result | `Run` pushes the values the scheduler returns, which it owns, after the module's locals, in the order a top level without a scheduler leaves them, so `Pop`, `PopBoxed`, and `Len` read them as before |
| once | the top-level code runs once per `Reset`: a `Run` after a success runs nothing, and a `Run` after a failure, whose top level is consumed, is refused with `ErrInterpreterBusy` until `Reset`, as after a `Run` that stopped with live frames |
| failure | `Run` returns the scheduler's error, or `ErrHeapExhausted` when root cannot be allocated, and leaves the module's locals only; what the scheduler held is reclaimed by `Reset` or `Pool.Put` |
| reentry | a `Run` inside the scheduler returns nil without running, since the top level is consumed; a `Run` inside a host function `MUST NOT` be made and is not refused; a nested `Invoke` or `Resume` is a root prompt of its own, so a suspension inside it returns to the host function that made it |
| fuel and context | `WithFuel` bounds the whole `Run`, every resume; `ctx` reaches every `Resume`, so cancellation stops the guest |
| frames | root runs on a frame above the host root's, so the module's locals take stack twice and `WithFrame(1)` is `ErrFrameOverflow` |
| `Pool` | the scheduler of a `Pool`'s options serves every interpreter at once and `MUST` keep the state of one `Run` inside that call; one that needs more interpreters of the same program borrows them from `Interpreter.Pool`, since only a `Pool`'s interpreters share a snapshot |

## Guest Calls

`Invoke` calls a VM function, closure, or host function with `params` that fit its signature, else returns `ErrTypeMismatch` before it runs, as the root prompt: it behaves as `Resume` of a fresh continuation over `fn`, which only a suspension allocates; `Resume` continues a continuation, a `CONT_NEW` callee or a `MAP_ITER`, `ARRAY_ITER`, or `STRING_ITER` walker, as the root prompt, which takes every tag; `Throw` continues it by throwing at its pending `SUSPEND`, as `RESUME_THROW` does. `program.Program.Lookup` finds an export of a linked program by name (`linking.md`). A Go func bound to a VM function calls `Invoke`, and an `iter.Seq` bound to a walker calls `Resume`.

```go
func (i *Interpreter) Invoke(ctx context.Context, fn types.Boxed, params, results []types.Boxed) (n int, tag *types.Tag, err error)
func (i *Interpreter) Resume(ctx context.Context, cont types.Boxed, params, results []types.Boxed) (n int, tag *types.Tag, err error)
func (i *Interpreter) Throw(ctx context.Context, cont, exc types.Boxed, results []types.Boxed) (n int, tag *types.Tag, err error)
func (i *Interpreter) Breadth() int
```

| Caller | Runs |
|---|---|
| outside `Run` | as the root of a `Run` |
| inside a host function | nested on the same interpreter, above the host function's arguments and results |
| inside a finalizer | refused with `ErrHostCall` (see `Close` above) |
| during `Run`, outside a host function | refused with `ErrInterpreterBusy`, for example from another goroutine or a hook |
| after a `Run` that stopped with live frames (trap, hook stop, cancellation, fuel), until `Reset` | refused with `ErrInterpreterBusy` |

The calls write their outputs to the caller's `results` and allocate nothing of their own, so a caller that reuses one buffer resumes without allocating.

`Resume` passes `params` as the continuation's params on its first resume, else as the returns of its pending `SUSPEND`. A nil `tag` reports that it returned, `results[:n]` being its returns; otherwise `results[:n]` holds the params of `tag` followed by the continuation to resume next. A consumed or running continuation and a value that is not one are the errors `RESUME` traps with.

`results` bounds what the root prompt delivers, as the stack bounds a guest `RESUME`; no value is leaked:

| Short `results` | Outcome |
|---|---|
| fewer slots than the continuation's or `fn`'s type returns | `ErrStackOverflow` before it runs; `cont` and `fn` stay with the caller and `params` are released, as on `Invoke`'s refusal. A `Throw` that ends the continuation without running (a fresh one, a host body, a host function's suspension) is not refused |
| fewer than a suspension's tag params plus one, or than the values a module body leaves (Scheduler) | an `ErrStackOverflow` trap at the `SUSPEND`, the host function's suspension, or the end of the module code; a guest handler `MAY` catch it, otherwise the continuation unwinds as for any trap, its handlers and `finally` bodies running, is consumed, and its values are released |

`Breadth` returns the most params a tag of the program carries, so `results` of `Breadth()+1` hold any suspension the root prompt delivers.

`Throw` raises `exc` at the pending `SUSPEND`, so the guest's handlers and `finally` bodies run; the continuation is consumed unless a handler suspends again, and the results are `Resume`'s. A fresh continuation or a host body ends without running, and `Throw` returns the exception as the error.

A trap, throw, cancellation, or fuel exhaustion returns as the error, its frames the guest's above those of the host function's caller, if any, and the interpreter returns to the state the caller saw. A continuation whose activation the error unwinds is consumed. The hook and the profiler see only VM function instructions. A host function that receives a nested call's error decides whether to return it: if it does, the outer call raises it as above.

A suspension cannot cross a host frame: a `SUSPEND` that no prompt above the host function takes traps with `ErrUnhandledTag` there, which a guest handler above it catches.

## Boxed Values

`types.Boxed` is the VM stack word; `value-representation.md`, Boxing API, owns unboxing.

`PopBoxed` returns the raw stack word. For `KindRef` the caller `MUST` release the transferred ref when finished, or `Retain` first when another ownership is required. `Load` does not change ownership. A value from `Load` is borrowed: the caller `MUST NOT` change its type, and changes a container only through its methods while it holds a counted ref (Containers above), since the optimizer reads arrays and guards shapes on that representation.

A hook's `Local` and `SetLocal` are exact only on stack code (`debugging.md`, Precision).

## Heap API

```go
addr, err := vm.Alloc(types.TypedArray[int32]{1})
obj, err := vm.Load(addr)
err = vm.Store(addr, types.TypedArray[int32]{2})
obj, err = vm.Retain(addr)
err = vm.Release(addr)
```

Additional rules:

- Allocating an existing ref adds ownership; storing the same pointer/address is a no-op.
- Storing another heap address returns `ErrTypeMismatch`; share it with `Alloc(ref)`.
- Concrete pointers passed to `Alloc`, `Store`, or `Push` transfer unique ownership and `MUST NOT` already be VM-owned.
- Owned refs `MUST` transfer or release; leaked host ownership keeps objects alive.
- `vm.Heap()` returns the interpreter's `*types.Heap`, which a container binds to and takes its storage from (`types.NewArray`, `types.NewStruct`, `types.NewMap`). Its address methods are unchecked and serve the runtime: a host `MUST` use the checked `Interpreter` methods above to read, write, or count a slot.

`Store`/`Alloc` track crossed pointers to reject double ownership. Heap-stored dynamic functions receive callable dispatch slots and follow normal heap lifetime.

External dynamic functions `MUST` be verified before storage.

## Globals and Locals

Invalid heap addresses return `ErrSegmentationFault` and leave the slot unchanged. Assigning the current boxed value is a no-op and transfers no ownership.

The caller `MUST` retain before assignment when it must keep its ownership:

```go
if _, err := vm.Retain(addr); err != nil { return err }
if err := vm.SetGlobal(0, types.BoxRef(addr)); err != nil { return err }
```

## Limits

`WithHeap` sets initial capacity. `WithHeapLimit(n)` sets the most heap entries in use; `n <= 0` means unlimited. Deoptimization and leaving register code box values held unboxed and may pass the limit to do so; the next allocation that needs a new heap entry then fails. The Error of a trap may pass the limit, so a handler can catch exhaustion raised at it, unless the Error of an earlier one that passed the limit is still in use; the trap is then `Run`'s error. `New`, `Pool.Get`, `Alloc`, `Push`, and `Marshal` return `ErrHeapExhausted`; guest execution wraps it in `RuntimeError`.

## Related

- `memory-model.md` — heap ownership
- `value-representation.md` — boxed layout
- `tasks.md` — `task.Blocking`, which runs blocking Go work as a `HostFunction`
- `verification.md`
