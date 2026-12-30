# Instruction Set

Opcode reference for minivm bytecode.

## Source of Truth

| Concern | File |
|---|---|
| opcode byte values | `instr/opcode.go` |
| mnemonic, operand widths, operand spaces, fixed stack effects, machine effects | `instr/type.go` |
| dynamic verification rules | `program/verify.go` |
| runtime semantics | `interp/stack_ops.go` |
| ARM64 encoding | `internal/asm/arm64/` |
| ARM64 native lowering | `internal/jit/arm64/` |
| platform support | `docs/compatibility.md` |

## Core Rules

The following rules `MUST` hold for every opcode:

- opcodes are one byte;
- operands are fixed-width or length-prefixed;
- operands are little-endian unless specified otherwise;
- stack operands pop right-to-left;
- boolean results use `i1`;
- `i1`/`i8`/`i32` share one computational representation;
- ref-exposing instructions retain refs; ref-overwriting instructions release replaced refs.

## Native Status

Stack execution defines semantics. `internal/jit/arm64` lowers a subset when the JIT compiles a function. Every other operation becomes an `ExitBridge`: Go runs its stack handler and native code resumes, except for the operations whose note says they deoptimize or fall back (the rest of the call runs in stack code). A bridged operation whose handler traps deoptimizes, and stack code runs it again to report the trap; one with a host-view operand deoptimizes before Go runs it; `jit-internals.md` owns the bridge rules. `RETURN_CALL` deoptimizes directly, except a tail call to a function that can share the unit's frame (the unit's own function, or a member of its tail-call group: `jit-internals.md`), which loops. `RESUME` and `SUSPEND` run natively, are served on a stand-in frame, or fall back as `jit-internals.md` Limits states.

| Status | Meaning |
|---|---|
| ✅ | `internal/jit/arm64` lowers this opcode to native code |
| ◐ | `internal/jit/arm64` lowers this opcode only for a subset of its cases; the rest bridge or deoptimize |
| ⬜ | no ARM64 lowering; the note says whether it bridges and resumes native code, deoptimizes, falls back, or makes the translator decline the whole unit |
| 🔲 | backend unavailable (no encoder for that architecture) |

AMD64 has no encoder (`internal/asm/`), so every opcode is 🔲 there regardless of ARM64 status.

ARM64 branches `MUST` be range-checked before encoding. A conditional branch outside signed imm19 range `MUST` be relaxed to an inverted conditional skip plus an imm26 branch when reachable.

## Operand Widths

Declared in `instr/type.go`. `{}` has no operands; `{n}` has one fixed-width operand; `{-n, n}` is a count byte followed by `count × n`-byte operands. Branch offsets are signed 16-bit offsets from the end of the branch instruction:

```text
target = instruction_start + instruction_width + operand
```

## Operand Spaces

`Type.Spaces` parallels `Widths`: `Spaces[g]` is the index space of every operand of width group `g`. A missing or zero entry indexes nothing. A count byte and a branch offset are never in a space. `Instruction.Spaces` yields each indexed operand's operand index and space.

| Space | Indexes | Opcodes |
|---|---|---|
| `SpaceConst` | constants | `const.get` |
| `SpaceGlobal` | globals | `global.get`, `global.set`, `global.tee` |
| `SpaceType` | types | `ref.test`, `ref.cast`, `array.new`, `array.new_default`, `struct.new`, `struct.new_default`, `map.new`, `map.new_default` |
| `SpaceTag` | tags | `suspend`, `array.iter`, `map.iter`, `string.iter`, and the tag group of `resume` and `resume_throw` |
| `SpaceLocal` | frame locals | `local.get`, `local.set`, `local.tee` |
| `SpaceUpval` | closure captures | `upval.get`, `upval.set` |

`verification.md` bounds-checks indexed operands and `pass-system.md` renumbers constant and type operands from this table.

## Operand Kinds

`i1`, `i8`, and `i32` share one computational class. An opcode accepting `i32` `MAY` accept `i1`/`i8` when the verifier proves compatibility.

Comparisons, `eqz`, and ref tests `MUST` produce `i1`. `i32.and/or/xor` `MUST` produce the kind both operands share when they share one (`i1`, `i8` or `i32`), and `i32` when their kinds differ, whichever operand comes first; other integer arithmetic `MUST` widen to `i32`.

