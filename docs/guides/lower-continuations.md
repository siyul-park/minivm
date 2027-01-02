# Lower Continuations

Lowers source-language generators, `for`-in iteration, async tasks, and cancellation onto minivm continuation opcodes, for front-end authors.

`instruction-set.md` owns the semantics this guide relies on: Continuations for `CONT_NEW`, `SUSPEND`, `RESUME`, `RESUME_THROW`, clause stacks, and `*.iter`. `memory-model.md` owns continuation ownership and iteration under mutation. `guides/lower-exceptions.md` owns `try`/`finally` lowering.

## Operand Stack

Keep the continuation on the operand stack across a loop, never in a local. A `RESUME` that finds the continuation's only reference on the stack re-arms the same handle at the next suspension; a second reference, such as a local copy, makes every suspension allocate a new handle and leaves the old one trapping `ErrContinuationConsumed`.

Every loop below has one shape:

```text
step:                        ; stack: [cont]
  resume <clauses>           ; falls through with the body's returns
  br done
clause:                      ; stack: [tp* cont']
  <consume tp*, keep cont'>
  br step
```

A `RESUME` and its clause labels `MUST` agree on the stack at every join, so a loop that sends a value back resumes from the clause, not from `step` (Two-Way Generator).

## One-Way Generator

A generator body is a function that `SUSPEND`s a tag carrying each yielded value. `CONT_NEW` runs no source code; the body starts at the first `RESUME`, so the lowering needs no prologue yield.

```text
; sums the values a generator yields: 1 + 2 + 3
.code
  const.get 0
  cont.new
step:
  resume 1 0 1 got
  br done
got:                         ; stack: [y cont]
  swap
  local.get 0
  i32.add
  local.set 0                ; stack: [cont]
  br step
done:                        ; stack: [return of the body]
  drop
  local.get 0
.locals
0000:	i32
.constants
0000:	func() i32
	i32.const 1
	suspend 0
	i32.const 2
	suspend 0
	i32.const 3
	suspend 0
	i32.const 0
	return
.tags
0000:	yield func(i32)
```

The source `return` becomes the body's `RETURN`: the resumer sees it as the fall-through. A `RESUME` clause lists every tag the generator yields under; a generator that yields under one tag lists one.

## Two-Way Generator

A tag with returns delivers the resumer's value to the `SUSPEND`: `echo func(i32) i32` carries one value out and one in. The resumer pushes the reply under the continuation and resumes from the clause, so the loop is closed by the clause:

```text
; the driver answers each yielded value n with n * 10; the body returns the sum of the answers
.code
  const.get 0
  cont.new
  resume 1 0 1 reply
  br done
reply:                       ; stack: [n cont]
  swap
  i32.const 10
  i32.mul
  swap                       ; stack: [answer cont]
  resume 1 0 1 reply
done:
.constants
0000:	func() i32
	i32
	i32.const 1
	suspend 0
	local.set 0
	i32.const 2
	suspend 0
	local.get 0
	i32.add
	return
.tags
0000:	echo func(i32) i32
```

The first resume of a fresh continuation passes the body's parameters (none here); every later resume passes the tag's returns. A source `send(x)` lowers to the push of `x` before `RESUME`; a source `next()` is a `send` of the tag's zero value.

## Iteration

`MAP_ITER`, `ARRAY_ITER`, and `STRING_ITER` take a container and a tag with no returns, and leave a continuation that suspends once per element. A `for`-in over a container lowers as the one-way loop with the walker in place of `CONT_NEW`:

| Source | Instruction | Tag params |
|---|---|---|
| `for k in map` / `for k, v in map` | `map.iter` | `[K]` / `[K V]` |
| `for e in array` / `for i, e in array` | `array.iter` | `[E]` / `[i32 E]` |
| `for r in string` | `string.iter` | `[i32]` code point, or `[string]` one-rune string |

```text
; sums i * e over an array
.code
  i32.const 0
  local.set 0
  const.get 0
  array.iter 0
step:
  resume 1 0 1 got
  br done
got:                         ; stack: [i e cont]
  swap
  local.set 2                ; e
  swap
  local.set 1                ; i; stack: [cont]
  local.get 0
  local.get 1
  local.get 2
  i32.mul
  i32.add
  local.set 0
  br step
done:                        ; a walker returns nothing
  local.get 0
.locals
0000:	i32
0001:	i32
0002:	i32
.constants
0000:	[]i32 []i32{10, 20, 30}
.tags
0000:	each func(i32, i32)
```

A tag with several params leaves them above the walker, so the clause stores them in locals with `swap` and `local.set` until `[cont]` remains. A `break` drops the walker; a source `continue` is `br step`. A walker suspends as any continuation does, so a `RESUME` without the walker's tag lets each element reach an outer `RESUME`. `memory-model.md` owns what a walk sees when the container changes during the loop.

## Scheduler

A green-thread or async runtime is one `RESUME` loop whose clauses are the runtime's services. Each service is a tag: the task suspends under it, the scheduler serves it, and resumes the task with the result.

| Tag | Type | Scheduler action |
|---|---|---|
| `yield` | `func()` | requeue the task, run the next one |
| `await` | `func(i32) i32` | serve the request, resume with the result |

