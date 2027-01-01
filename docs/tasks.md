# Tasks

Owns the `task` package contract: the scheduler that runs continuations as tasks, for embedders that run a program under it and front-end authors that lower async code onto it.

## Scheduler

`task.New(opts...)` returns an `interp.Scheduler` (`host-integration.md` Scheduler) that runs the top-level code of `Run` as the root task of the root scope, and every task it starts. The interpreter's options, such as fuel, heap limit, and hook, apply.

```go
func New(opts ...Option) interp.Scheduler
func WithWorkers(n int) Option
```

```go
vm := interp.MustNew(prog, interp.WithScheduler(task.New()))
if err := vm.Run(ctx); err != nil { /* ... */ }
v, err := vm.Pop()

pool, _ := interp.NewPool(prog, 5, interp.WithScheduler(task.New(task.WithWorkers(4))))
```

`WithWorkers(n)` lets up to `n` submitted tasks run at once, each in an isolate on a goroutine of its own, borrowed from the `Pool` that lent the interpreter (Workers). It is off by default, and `n <= 0` is off. A `Run` whose `n` is positive on an interpreter no `Pool` lent, or on a pool with `Size()` not above `n`, returns `ErrWorkers` before the top-level code runs, since the root and the workers need `n + 1` interpreters.

The top-level code is the root task, so it can `spawn`, `await`, `sleep`, and call a `Blocking` function. It leaves up to 64 values, which `Run` pushes for `Pop`; one step of a task delivers at most 64 values, so a top level that leaves more, or a suspension whose tag carries 64 params or more, raises `interp.ErrStackOverflow` there (`host-integration.md` Guest Calls).

| Outcome | `Run` returns |
|---|---|
| the root scope fails | its first error |
| the root task returns | `nil`; the values it left are on the stack, read by `Pop` |
| the root task raises | the exception as an error; `interp.ErrorCode` reports its code |
| a release fails, in a worker too | each `*interp.ReleaseError`, beside `ctx.Err()` when `ctx` ended and the root scope's first error; it ends the `Run` and is no error of a task, so no `await` or scope delivers it, and every task stops without running `finally` bodies (`host-integration.md` Host Functions) |
| `ctx` ends | `ctx.Err()`, beside the root scope's first error if it had failed; checked before each resume, so tasks that only yield stop too; the guest stops without running `finally` bodies, as for `Interpreter.Run` |

One goroutine owns a `Run`: every task runs on it, one at a time, and a task runs until it suspends, returns, or raises. `Run` returns when every task has ended. A suspension whose tag the scheduler does not serve raises `interp.ErrUnhandledTag` at that suspension, so `finally` bodies run and an exception no handler catches ends the task.

The scheduler is found through the context of the running call, so `Spawn`, `Cancel`, and `Blocking` functions called on an interpreter without this scheduler, and inside a nested host call that does not derive its context from `Interpreter.Context`, return `interp.ErrUnhandledTag`. A task tag suspended inside a nested `Invoke` reaches that `Invoke`'s root prompt, which returns it to the host function that called `Invoke`, not to the scheduler.

## Services

Guest code reaches the scheduler through the constants and tags `task.Program` exports, or directly through the package variables.

| Name | Kind | Type | Behavior |
|---|---|---|---|
| `task.spawn` | constant | `func(cont[func() -> any]) -> any` | starts the continuation as a task of the current scope and returns its future; tasks first run in spawn order |
| `task.await` | tag | `func(any) -> any` | resumes with a done future's value, raises its error, or parks until it is done |
| `task.submit` | constant | `func(cont[func() -> any]) -> any` | starts a copy of the fresh continuation as a task of the current scope in a worker isolate and returns its future (Workers); without workers it is `interp.ErrUnhandledTag` |
| `task.cancel` | constant | `func(any) -> ()` | cancels the future's task |
| `task.sleep` | tag | `func(i64) -> ()` | parks for a duration in nanoseconds; `0` or less yields |
| `task.channel` | constant | `func(i32) -> any` | returns a channel of the given capacity; a negative capacity is `interp.ErrIndexOutOfRange`; needs no scheduler |
| `task.close` | constant | `func(any) -> ()` | closes the channel |
| `task.send` | tag | `func(any, any) -> ()` | gives the channel a value |
| `task.recv` | tag | `func(any) -> (any, i1)` | takes a value from the channel |
| `task.scope` | tag | `func(cont[func() -> any], i64) -> any` | opens a scope with the continuation as its first task and a deadline in nanoseconds; parks until the scope joins |

A future and a channel are `any` to the guest, so a program imports each service with a type it can write in `.mvm` text. `await` of a value that is not a future raises `interp.ErrTypeMismatch`.

## Futures

A future holds the outcome of one task: its return value or the error it ended with. `await` of a done future never waits. A task that ended with an error raises a new exception in each awaiter, with the same code and message; the guest payload of the original does not cross. A front end `MUST` distinguish errors by code and message.

## Scopes

`spawn`, `submit`, and `scope` refuse a continuation that does not return exactly one value with `ErrTypeMismatch`. Tasks belong to a scope; the root task starts the root scope. A task spawned by a task belongs to that task's scope, and a scope ends when its last task has ended.