## Machine Effects

`instr.Type` states what an opcode touches outside the operand stack, as two `Effect` sets that every opcode declares: `Reads` and `Writes`.

| Effect | Meaning |
|---|---|
| `Local` | the running frame's local slots |
| `Global` | the module's globals |
| `Upval` | the running closure's captured upvalues |
| `Heap` | the contents of a heap container |
| `Frame` | the call frame chain: the opcode enters a function or continuation named on the operand stack |
| `Branch` | the instruction pointer, moved other than by falling through |

Query them with `op.Reads(effect)` and `op.Writes(effect)`. Rules:

- allocating a container writes `Heap`; overwriting the contents of one both reads and writes it, which is where a replaced reference is released;
- `call`, `return_call`, `resume`, and `resume_throw` write `Frame`: each enters a function, a continuation's for the last two, and takes every operand it pops;
- `op.IsPure()` is derived, not declared: an opcode that reads nothing, writes nothing, and pushes at least one value computes from its operands alone, so a consumer `MAY` number, fold, or reorder it.
- `op.Traps()` is declared: integer `div` and `rem`, and float `div`, `rem`, and `mod`, trap on a zero divisor of either sign (a NaN divisor is no zero), `ref.cast` on a value its type does not admit, and `resume` and `resume_throw` on a consumed, running, or mistyped continuation. A trapping opcode can still be pure, so a consumer `MAY` number equal occurrences, but it `MUST NOT` remove one whose result is unused or hoist one the program might not run.

New opcodes `MUST` declare effects beside stack effects in `instr/type.go`; consumers `MUST` query `instr` rather than re-derive effects.

## Opcode Reference

One opcode per row, in opcode-value order.