```text
; one task: yields once, then awaits twice; the scheduler doubles each request
.code
  const.get 0
  cont.new
step:
  resume 2 0 1 2 parked serve
  br done
parked:                      ; stack: [cont]
  br step
serve:                       ; stack: [request cont]
  swap
  i32.const 2
  i32.mul
  swap                       ; stack: [result cont]
  resume 2 0 1 2 parked serve
done:
.constants
0000:	func() i32
	suspend 0
	i32.const 5
	suspend 1
	i32.const 7
	suspend 1
	i32.add
	return
.tags
0000:	yield func()
0001:	await func(i32) i32
```

With several tasks the run queue holds continuations as `any`; the scheduler casts one back (`ref.cast`) before each `RESUME`, and `parked` appends the suspended continuation to the queue instead of branching back. A queue slot is a second reference, so each suspension allocates a new handle; that is correct, only slower than the operand-stack loop.

On ARM64, keep a task's `await` helpers plain functions reached through constant calls, and keep the driver's `RESUME` over a continuation it made with `CONT_NEW`: `jit-internals.md` Limits lists which suspensions switch natively and which `RESUME`s the interpreter serves, each served one costing about a served call that the loop's own native work must pay for.

A tag nobody handles traps `ErrUnhandledTag`; a front end that wants a default service installs the outermost `RESUME` with every tag it uses. A suspension inside a host function's nested `Invoke` or `Resume` returns to that host function, which decides: a Go func the codec binds throws `ErrUnhandledTag` back at it (`host-integration.md` Codec).

## Cancellation

`RESUME_THROW` resumes a continuation by throwing at its suspension point instead of delivering values. Handler search then walks the continuation's frames, so a source `finally` or `with` around the `SUSPEND` runs as it does for a call (`guides/lower-exceptions.md`, Finally) and rethrows; an exception no handler in the body catches finishes the continuation and raises at the `RESUME_THROW`.

A fresh continuation never runs: `RESUME_THROW` consumes it and raises at the resumer. A source `close()` or `cancel()` lowers as:

1. `RESUME_THROW` with a reserved exit exception inside a handler range.
2. The handler's filter returns on the exit exception, or on the error that finishing raises, and rethrows anything else (`guides/lower-exceptions.md`, Catch).
3. A body that suspends again while unwinding, such as a `yield` inside `finally`, reaches a clause of the `RESUME_THROW` that names the tag: raise the source's runtime error there.

The `.handlers` fields are byte offsets of the listing that `program.Parse` prints.

```text
; cancels a suspended generator; the exit exception is caught around the RESUME_THROW
.code
  const.get 0
  cont.new
  resume 1 0 1 live
  unreachable                ; the body suspends before it returns
live:                        ; stack: [1 cont]
  swap
  drop                       ; stack: [cont]
  i32.const 5
  i32.const 7
  error.new
  swap                       ; stack: [exit cont]
  resume_throw 0 0
  i32.const 0
  br after
caught:                      ; stack: [exit]
  error.code
after:
.constants
0000:	func()
	i32.const 1
	suspend 0
	return
.tags
0000:	yield func(i32)
.handlers
0000:	start=26 end=29 catch=37 depth=0
```

## Async Tasks

Lower `async def f(...)` to a function that returns `any`, and start it as a task with `task.spawn` over a `CONT_NEW` of it. `tasks.md` owns the contract of every service named here. The program's top-level code is the root task, so it can `await` too, and the values it leaves are what `Run` leaves for `Pop`.

| Source | Lowering |
|---|---|
| `f(args)` with an `await` after it | a closure over `args` returning `any`: `args; closure.new body; cont.new; const.get task.spawn; call` to start it |
| `await x` | `suspend task.await` with the future on the stack; the value, or the raised error, is the result |
| `sleep(d)` | `i64.const ns; suspend task.sleep`; a duration of `0` is the source's yield |
| `task.cancel()` | `const.get task.cancel; call` |
| `spawn_thread(f, args)` | the same closure as for `f(args)` with `const.get task.submit; call` in place of `task.spawn`, for a scheduler with workers; the task sees only what the closure captured, since globals are zero in a worker and nothing at top level runs there |
| `ch.send(v)` | `suspend task.send` with the channel and the boxed value |
| `v = ch.recv()` | `suspend task.recv`; the `i1` is false when the channel is closed and empty |
| `for v in ch` | a loop of `suspend task.recv` that leaves on a false `i1` |
| `async with timeout(d):` | a closure over the body returning `any`: `captures; closure.new body; cont.new; i64.const ns; suspend task.scope`; `Timeout` is raised after the body when `d` passed first |
| `async with` task group | the same with deadline `0`; tasks the body spawns end before the block continues |

A source `finally` around an `await` or `sleep` lowers as in `guides/lower-exceptions.md`. A cancelled task raises `Cancelled` at its waits (`tasks.md` Cancellation), so a `finally` that must wait does not.

A task that ends in a loop with no wait never lets another task run. Lower a loop that can run long with a `sleep(0)` per iteration.

## Related

- `instruction-set.md` — Continuations rules
- `guides/lower-exceptions.md` — handler ranges, `Catch`, and `Finally`
- `memory-model.md` — continuation ownership and iteration under mutation
- `host-integration.md` — resuming a continuation from Go
- `tasks.md` — the async task scheduler these lowerings target