The first task of a scope to end with an error other than `Cancelled` is the scope's first error, and it cancels every other task of the scope. `Run` returns the root scope's first error.

`task.scope` makes the current task the opener of a new scope. The continuation is the scope's first task, and tasks it spawns belong to the scope. The opener parks until every task of the scope has ended, then continues with the first. Cancelling the opener cancels the scope, and cancellation does not wake the opener before the join.

| Deadline | Meaning |
|---|---|
| `0` | none |
| positive | nanoseconds from the scope's opening, on the monotonic clock; when it passes the scope is cancelled |
| negative | already passed: the first task never runs |

The join resumes the opener with the first of these that applies:

| Order | Condition | Opener |
|---|---|---|
| 1 | a task failed the scope | raises that error |
| 2 | the first task returned | resumes with its value |
| 3 | the deadline passed | raises `Timeout` |
| 4 | the first task ended with an exception, `Cancelled` included | raises it |

The opener receives a new exception with the code and message of the one that ended the task, as for a future (`Futures`).

Timers fire in deadline order, and ties in creation order, so the order of events follows the deadlines. The clock decides only when they happen.

## Channels

A channel carries values between tasks in order. Its capacity is the number of values it buffers; a capacity of `0` hands each value from a sender to a receiver directly.

| Operation | Without waiting when | Otherwise |
|---|---|---|
| `send` | the channel is closed (raises `Closed`), a receiver is parked, or the buffer has room | the sender parks |
| `recv` | the buffer holds a value, a sender is parked, or the channel is closed and empty (`(null, false)`) | the receiver parks |
| `close` | always | |

A receive that empties a full buffer moves the first parked sender's value into it and makes that sender ready. `close` is idempotent: parked receivers resume with `(null, false)`, parked senders raise `Closed`, and the buffered values stay to be received, so a closed channel drains before it reports `(null, false)`.

The verifier accepts only a reference for an `any` parameter of a tag, so a scalar reaches `send` through an `any`-typed local or global.

## Blocking

`task.Blocking(typ, fn)` returns a host function that runs `fn` on its own goroutine, so blocking Go work does not stop the scheduler.

```go
func Blocking(typ *types.FunctionType, fn func(ctx context.Context, params []types.Value) ([]types.Value, error)) (*interp.HostFunction, error)
```

| Aspect | Contract |
|---|---|
| guest type | `func(typ.Params) -> cont[func() -> typ.Returns]` |
| use | `call` the function, then `resume` the continuation it returns with no clause; the task parks until `fn` returns, and the `resume` yields `typ.Returns` or raises `fn`'s error |
| program | the `resume` suspends with `task.await`, whose param needs room the program's widest tag sizes, so a program `MUST` declare or link `task.await`; a `typ` without returns in a program without a tag param raises `interp.ErrStackOverflow` at the `resume` before `fn` starts |
| types | `i1`, `i8`, `i32`, `i64`, `f32`, `f64`, `string`; any other type in `typ` is `interp.ErrTypeMismatch` at creation |
| values | the scheduler goroutine converts each parameter to an immutable Go value (a wide `i64` and a `string` included) before `fn` starts, and each result to a VM value after it returns; `fn` shares no memory with the heap |
| context | `fn`'s context ends when its task is cancelled or the `Run` ends; `fn` `MUST` return when it ends |
| error | `fn`'s error is raised in the guest with `interp.ErrorCode(err)` as its code |
| interpreter | `fn` `MUST NOT` hold the `Interpreter` or any VM value |

`Run` returns only after every `fn` has returned. Other tasks run while `fn` blocks, and a `Run` with a running `fn` is never a deadlock.

A mutable container cannot cross, since it would need a deep copy.

## Workers

`WithWorkers(n)` gives a `Run` up to `n` worker isolates. `task.submit` starts a task in one: the owner copies the continuation, and with it the closure and its captures, into the worker's heap with `Interpreter.Copy` (`memory-model.md` Copy), and the worker runs it as the root task of a scheduler of its own on a goroutine of its own. The pool lends the worker, so the program, constants, and tags are the owner's.