| Family | Opcode | Mnemonic | ARM64 | AMD64 | Notes |
|---|---|---|---:|---:|---|
| Stack | `NOP` | `nop` | ✅ | 🔲 | lowered on ARM64 |
| Stack | `UNREACHABLE` | `unreachable` | ⬜ | 🔲 | deoptimizes on ARM64: a control transfer |
| Stack | `DROP` | `drop` | ✅ | 🔲 | lowered on ARM64 |
| Stack | `DUP` | `dup` | ✅ | 🔲 | lowered on ARM64 |
| Stack | `SWAP` | `swap` | ✅ | 🔲 | lowered on ARM64 |
| Control | `BR` | `br` | ✅ | 🔲 | lowered on ARM64 |
| Control | `BR_IF` | `br_if` | ✅ | 🔲 | lowered on ARM64 |
| Control | `BR_TABLE` | `br_table` | ✅ | 🔲 | lowered on ARM64 |
| Stack | `SELECT` | `select` | ✅ | 🔲 | lowered on ARM64 |
| Control | `CALL` | `call` | ◐ | 🔲 | ARM64 lowers a call to a constant target, to a closure the unit itself built with `CLOSURE_NEW` over a constant function, or to the one function or closure recorded at a dynamic site's feedback, with up to two register-convention arguments/results of any kind (i64 included); a dynamic call at a site with no recorded callee deoptimizes at the call, which records it, and one at a site that saw callees of one function type always takes `ExitCall` and resumes native code; a dynamic call at a site that saw callees of differing types, a direct call of a function with captures, a callee frame beyond the reachable offset range, or an i64 result from a callee with no register convention makes translation or lowering reject the whole unit |
| Control | `RETURN` | `return` | ✅ | 🔲 | lowered on ARM64 |
| Control | `RETURN_CALL` | `return_call` | ◐ | 🔲 | a tail call of a constant plain function that can share the unit's frame (`jit-internals.md` tail-call group), with every argument on the stack and no `i64` slot, becomes a loop: the arguments replace the parameters, every other local is zeroed, each store releases what it overwrites, and the back edge spends budget; every other tail call deoptimizes directly on ARM64 |
| Continuations | `CONT_NEW` | `cont.new` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Continuations | `SUSPEND` | `suspend` | ◐ | 🔲 | ARM64 switches to a native `RESUME` that takes its tag; any other suspension falls back (`jit-internals.md`, Limits) |
| Continuations | `RESUME` | `resume` | ◐ | 🔲 | ARM64 steps a map or array walker and starts or rewinds a plain function's body natively; any other `RESUME` of a known continuation type is served, one of no known type falls back (`jit-internals.md`, Limits) |
| Continuations | `RESUME_THROW` | `resume_throw` | ⬜ | 🔲 | served on ARM64 for a continuation of a known type; a handle of no known type falls back (`jit-internals.md`, Limits) |
| Variables | `GLOBAL_GET` | `global.get` | ✅ | 🔲 | lowered on ARM64 |
| Variables | `GLOBAL_SET` | `global.set` | ✅ | 🔲 | lowered on ARM64 |
| Variables | `GLOBAL_TEE` | `global.tee` | ✅ | 🔲 | lowered on ARM64 |
| Variables | `LOCAL_GET` | `local.get` | ✅ | 🔲 | lowered on ARM64 |
| Variables | `LOCAL_SET` | `local.set` | ✅ | 🔲 | lowered on ARM64 |
| Variables | `LOCAL_TEE` | `local.tee` | ✅ | 🔲 | lowered on ARM64 |
| Variables | `CONST_GET` | `const.get` | ✅ | 🔲 | lowered on ARM64 |
| Variables | `UPVAL_GET` | `upval.get` | ✅ | 🔲 | lowered on ARM64 |
| Variables | `UPVAL_SET` | `upval.set` | ✅ | 🔲 | lowered on ARM64 |
| References | `REF_NULL` | `ref.null` | ✅ | 🔲 | lowered on ARM64 |
| References | `REF_TEST` | `ref.test` | ◐ | 🔲 | pushes an `i1` that is true exactly when `REF_CAST` of the same type would not trap: a struct that extends the type tests true, and a scalar word tests true for its own scalar type and for `any` only; lowered on ARM64 for scalar types, inline or a heap cell, and for struct, array, map, function, string and error types by itab and declared type (`jit-internals.md`, Cast inline); any other object is served |
| References | `REF_CAST` | `ref.cast` | ◐ | 🔲 | lowered on ARM64 for scalar types, inline or a heap cell, a miss deoptimizes to the trap; a cast to a scalar type yields the value, so a cell is unboxed and released and its identity is not carried past the cast, except that a wide i64 stays a cell; a cast to any other type leaves the operand as it was; a cast of an operand that already has a scalar kind is served; a cast to a reference type is inline as `REF_TEST` is |
| References | `REF_IS_NULL` | `ref.is_null` | ✅ | 🔲 | |
| References | `REF_EQ` | `ref.eq` | ✅ | 🔲 | two `i64` cells compare by value, any other words by identity; lowered on ARM64 |
| References | `REF_NE` | `ref.ne` | ✅ | 🔲 | two `i64` cells compare by value, any other words by identity; lowered on ARM64 |
| Integers | `I32_CONST` | `i32.const` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_ADD` | `i32.add` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_SUB` | `i32.sub` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_MUL` | `i32.mul` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_DIV_S` | `i32.div_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_DIV_U` | `i32.div_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_REM_S` | `i32.rem_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_REM_U` | `i32.rem_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_SHL` | `i32.shl` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_SHR_S` | `i32.shr_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_SHR_U` | `i32.shr_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_ADD_OVF_S` | `i32.add_ovf_s` | ✅ | 🔲 | pushes the wrapped result, then an `i1` set when the exact signed result overflows; lowered on ARM64 |
| Integers | `I32_ADD_OVF_U` | `i32.add_ovf_u` | ✅ | 🔲 | pushes the wrapped result, then an `i1` set when the exact unsigned result overflows; lowered on ARM64 |
| Integers | `I32_SUB_OVF_S` | `i32.sub_ovf_s` | ✅ | 🔲 | pushes the wrapped result, then an `i1` set when the exact signed result overflows; lowered on ARM64 |
| Integers | `I32_SUB_OVF_U` | `i32.sub_ovf_u` | ✅ | 🔲 | pushes the wrapped result, then an `i1` set when the exact unsigned result overflows; lowered on ARM64 |
| Integers | `I32_MUL_OVF_S` | `i32.mul_ovf_s` | ✅ | 🔲 | pushes the wrapped result, then an `i1` set when the exact signed result overflows; lowered on ARM64 |
| Integers | `I32_MUL_OVF_U` | `i32.mul_ovf_u` | ✅ | 🔲 | pushes the wrapped result, then an `i1` set when the exact unsigned result overflows; lowered on ARM64 |
| Integers | `I32_XOR` | `i32.xor` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_AND` | `i32.and` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_OR` | `i32.or` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_CLZ` | `i32.clz` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_CTZ` | `i32.ctz` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_POPCNT` | `i32.popcnt` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_ROTL` | `i32.rotl` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_ROTR` | `i32.rotr` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_EXTEND8_S` | `i32.extend8_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_EXTEND16_S` | `i32.extend16_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_EQZ` | `i32.eqz` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_EQ` | `i32.eq` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_NE` | `i32.ne` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_LT_S` | `i32.lt_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_LT_U` | `i32.lt_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_GT_S` | `i32.gt_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_GT_U` | `i32.gt_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_LE_S` | `i32.le_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_LE_U` | `i32.le_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_GE_S` | `i32.ge_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_GE_U` | `i32.ge_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_TO_I64_S` | `i32.to_i64_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_TO_I64_U` | `i32.to_i64_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_TO_F32_U` | `i32.to_f32_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_TO_F32_S` | `i32.to_f32_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_TO_F64_U` | `i32.to_f64_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_TO_F64_S` | `i32.to_f64_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I32_REINTERPRET_F32` | `i32.reinterpret_f32` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_CONST` | `i64.const` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_ADD` | `i64.add` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_SUB` | `i64.sub` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_MUL` | `i64.mul` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_DIV_S` | `i64.div_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_DIV_U` | `i64.div_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_REM_S` | `i64.rem_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_REM_U` | `i64.rem_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_SHL` | `i64.shl` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_SHR_S` | `i64.shr_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_SHR_U` | `i64.shr_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_ADD_OVF_S` | `i64.add_ovf_s` | ✅ | 🔲 | pushes the wrapped result, then an `i1` set when the exact signed result overflows; lowered on ARM64 |
| Integers | `I64_ADD_OVF_U` | `i64.add_ovf_u` | ✅ | 🔲 | pushes the wrapped result, then an `i1` set when the exact unsigned result overflows; lowered on ARM64 |
| Integers | `I64_SUB_OVF_S` | `i64.sub_ovf_s` | ✅ | 🔲 | pushes the wrapped result, then an `i1` set when the exact signed result overflows; lowered on ARM64 |
| Integers | `I64_SUB_OVF_U` | `i64.sub_ovf_u` | ✅ | 🔲 | pushes the wrapped result, then an `i1` set when the exact unsigned result overflows; lowered on ARM64 |
| Integers | `I64_MUL_OVF_S` | `i64.mul_ovf_s` | ✅ | 🔲 | pushes the wrapped result, then an `i1` set when the exact signed result overflows; lowered on ARM64 |
| Integers | `I64_MUL_OVF_U` | `i64.mul_ovf_u` | ✅ | 🔲 | pushes the wrapped result, then an `i1` set when the exact unsigned result overflows; lowered on ARM64 |
| Integers | `I64_XOR` | `i64.xor` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_AND` | `i64.and` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_OR` | `i64.or` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_CLZ` | `i64.clz` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_CTZ` | `i64.ctz` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_POPCNT` | `i64.popcnt` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_ROTL` | `i64.rotl` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_ROTR` | `i64.rotr` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_EXTEND8_S` | `i64.extend8_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_EXTEND16_S` | `i64.extend16_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_EXTEND32_S` | `i64.extend32_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_EQZ` | `i64.eqz` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_EQ` | `i64.eq` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_NE` | `i64.ne` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_LT_S` | `i64.lt_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_LT_U` | `i64.lt_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_GT_S` | `i64.gt_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_GT_U` | `i64.gt_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_LE_S` | `i64.le_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_LE_U` | `i64.le_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_GE_S` | `i64.ge_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_GE_U` | `i64.ge_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_TO_I32` | `i64.to_i32` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_TO_F32_S` | `i64.to_f32_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_TO_F32_U` | `i64.to_f32_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_TO_F64_S` | `i64.to_f64_s` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_TO_F64_U` | `i64.to_f64_u` | ✅ | 🔲 | lowered on ARM64 |
| Integers | `I64_REINTERPRET_F64` | `i64.reinterpret_f64` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_CONST` | `f32.const` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_ADD` | `f32.add` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_SUB` | `f32.sub` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_MUL` | `f32.mul` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_DIV` | `f32.div` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_REM` | `f32.rem` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Floating point | `F32_MOD` | `f32.mod` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Floating point | `F32_ABS` | `f32.abs` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_NEG` | `f32.neg` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_SQRT` | `f32.sqrt` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_CEIL` | `f32.ceil` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_FLOOR` | `f32.floor` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_TRUNC` | `f32.trunc` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_NEAREST` | `f32.nearest` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_MIN` | `f32.min` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_MAX` | `f32.max` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_COPYSIGN` | `f32.copysign` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_EQ` | `f32.eq` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_NE` | `f32.ne` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_LT` | `f32.lt` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_GT` | `f32.gt` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_LE` | `f32.le` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_GE` | `f32.ge` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_TO_I32_S` | `f32.to_i32_s` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_TO_I32_U` | `f32.to_i32_u` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_TO_I64_S` | `f32.to_i64_s` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_TO_I64_U` | `f32.to_i64_u` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_TO_F64` | `f32.to_f64` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F32_REINTERPRET_I32` | `f32.reinterpret_i32` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_CONST` | `f64.const` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_ADD` | `f64.add` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_SUB` | `f64.sub` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_MUL` | `f64.mul` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_DIV` | `f64.div` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_REM` | `f64.rem` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Floating point | `F64_MOD` | `f64.mod` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Floating point | `F64_ABS` | `f64.abs` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_NEG` | `f64.neg` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_SQRT` | `f64.sqrt` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_CEIL` | `f64.ceil` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_FLOOR` | `f64.floor` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_TRUNC` | `f64.trunc` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_NEAREST` | `f64.nearest` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_MIN` | `f64.min` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_MAX` | `f64.max` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_COPYSIGN` | `f64.copysign` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_EQ` | `f64.eq` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_NE` | `f64.ne` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_LT` | `f64.lt` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_GT` | `f64.gt` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_LE` | `f64.le` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_GE` | `f64.ge` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_TO_I32_S` | `f64.to_i32_s` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_TO_I32_U` | `f64.to_i32_u` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_TO_I64_S` | `f64.to_i64_s` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_TO_I64_U` | `f64.to_i64_u` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_TO_F32` | `f64.to_f32` | ✅ | 🔲 | lowered on ARM64 |
| Floating point | `F64_REINTERPRET_I64` | `f64.reinterpret_i64` | ✅ | 🔲 | lowered on ARM64 |
| Strings | `STRING_NEW_UTF32` | `string.new_utf32` | ⬜ | 🔲 | served as a callout and resumes native code on ARM64 (`jit-internals.md`, Exits) |
| Strings | `STRING_LEN` | `string.len` | ✅ | 🔲 | lowered on ARM64; a non-string deoptimizes as the operation's own trap |
| Strings | `STRING_CONCAT` | `string.concat` | ⬜ | 🔲 | served as a callout and resumes native code on ARM64 (`jit-internals.md`, Exits) |
| Strings | `STRING_EQ` | `string.eq` | ✅ | 🔲 | lowered on ARM64; compares bytes; a non-string deoptimizes as the operation's own trap |
| Strings | `STRING_NE` | `string.ne` | ✅ | 🔲 | lowered on ARM64; compares bytes; a non-string deoptimizes as the operation's own trap |
| Strings | `STRING_LT` | `string.lt` | ✅ | 🔲 | lowered on ARM64; compares bytes; a non-string deoptimizes as the operation's own trap |
| Strings | `STRING_GT` | `string.gt` | ✅ | 🔲 | lowered on ARM64; compares bytes; a non-string deoptimizes as the operation's own trap |
| Strings | `STRING_LE` | `string.le` | ✅ | 🔲 | lowered on ARM64; compares bytes; a non-string deoptimizes as the operation's own trap |
| Strings | `STRING_GE` | `string.ge` | ✅ | 🔲 | lowered on ARM64; compares bytes; a non-string deoptimizes as the operation's own trap |
| Strings | `STRING_ENCODE_UTF32` | `string.encode_utf32` | ⬜ | 🔲 | served as a callout and resumes native code on ARM64 (`jit-internals.md`, Exits) |
| Arrays | `ARRAY_NEW` | `array.new` | ⬜ | 🔲 | deoptimizes on ARM64: its declared two-operand arity does not cover the `1+count` it pops |
| Arrays | `ARRAY_NEW_DEFAULT` | `array.new_default` | ⬜ | 🔲 | takes a prebuilt default array of the requested length from the type's tcache on ARM64 (fast path), else takes the slow path, a callout, and resumes native code (`jit-internals.md`, Reserve) |
| Arrays | `ARRAY_LEN` | `array.len` | ✅ | 🔲 | guarded, else bridges and resumes native code |
| Arrays | `ARRAY_GET` | `array.get` | ✅ | 🔲 | guarded, else bridges and resumes native code |
| Arrays | `ARRAY_SET` | `array.set` | ✅ | 🔲 | guarded, else bridges and resumes native code |
| Arrays | `ARRAY_FILL` | `array.fill` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Arrays | `ARRAY_COPY` | `array.copy` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Arrays | `ARRAY_APPEND` | `array.append` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Arrays | `ARRAY_DELETE` | `array.delete` | ⬜ | 🔲 | bridges and resumes native code on ARM64; an array of unknown element type makes the translator decline the whole unit |
| Arrays | `ARRAY_SLICE` | `array.slice` | ⬜ | 🔲 | served as a callout and resumes native code on ARM64 (`jit-internals.md`, Exits) |
| Arrays | `ARRAY_ITER` | `array.iter` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Structs | `STRUCT_NEW` | `struct.new` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Structs | `STRUCT_NEW_DEFAULT` | `struct.new_default` | ⬜ | 🔲 | every field starts as `types.Zero` of its kind, so a `ref` or `any` field is null (`value-representation.md`, Zero); takes a prebuilt default struct from the type's tcache on ARM64 (fast path), else takes the slow path, a callout, and resumes native code (`jit-internals.md`, Reserve) |
| Structs | `STRUCT_GET` | `struct.get` | ✅ | 🔲 | guarded, else bridges and resumes native code |
| Structs | `STRUCT_SET` | `struct.set` | ✅ | 🔲 | guarded, else bridges and resumes native code |
| Maps | `MAP_NEW` | `map.new` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Maps | `MAP_NEW_DEFAULT` | `map.new_default` | ⬜ | 🔲 | served as a callout and resumes native code on ARM64 (`jit-internals.md`, Exits) |
| Maps | `MAP_LEN` | `map.len` | ◐ | 🔲 | reads the entry count of a map of declared `i1`/`i8`/`i32`/`i64`/`f32`/`f64`/`string`/`any` key behind a shape guard, else bridges and resumes native code (`jit-internals.md`, Maps) |
| Maps | `MAP_GET` | `map.get` | ◐ | 🔲 | probes the table of a map of declared `i1`/`i8`/`i32`/`i64`/`f32`/`f64`/`string`/`any` key behind a shape guard (a wide `i64` or an `I64` cell of a wide value is matched by value, and bridges only an inserting `MAP_SET`; an `I64` cell of an inline value, null, `f32` boxed in `any`, or non-`String` key of a `string` map bridges; a `NaN` key misses), else bridges and resumes native code; an `i64` element bridges; a map of undeclared type makes the translator decline the whole unit |
| Maps | `MAP_LOOKUP` | `map.lookup` | ◐ | 🔲 | probes the table of a map of declared `i1`/`i8`/`i32`/`i64`/`f32`/`f64`/`string`/`any` key behind a shape guard (a wide `i64` or an `I64` cell of a wide value is matched by value, and bridges only an inserting `MAP_SET`; an `I64` cell of an inline value, null, `f32` boxed in `any`, or non-`String` key of a `string` map bridges; a `NaN` key misses), else bridges and resumes native code; an `i64` element bridges; a map of undeclared type makes the translator decline the whole unit |
| Maps | `MAP_SET` | `map.set` | ◐ | 🔲 | stores into the table of a map of declared `i1`/`i8`/`i32`/`i64`/`f32`/`f64`/`string`/`any` key behind a shape guard (an insert of a wide `i64` or `I64` cell, an `I64` cell of an inline value, null, `f32` boxed in `any`, `NaN`, or non-`String` key of a `string` map bridges; a wide key already present has its value replaced natively); an insert that must rehash and an `i64` value bridge and resume native code, as does any other map |
| Maps | `MAP_DELETE` | `map.delete` | ◐ | 🔲 | tombstones the slot in the table of a map of declared `i1`/`i8`/`i32`/`i64`/`f32`/`f64`/`string`/`any` key behind a shape guard (a wide `i64` or an `I64` cell of a wide value is matched by value, and bridges only an inserting `MAP_SET`; an `I64` cell of an inline value, null, `f32` boxed in `any`, or non-`String` key of a `string` map bridges; a `NaN` key misses), else bridges and resumes native code |
| Maps | `MAP_CLEAR` | `map.clear` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Closures | `CLOSURE_NEW` | `closure.new` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Maps | `MAP_ITER` | `map.iter` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Structured errors | `THROW` | `throw` | ⬜ | 🔲 | deoptimizes on ARM64: a control transfer |
| Structured errors | `ERROR_NEW` | `error.new` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Structured errors | `ERROR_GET` | `error.get` | ⬜ | 🔲 | its result kind is not static: the translator declines the whole unit |
| Structured errors | `ERROR_CODE` | `error.code` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |
| Strings | `STRING_ITER` | `string.iter` | ⬜ | 🔲 | bridges and resumes native code on ARM64 |

