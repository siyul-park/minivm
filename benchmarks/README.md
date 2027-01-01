# VM Benchmarks

Owns the benchmark fixture contract, registry, runtime matrix, and measurement commands for contributors adding or reviewing benchmark workloads.

## Fixtures

Each workload uses one flat, lower-kebab-case stem under `benchmarks/fixtures/`. Runtime source stays in its native language; Go registers the executable contract in `init()`, and the registry supplies source, expected result, native implementation, and Wazero metadata to the runners.

| Artifact | Purpose |
|---|---|
| `.mvm` | canonical minivm program text |
| `.go` | Native Go implementation and registry entry; also the Yaegi input |
| `.tengo` | Tengo fixture |
| `.lua` | GopherLua fixture |
| `.js` | Goja fixture |
| `.py` | gpython and CPython fixture |

`async-gather.mvm` and `channel-pingpong.mvm` import the `task` library (`../docs/tasks.md`); the runner links them with `task.Program()` and runs them under `task.New()` (`interp.WithScheduler`), their top level being the root task. `async-gather` spawns 64 tasks that each compute and `sleep(0)` eight times, then awaits them in order; `channel-pingpong` exchanges a counter 512 times between two tasks over two capacity-0 channels. Native Go and Yaegi use goroutines, `sync.WaitGroup`, and channels; a goroutine runs a named function, since Yaegi corrupts closures that goroutines started in a loop share. `async-gather` has a round-robin generator scheduler in JavaScript, Lua, and Python; `channel-pingpong` has no script-runtime fixture, since those runtimes have no channels to compare.

`parallel-fanout.mvm` also imports `task`: its root `task.submit`s eight closures over a seed `k`, each of which runs `acc = (acc*31 + i + k) % 65521` 32768 times, and awaits them in order. The runner gives the interpreter a pool of five with four workers (`task.WithWorkers(4)`), so the jobs run in parallel isolates, whatever the core count. Native Go runs the jobs on goroutines with a `sync.WaitGroup`; the JavaScript, Lua, Python, and Tengo fixtures compute the same jobs one after another, the single-threaded baseline.

`naive-checksum.mvm` is written the way an unoptimizing frontend emits code (a constant-false debug branch, a self-copied local, identity operands, a commuted duplicate product, a global stored then reloaded), so the `optimized` mode has work to remove; the other runtimes compute the same checksum plainly.

`checked-sum.mvm` checks every i64 addition for overflow (`i64.add_ovf_s; br_if`), as a frontend with checked arithmetic emits it, so `optimized` against `register` shows whether the bytecode optimizer keeps such a loop as cheap as its input.

`any-add-split.mvm` and `any-add-dup.mvm` run the same loop of checked `i64.add_ovf_s` over two `any` operands, as a frontend with dynamically typed values emits it. The split form tests and casts each operand with `ref.test`, `br_if`, and `ref.cast`; the dup form keeps each operand on the stack across its test (`dup; ref.test; i32.eqz; br_if; ref.cast`), as emission writes it. They have no script-runtime fixtures, since `any` and the cast opcodes are minivm's own.

`map-tuple.mvm` keys a map by the pair `(x, y)`, as Go keys one by a struct and Python by a tuple: each store and lookup makes a struct and turns it into a value reference with `ref.to_value`. Half of the lookups miss. It has only a Python script-runtime fixture, since JavaScript, Lua, and Tengo maps do not compare such a key by content.

Five kernels are shortened programs after published suites; each result is checked against its Go fixture.

| Kernel | Origin | Exercises |
|---|---|---|
| `fasta` | Computer Language Benchmarks Game, fasta | appends to a growing array |
| `json-parse` | Are We Fast Yet, Json | branches on characters; hashes the document instead of building it |
| `md5` | RFC 1321, the block function | one large function; `md5.mvm` unrolls the 64 steps, the other runtimes loop over them |
| `ray-trace` | Octane, RayTrace | short-lived vector structs |
| `richards` | Richards' operating system simulation; Octane and Are We Fast Yet | linked structs and dispatch on a field |

`richards` has no script-runtime fixture, `json-parse` and `md5` have only JavaScript and Python ones: the other ports are long, and Lua has no integer bit operators.

## Registry