| Aspect | Contract |
|---|---|
| what crosses | a fresh continuation; a suspended one, a channel, or a future in a capture is `interp.ErrTypeMismatch` raised at the `submit` |
| when | at the call. A task that finds every worker busy waits in a FIFO queue as a copy within the owner's heap, so a change after the call is never seen and the result does not depend on `n` |
| waiting | `submit` never waits; the task is a member of the current scope, so scope joins, first errors, and `Run`'s end apply to it |
| isolate | each submitted task gets a fresh one: globals are their declared zero, top-level code does not run, constants are the program's. The task gets state through captures only |
| inside a worker | the worker's scheduler serves `spawn`, `await`, `sleep`, `scope`, channels of that isolate, and `Blocking`; `submit` is `interp.ErrUnhandledTag`, since a bounded pool that waits on itself starves; a step holds the params of the program's widest tag (`Interpreter.Breadth`), and at least `task.await`'s, so any other tag raises `interp.ErrUnhandledTag` at its suspension, whatever its params |
| result | the value is copied back into the owner's heap when the task ends; a value that cannot be copied fails the future with `interp.ErrTypeMismatch` |
| error | an exception the worker's task does not catch fails the future as any task's does: awaiters get the same code and message, and the scope's first error cancels its other tasks |
| cancellation | cancelling a submitted task, its scope, or a scope whose deadline passes, signals its worker, whose scheduler cancels its root scope once: the worker's tasks raise `Cancelled` at their next wait and their `finally` bodies run, as in any scope; a task still queued never starts and fails as cancelled. The join waits for the worker to finish |
| context | the `ctx` of `Run` reaches the workers: it aborts them without running `finally` bodies, and `Run` returns after every worker goroutine, with its `Blocking` functions, has returned |
| deadlock | a running submitted task counts like a running `Blocking` function: it suppresses detection |
| host functions | a host function a worker task calls runs on the worker's goroutine and `MUST` be safe for concurrent use, as for a `Pool` |
| pool | a `Run` with workers `MUST` find `n + 1` interpreters of its pool for itself: run one `Run` with workers per pool at a time, or give the pool `n + 1` for every `Run` that is in progress at once. Roots that hold all the interpreters can each wait in `Get` for a worker the other holds, and neither returns before its context ends |

Channels and futures belong to one isolate. A value one holds cannot be sent or captured across.

## Cancellation

Cancelling a task marks it cancelled. Cancellation is level-triggered: a cancelled task, or a task of a cancelled scope, raises `Cancelled` at every operation that would make it wait, and never again parks. An operation that completes without waiting completes even when cancelled.

| Operation | Waits when |
|---|---|
| `await` | the future is not done |
| `sleep` | always, a duration of `0` included |
| `scope` | always |
| `send` | the channel is open, no receiver is parked, and the buffer is full |
| `recv` | the buffer is empty, no sender is parked, and the channel is open |

`spawn`, `submit`, `cancel`, `channel`, and `close` never wait. `spawn` into a cancelled scope returns a future that has failed with `Cancelled` and starts nothing. A cancelled task that is already parked is woken at once with `Cancelled`; one that is ready or running raises at its next wait; one running in a worker is signaled, and the worker's scheduler cancels its own scope (Workers). `Cancelled` is not a failure: it is never a scope's first error.

A `finally` body therefore runs to its end as long as it does not wait on unfinished work: starting, cancelling, and awaiting finished work complete.

## Deadlock

When no task is ready, no timer is pending, and no `Blocking` function is running while the root scope has live tasks, they wait on each other. `Run` records `ErrDeadlock` as the root scope's first error and cancels the scope, so each waiting task raises `Cancelled` and runs its `finally` bodies.

Any pending timer suppresses detection until it fires, a scope deadline included: a deadlock inside a scope with a one-hour deadline is found when the deadline passes. A running `Blocking` function suppresses it until the function returns. A second deadlock after the cancellation, which means a task waits again in a `finally` body, stops `Run` with `ErrDeadlock` without running the remaining `finally` bodies.

## Errors

| Code | Constant | Message | Raised |
|---|---|---|---|
| `1` | `Cancelled` | `task cancelled` | by a wait of a cancelled task |
| `2` | `Timeout` | `task timeout` | at the opener of a scope whose deadline passed before its first task returned |
| `3` | `Closed` | `channel closed` | by a send on a closed channel, or to a sender parked on a channel that closes |

Guest code filters on `error.code`; Go code on `interp.ErrorCode(err)`. Codes `1` to `3` belong to this package.

## Linking

`task.Program()` returns a program with no code that exports the services above. `program.Link(task.Program(), app)` resolves the imports of `app` (`linking.md`); the result runs under `task.New()` exactly as a program that uses the package variables directly.

## Ownership

| State | Owner |
|---|---|
| ready queue, timers, scopes, tasks | the goroutine that runs `Run` |
| a task's continuation | the task, released when it ends |
| a task's future | the task until it ends, then its holders |
| a parked task's reference to a future or channel | the scheduler, released when the task wakes |
| a Blocking function's goroutine | the scheduler: joined before `Run` returns |
| a worker, its goroutine, and the tasks in it | the owner's scheduler: the goroutine is joined and the interpreter returned to the pool before `Run` returns |
| a queued task's continuation | the owner's heap, released when a worker takes it or the task is cancelled |
| a parked sender's value | the scheduler, released when a receiver takes it, the sender is cancelled, or the channel closes |

The scheduler owns every reference above, and `Refs` of a future or channel does not report them; the collector counts them as external roots (`memory-model.md`). A hard abort, when `ctx` ends, a release fails, or a second deadlock stops `Run`, releases none of them: `Reset`, or `Pool.Put`, which resets, reclaims them with the heap; until then a later `Run` is `ErrInterpreterBusy` (`host-integration.md` Scheduler).

## Related

- `host-integration.md` — `Resume`, `Throw`, and ownership across the host boundary
- `guides/lower-continuations.md` — lowering async code onto continuations
- `architecture.md` — package ownership
- `linking.md` — resolving the imports of a program
- `memory-model.md` — references the scheduler owns
