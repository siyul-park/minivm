# REPL

Uses the interactive assembly REPL to write, run, and debug bytecode, for people trying programs by hand. `debugging.md` owns the debugger API and `instruction-set.md` the opcodes.

## Running

```bash
./dist/minivm
./dist/minivm run <file>
```

`run` accepts the `.show`/`.save` text format: a `.code` section with optional `NNNN:\t` byte offsets, then sections such as `.constants` and `.types`. Exit status: `0` success, `1` file/parse/verification/runtime error. Diagnostics use stderr.

## Input

The REPL `MUST` accept one instruction per line; the accumulated program runs and prints the current stack.

```text
> i32.const 42
42
> i32.const 8
42 8
> i32.add
50
```

## Commands

| Command | Effect |
|---|---|
| `.const` | function-constant block; blank line ends it |
| `.type` | type-descriptor block; blank line ends it |
| `.show` | disassemble accumulated program |
| `.profile` | re-execute with profiling |
| `.load <file>` | replace REPL state from file |
| `.save <file>` | write `Program.String()` format |
| `.reset` | clear instructions, constants, types, breakpoints |
| `.help` | help |
| `.quit` / `.exit` | exit |

`.load` `MUST` replace state; merging would renumber embedded constant/type indexes. `.save` `MUST` write every section of the program `.load` read.

## Debugging

`.debug` installs a `debug.New` through `interp.WithHook(dbg.Hook)` with `interp.WithTick(1)`, so stops keep bytecode boundaries. Breakpoints persist across debug sessions until `.reset`.

### Breakpoints

```text
> .break 5
> .break 1:10
> .breaks
> .clear 1
> .enable 1
> .disable 1
```

Offsets are byte offsets. Function `0` is top-level.

### Debug Session

`.debug` `MUST` start in step mode and stop before the first instruction, regardless of breakpoints.

```text
> .break 5
> .debug
stopped at func=0 ip=0000 (i32.const)
debug> continue
breakpoint 1 at func=0 ip=0005 (i32.const)
debug> stack
42
debug> continue
42 8
```

| Command | Shorthand | Effect |
|---|---|---|
| `step` | `s` | one instruction, enter calls |
| `next` | `n` | one instruction, step over calls |
| `finish` | `f` | run to current-frame return |
| `continue` | `c` | run to next breakpoint or program end |
| `stack` | | operand stack |
| `locals` | | current locals |
| `globals` | | globals |
| `frames` | | call stack |
| `breaks` | | breakpoints |
| `break <spec>` | `b` | add breakpoint |
| `clear <id>` | | remove breakpoint |
| `quit` / `q` | | exit debug session |

Stops occur before the displayed instruction; the displayed IP is the next byte offset. `frames` marks the innermost frame with `>`.

## Branches

Interactive input accepts relative or absolute targets:

```text
br 10
br @0x0010
```

`.show` prints byte offsets and labels. `instr.ParseAt` encodes an `@` target relative to the end of the instruction, the inverse of `instr.Targets`, so a target must lie within the signed 16-bit branch range.

Whole-program text (`.load`, `run`, `.code`) accepts labels. Lines ahead of the first section header are the `.code` section:

```text
loop:
nop
br_if done
br loop
done:
return
```

`br_table` uses `count, cases, default`; numeric and symbolic targets `MAY` be mixed.

`.show`/`.save` `MUST` emit `L%04d:` labels for instruction-boundary targets. The result `MUST` round-trip through `.load`. Interactive `>` input `MUST NOT` accept labels because forward references require the complete input.

## Comments

Whole-program text (`.load`, `run`, `program.Parse`) accepts line comments: a `;` outside a double-quoted string and outside `{}` starts a comment that runs to the end of the line. A comment `MAY` follow any line — section header, instruction, label, constant, `name`, `position` — or stand on its own line; `program.Parse` ignores it. The `;` separating struct type fields and a `;` inside a string literal stay. `.show`/`.save` write no comments.

```text
.code
loop:                 ; block b1
local.get 0x00        ; x
br_if loop
.constants
0000:	func() i32    ; main.fib
	name "fib"        ; source name
0001:	string "a;b"  ; ";" inside the string stays
```

## Related

- `debugging.md`
- `instruction-set.md`
- `profile.md`