## Family Rules

### Control

Branch offsets are relative to instruction end. Function bodies `MUST` terminate with `RETURN`, `RETURN_CALL`, or `UNREACHABLE`; top-level code `MAY` fall through.

`RETURN_CALL` transfers ownership to the new activation and releases the retiring activation exactly once. Top-level code keeps its activation: a `RETURN_CALL` there calls, and execution goes on with the next instruction.

### Continuations

A continuation is a one-shot suspended computation of type `cont[func(P*) -> R*]`. A control tag (`Program.Tags`, the `.tags` section; identity is the pointer) has a function type `func(tp*) -> tr*`: `tp*` are the values a `SUSPEND` of the tag carries out, `tr*` the values it receives when resumed. A `tp` of `any` takes a value of every kind.

| Instruction | Stack | Effect |
|---|---|---|
| `CONT_NEW` | `[fn]` → `[cont]` | wraps a function of type `F`; the body starts at the first `RESUME`, so the continuation has type `cont[F]` |
| `SUSPEND t` | `[tp*]` → `[tr*]` | suspends to the nearest enclosing `RESUME` whose clause names `t` |
| `RESUME` | `[P* cont]` → `[R*]` or a clause stack | runs the continuation until it returns or suspends |
| `RESUME_THROW` | `[exn cont]` → `[R*]` or a clause stack | resumes the continuation by throwing `exn` at its suspension |
| `MAP_ITER t`, `ARRAY_ITER t`, `STRING_ITER t` | `[container]` → `[cont]` | a continuation of type `cont[func() -> ()]` that suspends once per element with tag `t` |

