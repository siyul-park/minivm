# Compatibility

Supported platforms, native-tier availability, and the stability of each public package, for embedders choosing what to depend on.

## Matrix

| Platform | Interpreter | Optimizer | Native |
|---|---:|---:|---:|
| Darwin / ARM64 | ✅ | ✅ | ✅ |
| Linux / ARM64 | ✅ | ✅ | ✅ |
| Windows / x86-64 | ✅ | ✅ | ✅ |
| Darwin / x86-64 | ✅ | ✅ | — |
| Linux / x86-64 | ✅ | ✅ | — |
| Other Go-supported platforms | ✅ | ✅ | — |

x86-64 native code uses only instructions every x86-64 processor has, so it needs no CPU feature check.

The minimum Go version is the version declared in `go.mod`.

## Packages

| Package | Stability | Use |
|---|---|---|
| `instr`, `types`, `program`, `interp` | stable | build, verify, and run bytecode; host integration |
| `debug`, `prof` | stable | debugger hook and profiling |
| `optimize` | experimental | `O0`–`O3` levels; `Optimizer.Add` runs a caller's `pass.Pass[*program.Program]` |
| `pass` | experimental | write program-level passes and their analyses against `pass.Manager` |
| `internal/...`, `cli`, `cmd` | none | implementation |

`types.Map` takes a key of any type: a scalar, a `string`, or a reference (`memory-model.md`, Map Storage, owns the key kinds).

An experimental package `MAY` change its API in a minor release. SSA translation and SSA passes are internal (`internal/transform`, `internal/ssa`): an external pass works on `*program.Program`. No exported signature in a public package names an `internal/` type.

## Build

Platform mechanics are build-tagged in `internal/asm` and `internal/jit`; normal builds `MUST NOT` require manual tags or cgo.

## Related

- `jit-internals.md`
- `instruction-set.md`
- `guides/add-architecture.md`
