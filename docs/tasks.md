# Tasks

Owns the `task` package contract: the runtime that schedules continuations as tasks, for embedders that run a program under it and front-end authors that lower async code onto it.

## Runtime

`task.New(pool)` returns a `Runtime` that runs each `Run` on one `Interpreter` borrowed from `pool`. The program's own options, such as fuel, heap limit, and hook, apply; the interpreter returns to the pool, reset, when `Run` returns.

```go
func New(p *interp.Pool) *Runtime
func (r *Runtime) Run(ctx context.Context) (types.Value, error)
```

`Run` executes the program's top-level code as ordinary synchronous initialization. The top-level code `MUST` leave one `cont[func() -> any]` on the stack; that continuation is the root task. A top level that leaves anything else is `interp.ErrTypeMismatch`.

| Outcome | `Run` returns |
|---|---|
| the root task returns | its value, detached as `Interpreter.Pop` detaches |
| the root task raises | the exception as an error; `interp.ErrorCode` reports its code |
| `ctx` ends | `ctx.Err()`; the guest stops without running `finally` bodies, as for `Interpreter.Run` |

One goroutine owns a `Run`: every task runs on it, one at a time, and a task runs until it suspends, returns, or raises. A suspension whose tag the scheduler does not serve raises `interp.ErrUnhandledTag` at that suspension, so `finally` bodies run and an exception no handler catches ends the task.

## Related

- `host-integration.md` — `Resume`, `Throw`, and ownership across the host boundary
- `guides/lower-continuations.md` — lowering async code onto continuations
- `architecture.md` — package ownership
