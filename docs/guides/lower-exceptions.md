# Lower Exceptions

Lowers source-language exception constructs (`try`/`except`, `finally`) onto minivm opcodes, for front-end authors.

`instruction-set.md` owns the semantics this guide relies on: Structured Errors for handler ranges, search, and catch values. `guides/lower-continuations.md` lowers generators and cancellation, which build on the `finally` lowering here.

## Catch

Lower a typed `except` clause to a filter at the handler's `Catch`:

```text
catch:                       ; stack: exc
  dup
  ref.test <error type>
  br_if is_error
  <match a non-Error value, or>  throw   ; rethrow
is_error:
  dup
  error.code
  i32.const K
  i32.eq
  br_if matched
  throw                      ; rethrow: keeps the frames of the first raise
matched:
  <clause body>
```

Test the kind before `error.code`: a thrown value need not be an `Error`.

## Finally

Emit the `finally` body twice: on the normal exit path, and in a catch-all handler that runs it and rethrows.

```text
start:
  <try body>
end:
  <finally body>
  br after
catch:                       ; stack: exc
  <finally body>
  throw
after:
```

A `return` or `break` that leaves the `try` body emits the `finally` body before its jump, outside `[start, end)`: end the protected range before that copy and start a new range after it, or jump to a cleanup block placed outside the range. A copy inside the range would run again in `catch` if it threw.

## Related

- `instruction-set.md` — Structured Errors rules
- `guides/lower-continuations.md` — generators, iteration, and cancellation through `RESUME_THROW`
- `jit-internals.md` — how protected ranges reach native code