`benchmarks/registry` is the only benchmark execution index. `registry.All()` returns benchmarks in name order with all registered runtime sources attached. Benchmark runners and report generation do not inspect the fixture directory directly.

Each Go fixture registers its implementation directly:

```go
func init() {
	run := func() int32 { return iterativeFib(30) }
	registry.Register(registry.Spec{
		Name:   "iterative-fib",
		Result: func() types.Value { return types.I32(run()) },
		Native: registry.Native{I32: run},
	})
}
```

Yaegi supplies the compiled `registry.Register` and dependency symbols, evaluates the same Go fixture source, captures the registered function, and benchmarks it. No AST rewriting or `Run...` adapter is used.

## Runtimes

The corpus contains 47 workloads.

| Runtime | Coverage | Notes |
|---|---:|---|
| Register | 47 | minivm interpreter with JIT disabled |
| Optimized | 47 | minivm interpreter with JIT disabled, after the O3 bytecode optimizer (`optimize.New(optimize.O3)`) runs on a separately parsed program |
| JIT | 47 | minivm default execution |
| Native Go | 47 | direct compiled Go implementation |
| Wazero | 7 | exact WebAssembly implementations |
| Tengo | 34 | string-keyed maps only; `map-ops`, `map-churn`, `map-iter`, `map-tuple`, `coroutine-gen`, `coroutine-pingpong`, `async-gather`, `channel-pingpong`, `any-add-split`, `any-add-dup`, `json-parse`, `md5`, and `richards` have no Tengo fixture |
| GopherLua | 35 | I32 workloads; exact I64 values are outside Lua's numeric model |
| Goja | 42 | I32 plus BigInt-based I64 fixtures |
| gpython | 43 | Python fixture; four cases are intentionally unmeasured |
| CPython | 43 | same Python fixture through the `python3` on `PATH`; one case is intentionally unmeasured |
| Yaegi | 47 | Go fixture; five cases are intentionally unmeasured |

A runtime cell is `—` when no meaningful implementation exists, the benchmark is intentionally inapplicable, or the host lacks the runtime (CPython needs `python3` on `PATH`). Yaegi skips `typed-array-sum` because its generic typed-array program is outside Yaegi's supported syntax, `recursive-fib-35` because the interpreted workload is impractical, `coroutine-gen` and `coroutine-pingpong` because Yaegi's standard library has no `iter` package, and `richards` because Yaegi panics on its linked task and packet structs. gpython skips `map-ops`, `map-churn`, `map-iter`, and `map-tuple` because its dicts accept only string keys. CPython skips `host-call` because it runs out of process and cannot call a Go function.

## Measurement

`make benchmark` measures every runtime and regenerates the result document. Only measurement time changes by level.

`make benchmark-diff base=<ref>` compares the `register`, `optimized`, and `jit` modes against `base` in alternating rounds, with `benchstat`. CI runs it at `quick` on each branch against its merge base with `main`, and writes the table to the job summary. It reports and does not fail.

| Level | Target |
|---|---:|
| `quick` | 100 ms |
| `standard` | 300 ms |
| `deep` | 1 s |

`host-call` binds its Go function `mix` (`Spec.Host`) outside the timed loop: minivm wires it through `Interpreter.Marshal`, `Alloc`, and `SetGlobal` (the codec default path) into global 0, again after each `Reset`, which reseeds globals; every other in-process runtime uses its native function binding, and Yaegi calls `mix` as Go source.

Fixture loading, compilation, module construction, function lookup, and correctness checks stay outside the timed loop where the runtime permits it. CPython measures the repeated workload inside `perf_counter()` so process startup is excluded.

## Maintenance

Use one shared workload stem and one Go registry entry. Add every runtime fixture that can express the same deterministic algorithm and input without changing its computation. Keep expected-result calculation owned by the Go registration.

CI commits the regenerated table to the pull request branch (`../docs/benchmarks.md`, Reading), so it lands with the squash merge. Do not commit a table measured locally.

## Ownership

- `benchmarks/registry` owns benchmark metadata and source attachment.
- `benchmarks/fixtures` owns workload source and native implementations.
- `benchmarks/cmd/benchreport` owns conversion of benchmark output into `docs/benchmarks.md`.

## Related

- `../docs/benchmarks.md` — current benchmark results
- `../docs/testing.md` — test structure and validation
- `../docs/coding-patterns.md` — Go design and naming rules