`RESUME` and `RESUME_THROW` encode `{-2,-2}`: a count and that many `u16` tag indexes, then a count and that many `i16` branch offsets. Clause `i` pairs tag `i` with offset `i`; the counts `MUST` be equal and every tag index `MUST` be in range. An offset follows the `br_table` rule, `target = start + width + offset`, so the clause targets are branch targets. A `RESUME` without clauses propagates every suspend of its continuation to an outer `RESUME`. The text form writes both groups counted, with labels or numeric offsets:

```text
resume 2 0x0001 0x0003 2 Lyield Lawait
```

A `RESUME` block ends with the fall-through successor and one successor per clause, and each successor receives its own stack:

| Successor | Entry stack |
|---|---|
| fall-through (the continuation returned) | `[R*]` with the operands below the resumed values and continuation |
| clause `i` (it suspended with tag `i`) | `[tp_i* cont']` with `cont'` of type `cont[func(tr_i*) -> R*]` |

The verifier computes both from the continuation's static type; a continuation of unknown type stops its dataflow, as a `CALL` of an unknown callee does. `SUSPEND` pops the tag's params and pushes its returns.

`*.iter` takes a tag with no returns whose params fit the container's static type, and any params when it is unknown:

| Container | Tag params |
|---|---|
| `map[K]V` | `[K]` or `[K V]` |
| array of `E` | `[E]` or `[i32 E]` |
| `string` | `[i32]` or `[string]` |

