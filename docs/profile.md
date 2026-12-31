# Profile

Owns execution sampling and metrics, for embedders who profile a VM. `jit-internals.md` owns the native tier.

## Sampling

`Run` samples at every tick: every `interp.WithTick` units (`128` by default); `jit-internals.md`, Ticks, covers native code. Each sample records function, bytecode IP, and opcode; the tick also runs fuel and hooks. The context is polled whenever the budget is refilled and after host code.

Lower ticks increase both density and cost. The debugger and REPL `.profile` sample every instruction (`debugging.md`, Precision).

## API

```go
p := prof.New()
vm, err := interp.New(prog, interp.WithProfiler(p))
if err != nil { return err }
if err := vm.Run(ctx); err != nil { return err }
if err := vm.Close(); err != nil { return err }
metrics := p.Metrics()
samples := p.Snapshot()
```

`WithProfiler` attaches a profiler to an interpreter or pool. `Metrics` flattens the aggregate into named metrics for export. `Snapshot` copies it as a `Collector`, whose `Total`, `Functions`, `IPs`, `IP` and `Opcode` read the samples directly; REPL `.profile` ranks from those. `Interpreter.Flush` publishes samples without closing; pool members flush on return/close.

## Metrics

Metrics include execution samples, opcode, function, and IP sample counts, custom metrics, and GC activity; `prof` defines the names.

An interpreter with the JIT on and `WithProfiler` also reports native execution: `vm_jit_compiles_total{outcome=ok|unsupported|failed}`, `vm_jit_entries_total`, and `vm_jit_exits_total{kind}` (kinds: `jit-internals.md`, Exits).

## Related

- `jit-internals.md`
- `debugging.md`
- `guides/repl.md`