A walker suspends as any continuation does: under a `RESUME` without its tag, each element goes to an outer `RESUME`, and resuming that one continues the walk.

### References

`any` is the dynamic VM value type. `REF_TEST`/`REF_CAST` recover dynamic types. `REF_CAST` to a scalar type yields the value: a scalar cell (immutable, see `memory-model.md`) is unboxed and released, an inline operand is unchanged, and a wide i64, which is a heap cell as a value, stays one. A cast to any other type leaves the operand unchanged. A scalar cell comes from a wide i64 or a host `Alloc`. `REF_IS_NULL` is true exactly for the null word: every scalar word (`i1`, `i8`, `i32`, inline or cell `i64`, `f32`, `f64` including `0.0` and NaN) and every non-null reference test false, so it tests an `any` value for null in one instruction.

### Arrays

A negative size or count of an array or map operation `MUST` trap with `ErrIndexOutOfRange`.

`ARRAY_APPEND` stores the values in the array and releases its operands. `ARRAY_DELETE` moves the removed element to the stack. `ARRAY_GET`/`ARRAY_SLICE` `MUST` retain copied refs. `ARRAY_SLICE` consumes the source ref; callers `MUST` use `DUP` to preserve it.

### Strings

All string comparisons are by content and require string operands. Mismatches `MUST` trap `ErrTypeMismatch`; `REF_EQ`/`REF_NE` test identity, except that two heap `i64` cells are equal when their integers are: a wide `i64` is a cell only by representation. Ordering compares bytes as unsigned values, lexicographically.

`string.len` is the UTF-8 byte length, not the code point count.

`string.new_utf32` takes an `i32` array of code points, and `string.encode_utf32` yields one.

`string.concat` allocates a fresh ref and `MAY` reuse append-only storage without mutating published strings.

### Maps

`value-representation.md`, Map Key Words, owns the key rule. Missing keys return element zero values. `MAP_LOOKUP` also returns an `i1` presence flag.

`MAP_ITER` walks the entries of every map in insertion order, map constants and host-map copies included: an update keeps the key's place, and a key deleted and set again goes last. A host-map copy takes Go's map order. `memory-model.md` owns the guarantee under mutation during `MAP_ITER`.

### Structured Errors

Handler tables own exception routing. `types.Error` is the structured payload. Code `0` is unclassified; VM traps use negative codes; codes from `1` below `types.ErrorCodeUserBase` belong to runtime libraries, `task` owning `1` to `3` (`tasks.md`); source errors use `types.ErrorCodeUserBase` and above.

A handler entry (`instr.Handler`) covers the byte range `[Start, End)` and catches every exception raised there; a filter compares and rethrows with `THROW`. Handler search walks frames innermost first and matches the top frame at its faulting instruction and each suspended frame at its call site (`CALL`, `RETURN_CALL`, or `RESUME`). On a match the frame's operand stack is cut to `Depth` slots above its base (parameters and locals included), the exception is pushed, and execution continues at `Catch`.

A handler receives the thrown value unchanged; a trap or a host error arrives as an `Error` whose code is `interp.ErrorCode(err)`. `ERROR_CODE` and `ERROR_GET` trap `ErrTypeMismatch` on a value that is not an `Error`. `guides/lower-exceptions.md` lowers source constructs onto these rules.

A handler that receives an `Error` without frames first records the active ones on it, innermost first, as `RuntimeError.Frames` reports them had the error escaped: a trap, a host error, or a thrown `Error` alike, in every tier. A rethrown `Error` keeps the frames of its first raise.

Every tier traps at the same instruction with the same error, resource limits apart: the tiers push, box and release values at different instructions, so against `WithStack` and `WithHeapLimit` one can trap earlier or later than another, or not at all.

## Maintenance

- Opcodes are grouped by family in `instr/opcode.go`; their encoded values are not a stable format.
- Widths, stack effects, and machine effects live in `instr/type.go`.
- Stack handlers are generated (`guides/add-opcode.md`); native status stays in the table above.
- Change procedure belongs to `guides/add-opcode.md`.

## Related

- `docs/guides/add-opcode.md` — checklist for adding or changing an opcode
- `docs/guides/lower-exceptions.md` — lowering exceptions onto these opcodes
- `docs/guides/lower-continuations.md` — lowering generators, iteration, schedulers, and cancellation onto these opcodes
- `docs/verification.md` — static validation and stack rules
- `docs/value-representation.md` — kinds, boxed layout, and boolean representation
- `docs/jit-internals.md` — native tier status, lowering, and runtime contracts
- `docs/compatibility.md` — platform and backend availability
