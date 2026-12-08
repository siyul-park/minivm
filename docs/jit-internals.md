<!-- coderabbit-ai-generated:v1 -->

<!-- coderabbit-ai-generated-section:v1:1790b2e9179eaf4dbacbfc95fe71bd127788617b3527a42f60b9c0a50d350a49 -->

# JIT Internals

Native tier: ownership, runtime contract, lifecycle.

`architecture.md` owns package boundaries; `jit-lessons.md` owns prior design evidence.

## Status

- On by default; `interp.WithThreshold(n)`: `n == 0` automatic (default), `n > 0` fixed, `n < 0` off. ARM64 only. Off at `WithTick(1)` (`debugging.md` Precision); runs under `WithHook` and `WithFuel` (Ticks).
- Threaded execution is the semantic baseline.

```text
bytecode → transform.Translate → SSA passes (per tier) → compile.Lower → asm.Assembler.Build → jit.Code
```

| Entry | Counts | Threshold | Cadence | Root |
|---|---|---|---|---|
| `CALL` | interpreted calls to a `*types.Function`, served `ExitCall`s included, and `ExitCall`s of a closure call | `t` (Baseline); `graduate` (1024) native entries (Optimized); both raised by back-off (Policy) | every call | ip 0 |
| OSR | back edges at a loop header, module code included | `t`, raised by back-off (Policy) | `interval` (256) back edges | the header |
| Module entry, loop-free | Runs of module code | `max(t, 2)` | every Run | ip 0 |
| Module entry, with loops | Runs of module code | `max(t, 2)` | `interval` (256) Runs | ip 0 |

`t` is `n` when fixed, `floor` (256) when automatic.

`compile.Unit.OSR` / `jit.Code.OSR` mark OSR units, module entry included; a header can sit at ip 0.

## Policy

The interpreter's `engine` holds the policy (`policy`) as a named field and reaches its state only through `policy`'s methods; the interpreter builds it at its first Run (a `Pool` member when it joins the pool), never in `New`.

| Setting | Lifecycle | Thresholds |
|---|---|---|
| `n > 0` | live from the first Run | `t = n`; no back-off |
| `n == 0` | dormant, then live | `t = floor`; back-off |
| `n < 0` | no JIT | — |

| Rule | Contract |
|---|---|
| Dormant | No JIT state but `Interpreter.heat` (`dormancy`, 2^21 units, ~30 ms threaded): no analysis, observers, or code. Threaded code spends one unit at every frame entry (CALL, closure call, tail call) and every taken back edge (`BR`, `BR_IF`, `BR_TABLE` to an offset ≤ its own), whatever the Run's context; a Run start spends `dormancy/32`. The unit that runs heat out parks its frame at ip `park`; dispatch leaves its loop, restores the ip, and wakes the JIT, so no handler calls or writes a pointer. |
| Off | A program whose code is all trivial (below) has nothing to repay a Go entry: waking leaves it without a JIT. |
| Wake | `heat` reaching 0 builds the live runtime in place: cache, queue, OSR observers of every function bound at construction. A `Pool` member wakes on joining. |
| Trivial | Code whose every run executes fewer than `short` (32) instructions, its constant callees' included (no loop, no other call, no tail call, no recursion), is never entered from Go: a Go entry's ~15 ns round trip outweighs ~0.5 ns saved per instruction. Module code that is trivial gets no entry site; a trivial function's CALL hook is gated (`policy.gates`), so only its native callers' served calls count it (`policy.reached`, from `engine.replay`) and it compiles for them. |
| Back-off | Each invalidation of an address's code raises its call and promotion thresholds 4×, at most `steps` (4) times: `ceiling` = 65536. An OSR re-arm raises its site's threshold 4×, at most `ceiling`. Thresholds never fall. |
| Bound | Recompiles stay bounded by monotone feedback and failed tiers (Exit policy); back-off spaces them geometrically. |
| Cost | Dormant: one decrement per frame entry and taken back edge, one subtraction per Run. Live, fixed, or off: one compare of `heat` against zero at each frame entry and back-edge handler (forward branches are compiled without it). Thresholds are read only where counts are compared. |

One wake (analysis, the first compiles, their garbage) costs ~0.3–0.6 ms of interpreter time, so dormancy is ~50× that: a program the JIT cannot repay loses at most ~2 %, and a long Run wakes after ~30 ms of threaded work.

## Owners

`architecture.md`'s Package Ownership table owns package boundaries. Within `interp/`, native execution and exit handling live in `jit.go` (`engine`: native context, entries, exit service, frame materialization, and the pool-shareable `shared` runtime's lifecycle); tier decisions and all their state live in `policy.go` (`policy`: thresholds, back-off, trivial gating, entry counts, refutations, ledgers, failed and built tiers, OSR sites and their submit, re-arm, and disable decisions), which reaches `shared` and its `feedback` (`feedback.go`: runtime profiles) through named fields; the default structs built ahead for native code live in `tcache.go` (`tcache`). No type embeds another.

## Runtime contract

| Symbol | Contract |
|---|---|
| `asm.Arch` | One architecture's assembler: encoder and instruction-cache `Flush`. `compile` passes `jit.NewCode` the `compile.Machine`'s own `Arch`. |
| `jit.State` | Same struct on every architecture. Native stack, saved Go registers, native SP at the last exit. No Go pointer on the native stack but a slice's element pointer (below). |
| `jit.Enter` / `jit.Resume` | Run code on the native stack / continue a suspended activation, through the trampoline in `internal/jit/enter_<arch>.s`. Report whether the activation exited, leaving it suspended for `Resume`; false means it returned. The exit kind is `Exits[ctx.Exit()].Kind`. |
| exit stub | Native code `BLR`s `jit.OffsetStub`, or `jit.OffsetInts` when its unit holds no float value (`compile.Layout.Ints`); the stub pushes the exiting activation's register file (`regfile`, 512 B per suspended activation) on its native stack, below its stack pointer, points `State.nsp` at it, and returns to Go; `nsp` addresses the file while the activation is suspended. The `OffsetInts` stub leaves the float half unwritten. `Resume` pops the whole file and returns from that call. |
| `jit.Context` | Built at the interpreter's first native entry. `State` first, then the exit id, then `Heap`, `Globals`, `RC`, `Natives`, `Resumes`, `Entries`, `Top`, `FB`, `Bins`, `Upvals`, `Next`, `Edge`, `Budget`, `Prompt`, `Unwind`, `Results`, `Records`, `Prompts`. `Unwind` holds a native suspension's prompt, frame count, slot end, param count, and inner prompt count while its activations unwind (ARM64 activation, Suspend); a `Record` holds, past its frame base, spill base, and return address, the rewind entry a native `RESUME` writes for the activation it rebuilds. `Results` stages the word a release, box, or suspend stub hands the interpreter, the raw register results of a body the Go entry stub returns from, and the result words of a bridge, callout, box, or served `ExitCall` with register results, or the clause selector of a served `ExitResume`, for native code to reload on resume. The interpreter writes every base before `Enter`; only `Heap` and `RC` are rewritten before each `Resume`, since serving an exit can only relocate those two append-grown slices. |
| `transform.Continuation` | The interpreter's layout of a continuation, which `newModule` takes with `unsafe.Offsetof` and hands the compiler as `transform.Module.Continuation` (`compile.Site.Continuation`): the itab of `*interp.Continuation`, the offsets of its host body `Fn`, held reference, cursor pointer, and state byte and of the cursor's family byte, `types.MapIterator`, container reference, and position, the offsets of its tag and of the image's `frames`, `stack`, and `prompts` slice headers, of a frame's `addr`, `ref`, `release`, `ip`, and `bp`, of a prompt's `fp`, `sp`, `cont`, and `clause`, and of a clause's `site`, the fresh, suspended, running, and consumed state bytes, and the map and array family bytes; `TestNewContinuation` pins the field types, the 8-byte alignment and immediate-offset ranges of the loads and stores, and the state and family bytes native code assumes. Native code writes a map walker's iterator position and its started and done flags, an array walker's position, the continuation's state byte, the zero held reference of a body it starts, and the image's slot words, lengths, frame scalars, and inner prompt scalars of a body it suspends or rewinds, never a pointer: the epoch, the tag, a frame's code, a prompt's clause, and the slices' storage are left to Go (Exits, Suspend). The zero `Continuation` makes every walker step take its slow path and the interpreter serve every `RESUME`. |
| `Context.Prompts` | The native prompt stack: one `jit.Prompt` `{Next, Cont, Tags, Takes}` per body a native `RESUME` runs that delivers tags or that a suspension may unwind through (ARM64 activation, Resume), and per fresh body Go starts under a threaded prompt (`Context.Push`; Continuations, Start from Go), with `Next` the body's records end, `Cont` the handle, `Tags` the delivered tag bits, and `Takes` the bits of every tag its clauses take (`transform.Takes`). `Context.Prompt` addresses the next free entry; `Prompts[0]` is never one, so native code reads the innermost prompt with no empty test, and takes every tag while delivering none, so a search for a tag ends there. `Context.Truncate(n)` drops the prompts of bodies at level `n` and above: an entry truncates to `engine.depth`, and `engine.run` again once a body Go started returned or suspended, materialization to its floor, and `engine.reenter` saves `Prompt` and restores it on both paths. |
| `Context.Bins` | The base of the `jit.Bin` table, `jit.Sizes` `{Refs, N, Len}` entries per type index, built with the context and fixed for its life (Reserve). |
| `Context.Upvals` | The entering activation's upvals base. Written by the interpreter before an OSR `Enter` and by a native closure call before its branch; read once by a prologue into an ordinary register. |
| `jit.Code` | One unit's native code at one tier. `Free` unmaps once. |
| `jit.Cache` | Published code, `Context.Natives`, and `Context.Resumes`: `jit.Rewinds` (8) `(ip, entry)` pairs per address, each a rewind entry of the address's published non-OSR code (`jit.Assembly.Entries`). A pair's `ip` is claimed once and never changes; `Invalidate` zeroes the entries of its address's pairs, and the next publish of the address fills them. |

- Native code never runs on a goroutine stack; async preemption cannot reach it, so back edges, calls, and returns spend `Budget` explicitly. Back edges and calls branch to safepoint on exhaustion; returns only credit the work. `Budget` carries across Go entries and served calls; each safepoint adds `engine.quota` (Ticks).
- Native code writes no Go pointer. It reads heap interface words through `Context.Heap` and object fields at `jit.Offset*`, and writes only integer words: element and field words, reference counts, and the control bytes, slot words, `count`, and `used` of a numeric map table (Maps).
- An `array.view` (`ssa.OpArrayView`, placed by LICM in a quiet loop's preheader: `pass-system.md`) loads a guarded array's element pointer and length once; the loop's array ops read them, not `Context.Heap`. They are never reloaded: a quiet loop resizes or replaces no container, and neither do the exits it resumes from (a safepoint, a bridge of an op that writes nothing), though a bridge may move `Context.Heap`. The pointer may sit in a register or a spill slot; it is no GC root, and its container, which a quiet loop never releases, keeps the array reachable.
- Registers: X24 budget, X25 frame base, X27 next record address, X26 context (`jit/arm64.Ctx`, the trampoline's R26), X16/X17 scratch, X18/X28 untouched. `Machine.Reserve` holds X16, X17, X24–X28; `asm/arm64` never offers X18, FP, or LR. Allocatable: X0–X15, X19–X23, D0–D31.
- X24 mirrors `Context.Budget`: exits store it, resumed exits reload it, and a normal Go entry stores it back after native return.
- Allocation: linear scan, no splitting; a value live across a call or under pressure spills for its whole life. Values whose live rows never meet share a register: a value does not hold its register through a block it is dead in, such as a later loop laid out before its out-of-line stubs. Calls clobber every allocatable register. Exit maps keep ordinary mapped values live through their stubs. Promoted locals are deopt-only state: calls and safepoints keep them live across resumption; other exits save a non-live one on their cold path into a fixed spill home.
- In a function with a call, a scalar or ref constant no loop block uses is loaded at each use and at each exit stub instead of spilled; an `ExitCall` map keeps its constants live across the call, since a deeper trap reads them from spill slots. Other constants keep one register.

## Pipeline

| Stage | Contract |
|---|---|
| Translate | bytecode → SSA, one block per span, by the rules under Translate; attach interpreter state to each operation that can exit, and to each return and completion; block 0 has no predecessors |
| Baseline | fold → DCE |
| Optimized | fold → forward → CSE → guard → DCE → promote → simplify → fold → LICM → BCE → DCE; promote also speculates on the scalar kind of an `any` local (Promotion in `pass-system.md`) |
| Lower | assign registers by SSA type, including register-passed parameters the machine prologue fills, order blocks in reverse postorder with an edge to the next block falling through, a two-way branch inside a loop falling through, when it can, to the successor that stays in its innermost loop whichever polarity it tests, resolve block parameters with edge moves, fuse a compare into the branch right after it when nothing else uses it |
| Build | assemble, allocate, encode, publish through `jit.Code` |

### Translate

| Bytecode | Translates to |
|---|---|
| `I32_CONST` | `OpConst` |
| `BR_IF` | `TermBrIf` |
| `RESUME` of a walker the unit made: a `*.iter` result reaching it on the operand stack, of one tag a clause names, at an offset no deopt refuted | `next` (`ssa.OpNext`) of the handle, then `TermBrIf` on its presence result: the clause's successor receives the stack below the handle, the element's values, and the handle; the fall-through receives the stack below the handle. Each successor is entered through a landing block of its own, so a fork's boxing and retains run on its edge alone. `next` holds the tag's index in `Const`, as the `*.iter`'s `exec` does, so `transform.SSAPass` can re-emit both (`pass-system.md`, Bytecode). `Shape` carries the container's declared type only when the walker's tag takes its kinds: a map's key kind, and its element kind when it takes two values; an array's element kind, after an `i32` index when it takes two values. Any other step, a string walker's included, has none and takes its slow path |
| `RESUME` of a continuation the unit made with `CONT_NEW` over a constant plain function (no captures), reaching it on the operand stack, at an offset no deopt refuted, in a module with a continuation layout, when the body may suspend no tag a clause takes (`transform.Takes`) or the `RESUME` delivers one of its tags | `call` (`ssa.OpCall` of `FormResume`, `Shape.Function` the body's function) of the arguments and the handle, owning both. `Const` holds the delivered tags' bits: each tag a call of the body may suspend with (`transform.Object.Suspends`), a clause takes (the first clause of it), and `transform.Deliverable` admits (its bit, the lowest index of that tag, below 64; no `i64` param or return), when the body borrows no param. Its results are the body's returns, each delivered tag's params and handle in bit order, then an `i32` selector; `TermBrTable` on the selector enters each clause, then the fall-through, through landing blocks of their own; the values of the paths not taken are zero. With no delivered tag, `TermJump` to the fall-through: a suspension the body makes passes the prompt on to an outer one. A clause's handle continues the same body, of function type `{tag.Returns → F.Returns}` |
| any other `RESUME`, and every `RESUME_THROW`, of a handle whose continuation type `F` the unit knows: a `CONT_NEW` of a function or of a closure it resolves, a slot or capture of a declared `cont` type, a clause's handle, merged by type equality | the same `call` with `Shape.Function` 0, which the interpreter serves (Exits, Resume): `Const` holds the bit of every tag a clause takes that `Deliverable` admits, and the results, the selector, and the successors are laid out as above; a served body with an `i64` return falls back |
| `SUSPEND` of a tag `transform.Deliverable` admits, in a unit of a plain function (no captures), over an operand stack of the tag's params at least, in a module with a continuation layout | `call` (`ssa.OpCall` of `FormSuspend`, `Const` the tag's index) of the tag's params, every reference on the stack owned, at the state before the `SUSPEND`; its results are the tag's returns, which the span continues with past it |
| `THROW` or `UNREACHABLE` | its `exec`, then an `unreachable` terminator (`ssa.TermUnreachable`): the trap never returns, so the span, in a function or in module code, neither returns nor completes. It passes, releases, and boxes nothing, holds no state, and claims no result count; native code emits nothing for it |
| any other modelled opcode | its operation, by `transform/opcode.go`; an opcode it does not map is an `exec` |

| Join | Rule |
|---|---|
| operand-stack facts of differing kinds | merge to an owned `ref`, as the verifier widens them to `any`; each predecessor holding a scalar passes `box` of it (`ssa.OpBox`, which takes `ExitBox` for a wide i64, with the state at the branch ending its block, or at the span's end on a fall-through) |
| a block whose successors disagree on a slot's kind | declines the unit, since its one box would serve both edges |

| Cannot translate | Result |
|---|---|
| a read of any kind (`error.get`); an array, struct or map operation of no declared type; a count not constant; a `CALL` or `CLOSURE_NEW` it cannot resolve; an operand of the wrong kind | ends its span in a fallback `exit` at that instruction, with the state before it; nothing after it in the span is translated |
| a unit that does no native work before a fallback: no path returns, completes, calls, or takes a back edge, the work units a ledger credits, and every exit it reaches is a fallback, so nothing could pay for them | declines the unit, `ErrUnsupported` |
| a loop whose every path from its header back to it ends in a fallback | declines the unit: each entry would carry the loop to its first fallback and leave the rest to a materialized frame, which runs unfused threaded code without observers, slower than the fused code the declined unit keeps; a deopt exit does not cut a loop, since its feedback lets a recompile run past it |
| a join or edge that cannot merge | declines the unit |
| a `RESUME` or `RESUME_THROW` of a handle of no known continuation type, or a `SUSPEND` the `FormSuspend` row does not cover: its prompt search and capture run threaded | ends its span in a fallback `exit` at that instruction |

A loop header `MUST` have state before its budget check. An OSR unit loads block-0 parameters from the current operand stack and starts no locals. Its operand-stack facts are those analysis found at the header from ip 0; analysis flows nothing past an exit, which the interpreter runs on from, so the translator declines an OSR unit whose header holds operands when a span that exits, or that analysis never reached, can flow into it.

`newModule` runs `transform.MarkSuspends` once, a fixed point over the module's constant call graph: a function object's `Suspends` holds the tag bit of each `SUSPEND` of its code, every bit for a tag `Deliverable` refuses, a `CALL` of anything but a constant function, and each tag a `RESUME` or `RESUME_THROW` of it does not take, and its constant callees' bits, all masked to the tags some `SUSPEND` of the module names. A module without a `SUSPEND` suspends nothing.

A function or module with `Handlers` translates. A catch block is reached only by handler dispatch, never by a CFG edge, so Translate never reaches it and native code holds none; an entry at a header inside a catch block declines. A fault raised inside a protected range (a trap, a bridged op's panic, `THROW`, a callee's fault crossing a native caller) deopts at the op's state, and threaded code finds the handler (`Interpreter.handler`) over the materialized frames: the top frame at its `ip`, each suspended caller at `ip-1`. These deopts are trap-class. `SSAPass` declines a function with `Handlers`: re-emitting would invalidate the table's byte offsets.

Translate never retains a constant callee: the pool keeps it alive, so its call state does not own it and the native call neither retains nor releases it. Lower takes `Call.Owned` from that state. A dynamic `CALL` resolves from its site's feedback:

| Feedback | Translation |
|---|---|
| none: the site never ran, or ran only threaded calls that record no callee (a gated callee's or a closure's CALL hook) | the block ends in an `exit` terminator (`ssa.TermExit`) at the `CALL`, with its operands owned; no span only reachable past it is translated. That deopt records the callee on the materialized stack (`policy.reject`), as every refuting deopt at a `CALL` does, so the recompile speculates on it |
| one function or closure | a guarded constant call; a function callee operand its state owns (a `ref.cast` result) is released once guarded, since the pool keeps the constant alive |
| several callees of one function type | a generic call: every argument and the callee are owned, and `ssa.Shape.Type` carries the type |
| several callees of differing types | the block ends in a fallback `exit` at the `CALL`, its operands owned |

A `CALL` whose callee is a closure carries the closure's `ssa.Shape` (function, type, captures), and Lower calls that function, passing the closure's upvals:

| Callee | Resolution |
|---|---|
| a `CLOSURE_NEW` over a constant function in the same unit, on the stack or in a local no path re-stores before the call | static: no guard; an OSR unit knows no closure built before its header |
| a closure recorded at the site's feedback | `guard.shape` on the operand: a `*types.Closure` over the function, of its type, holding at least its captures |

A local- or constant-backed callee is lent: the call neither retains nor releases it. Feedback records a callee's function type with it: a site keeps the type its several callees share until one of another type is seen. Closure feedback is recorded only where Go already runs: an `ExitCall` of a closure call records its callee and counts its entry, since the threaded closure `CALL` has no native hook, so a site of a closure no native code has called looks never run.

A function with captures runs natively only through its closure:

| Entry | Rule |
|---|---|
| Go (`CALL`) | declines: a direct call carries no upvals |
| OSR | declines unless the frame holds its captures |
| Native call | lowering rejects a direct call of it |

A static `RETURN_CALL` loops, as threaded frame reuse does, when its callee can share the frame; the unit then translates the callee's spans with the root's, and the loop jumps to the callee's first span. A callee joins the translation as a member (at most 4 functions, the root included) when it is a constant plain function with code, no captures or handlers, one no call of which may suspend (`transform.Object.Suspends` zero), the root's `Declared()` slots and `Returns`, and a call that has every argument on the stack and no `i64` slot. A self tail call is the one-member translation. Any other `RETURN_CALL` ends in a fallback exit.

| Membership rule | Contract |
|---|---|
| Exit states | Each carries its own member's `Address` and `ip`; `Lower` resumes an `ExitCall` after the instruction of the function that state names. Slot kinds, layout, and result convention are the root's, which identical `Declared()` and `Returns` make valid for every member. |
| Membership | Fixed before the joint analysis. Each function is analyzed alone with every tail call to another function an exit, and the targets its walker proves (a constant function reference, by the translator's own facts, not by bytecode pattern) are collected; breadth first, at most 4 functions, a target joins when it meets the rule above and translates alone. A target proven only by facts that flow across members stays an exit. |
| Feedback | One `transform.Profile` per function (`Callees`, `Refuted`, `Generation`), looked up by address in the `transform.Profiles` snapshot beside `transform.Module`. A member's walker reads that member's profile, so offsets never collide; `BCEPass` reads `Refuted` by the state frame's `(Address, IP)`. A guard failing in a member records against the member (`feedback.record`); one at a `CALL` also records the callee on the materialized stack (`feedback.see`). |
| Dependencies | `jit.Code.Deps` lists the `(Address, Generation)` of the root's and each member's profile. Code is stale when any generation moved: a member's refutation recompiles the root. |
| Ownership | Threaded `RETURN_CALL` releases the entering reference at the jump (when the entering call owned it) and runs the callee through a reference of its own. Native code releases it when its call returns, as for any call. `engine.frame` makes a materialized frame match threaded: a frame whose function is not the one its entering reference names takes that function as `ref`, `release` false, and releases the entering reference there if the call owned it, exactly once. |

A reference parameter its function never writes (`transform.Borrows`) is borrowed: a native caller lends a local- or constant-backed argument without a retain, and releases an owned one after the call. A raw `i64` argument there is boxed by translation (`box`) and owned, so a wide one's cell is released after the call too.

## ARM64 activation

| Area | Contract |
|---|---|
| Prologue | Push the record at X27 (`Context.Next`, `&Records[depth]`): save `Record.FB`, `Record.PC` (the return address), and `Record.SP` (the caller's spill base, the stack pointer before the frame is built), count `Entries[address]` when enabled, start non-parameter locals at their zeros (`value-representation.md`), loading each distinct zero once; OSR starts none. A function that reads or writes its upvals loads their base from `Context.Upvals`. |
| Store | Reference-capable `OpStore` releases the old slot value before overwrite, matching threaded `LOCAL_SET` and `UPVAL_SET`. |
| Return | `compile` runs the box pass last in every tier (`pass-system.md`), so each raw i64 result `Return` would box (every result, or those under a `ref` result of the register convention) is already an owned box taken at its own state before the terminator, and a refused box deopts holding the earlier boxes for threaded `RETURN` to release; `Return` boxes only the remaining narrow scalars, then releases reference-capable slots; borrowed parameters only at depth 1 (the Go-entered activation), returns up to two register results in X0/X1, or stores boxed results; `complete` writes past locals and leaves a promoted or dead-stored module local unwritten, since module locals are not program semantics (`pass-system.md`). |
| Call | Constant calls box arguments into the callee frame, then use `Context.Natives[addr]`; self-calls use the unit entry. A closure call to a function with captures writes the closure's upvals base to `Context.Upvals` after its budget check. Missing code, record space (`Edge`), or frame space takes `ExitCall`, which resumes past the callee release: slot results are read there, register results are loaded from `Context.Results` by the exit stub. A generic call (`Call.Generic`) stores its arguments, always takes `ExitCall`, has no budget check, and reads its slot results at the join; an i64 result is unsupported. A native call stores nothing in a record. `Assembly.Sites` maps each native call's return offset to the exit id of the caller's state there (`Code.Site`), so materialization resolves an outer activation's exit from the next record's `PC`, and reads its spilled values through the next record's `SP`. A constant call to a function that may suspend (`Object.Suspends`), not a `RESUME`'s and not a closure's, in a non-OSR unit that reads no upvals and has no raw `i64` in the call's exit map, is a resume point (`compile.Point`): its return address holds a marker, `MARK` (`MOVK XZR`, a no-op whose immediate is the word offset of the call's unwind pad from it), and the unit emits the pad and, when every value the code past the call reads is one it reloads and no `i64` parameter is still in its register (its slot may hold a heap cell), a rewind entry (Suspend). |
| Resume | A `call` of `FormResume` (`Call.Start`) starts or rewinds a continuation's body as a constant call to the body's function (Continuations). |
| Suspend | A `call` of `FormSuspend` (`compile.Suspend`) switches to the prompt that takes its tag, through the pads of the activations between (Continuations). |

### Continuations

A native `RESUME` (Resume) runs under a `jit.Prompt` it pushes when `Call.Tags` is nonzero or the call has a `Point`; a native `SUSPEND` returns to that prompt's call. Every check runs before any write. Limits owns which continuations take this path.

Start, of a fresh handle:

1. Deopt, after the budget check, unless the handle is a `*interp.Continuation` whose state is fresh, whose `Fn` is nil, and whose held reference is the body's function.
2. Write the state running and the held reference zero, which moves that reference to the callee frame, as `Interpreter.start` does.
3. When the body returns, release that reference, write the state consumed, and release the handle, as `Interpreter.leave` and `finish` do.

Missing code, record space, or frame space takes `ExitResume` (Exits, Resume), which resumes at `Call.Join`: the results and every clause's values are read from the body's frame base there, and the stub loads the selector. A body with an `i64` return falls back instead.

Start from Go, of a fresh handle that threaded code resumes, at a `RESUME` (a served one's stand-in included) or at the host root of `Interpreter.Resume` (`engine.start`, from `Interpreter.start`):

1. Drain the policy. The prompt delivers a clause's tags native code delivers, taking no other, or, at the host root, which takes every tag, those whose params and handle fit the results its caller holds, so threaded code raises any other. Run threaded unless the body is a plain function with published code, borrows no param, may suspend (`Object.Suspends`) only tags the prompt delivers, since a suspension past it would cross the Go entry, has no `i64` param that is a heap cell, and a frame and a record are to spare.
2. Push the prompt `Interpreter.start` would, write the state running and the held reference zero, which moves that reference to the activation, and push a `jit.Prompt` over the same handle (`Context.Push`).
3. Enter the body through the Go entry stub, which stages its register results raw (Call convention) and so leaves what a suspension to the prompt wrote at the frame base.
4. Pop the `jit.Prompt` and read the handle it holds then. Running, the body returned: box the results and end the continuation as `Interpreter.leave` does. Suspended: pop the threaded prompt and deliver the params and handle at the frame base as `Interpreter.suspend` does (`Interpreter.deliver`). A deopt materializes the body above the threaded prompt.

A suspended handle restores threaded.

Rewind, of a suspended handle when `Call.Tags` is nonzero, as `Interpreter.restore` does:

1. Take `ExitResume` unless the image's first frame runs the body's function, its records fit below `Context.Edge`, it has fewer inner prompts than frames, each inner prompt's body root frame lies above the first and runs, through a reference of its own, the `Entry.Callee` of the first `Context.Resumes` entry keyed by its resumer frame's `ip`, each frame's `(addr, ip)` has a `Context.Resumes` entry, and its slots fit below `Context.Top`. `Context.Resumes` keys a `RESUME`'s entry by its ip and its body's function.
2. Leave each inner prompt's handle in the `jit.Prompt` it becomes, past the call's own.
3. Write each frame's entry to the `Record.Entry` of the record its activation will push.
4. Move the arguments above the image, copy the image's slots in, and write the image's lengths zero and the state running.
5. Push the call's prompt and enter the first frame's entry.

The prompt is popped when the body returns or suspends to or past it. A suspension to it reloads the handle from it, which `ExitSuspend` may have replaced, sets the selector to its clause, compared by the image's tag, and loads the clause's params and handle from the body's frame base. A call whose body may suspend (`transform.Object.Suspends`) and whose handle the state owns has a `Point` and a marker, as a call does (Call). The call site's `ExitCall` map carries `Code` `RESUME`, `Callee` the body's function, and `Target` the handle; materialization makes the body's frame own its function reference and puts the prompt `Interpreter.start` would push (fp the body's frame, sp its base, the handle, the clause `newClause` decodes from the `RESUME` ending at the map's `ip`) into `i.prompts` below the prompts of frames above the run.

Suspend:

1. Fall back to the `SUSPEND` unless the slots its stores reach, the point's base plus the params and the handle, fit below `Context.Top`: the call checked only the function's own slots. Search the `jit.Prompt` stack from the innermost, skipping each prompt whose `Takes` lacks the tag's bit. Fall back to the `SUSPEND` unless the prompt it stops at delivers that bit (`Tags`; `Prompts[0]` takes every tag and delivers none) and holds a handle.
2. When the prompt's body root is not this activation (`Next` is not X27), fall back unless every record from the root's to this one holds a return address whose word is a marker. Every path but the root's static one stores the prompt and the count of prompts it skipped, the image's inner prompts, in `Context.Unwind`.
3. Take `ExitSuspend` (Exits), then check again, when the handle has another reference, the image lacks a frame, an inner prompt, stack capacity, or the tag, a frame names another function or reference, or an inner prompt's slot names another `RESUME`.
4. At the body root, write the image statically: the locals and the stack below the params, every reference there owned, to their slots (`flush`, as `engine.frame` does with an exit map), the slots into the image, the image's lengths, frame scalars, and the state suspended, the params and the handle at the frame base, zeroing the slots above them up to the image's size; then return through the epilogue to the resumer's `Call`.
5. Deeper, flush, store the params past the activation's slots, write its frame's `ip` and `bp` (relative to the root's frame base) in the image, and unwind: the epilogue's unwind block pops the activation and branches to the pad its return address's marker names.

A suspension to a prompt that takes but does not deliver its tag, or one that crosses an activation entered without a marker, reaches the prompt threaded: its search escapes at `reenter`'s floor whenever no prompt above the floor takes its tag (Served calls, Leaving).

Pad, entered with X25 at its callee's frame:

1. Flush the call's `Point` and retain each parameter the callee borrowed of a lent value.
2. Write the frame's `ip` and `bp` and the callee frame's `release`.
3. At a `RESUME`, pop the call's prompt into the image's inner prompt past those of the prompts below it the suspension skipped: `fp` the body root's frame index, `sp` its base, and `cont` the handle, once the slot's clause has the `site` of this `RESUME` (else `ExitSuspend`); the body root frame takes the prompt's reference.
4. Unwind on, or at the root branch to the completion block: copy the slots from the root's frame base up to `Unwind.End` into the image, write the image's lengths, its inner prompts' included, the root frame's `release`, and the state suspended, move the params to the root's frame base with the handle above them, zero the slots above them up to the params' old end, and return to the resumer.

Rewind entry:

1. Replay the prologue without zeroing locals.
2. Reload the point's exit map values, the constants, and the register parameters still equal to their slots, and release each lent parameter the pad retained.
3. At a `RESUME`, push the call's prompt back: `Next`, `Tags`, and `Takes` from the call and the handle the resumer left in it, which it reloads as `Target`.
4. At a call, enter the callee frame's entry, the next record's `Record.Entry`, with the call's return address as its link; at a `SUSPEND`, load the delivered values from the frame base the resumer moved them to.

### Call convention

| State | Contract |
|---|---|
| X25 | frame base; caller-maintained and adjusted by `8·Base` around calls |
| X27 | address of the next record; prologue/epilogue step it by one record; exits store it to `Context.Next`, which Go reads as a count only through `Context.Level` and sets through `SetLevel`; `Call` compares it with `Context.Edge` (`SetEdge`) |
| X0/X1 results | up to `jit.Convention` (2) results, including i64; native-to-native i64 stays raw; a scalar returned under a `ref` result leaves as its boxed word; `compile.convention` applies the limit |
| X0/X1 arguments | up to `jit.Convention` parameters, including i64; each still has a boxed slot; a scalar argument to a `ref` parameter travels as that slot's boxed word |
| Go entry | loads X25/X27, reads argument slots, calls body, stores X24 to `Context.Budget`, then stages register results raw in `Context.Results` and writes no slot; `boxRegisters` boxes them into the frame as threaded `RETURN` would |

`Code.Native()` is the body at offset 0; `Code.Entry()` is the Go stub after the epilogue. i64 entry arguments are unboxed with `SBFX #0,#49`; a threaded caller whose slot holds a heap i64 ref declines native entry. OSR reads slots.

## Exits

| Kind | Taken at | Resumes native |
|---|---|---|
| `ExitDeopt` | failed check, `exit` terminator; `Exit.Class` is `ClassTrap` for a check the operation itself raises (zero divisor, index bounds), `ClassFallback` for an `exit` that `ssa.Terminator.Fallback` marks, else `ClassDeopt` | no |
| `ExitBridge` | an `exec`, a modelled operation the machine declines, or a native slow path of an operation the machine lowers | yes, unless denied or its handler traps |
| `ExitSafepoint` | loop header or native call when `Budget` is spent | yes, unless its tick runs threaded (Ticks) |
| `ExitRelease` | dropping a last reference | yes |
| `ExitCall` | `CALL` that cannot run natively, or a generic one (its callee a function, closure, or host function) | yes, unless the callee does not fit the stack, has another signature than a generic call's, or leaves by a trap, throw, or cancellation |
| `ExitBox` | a wide (> 49-bit) i64 at a store, slot return, call argument, `complete` terminator, or `box`; the box pass boxes each raw i64 result at its own state before `return` and `complete` | yes |
| `ExitSuspend` | a `suspend` whose image is not ready (Continuations) | yes |
| `ExitResume` | a `RESUME` or `RESUME_THROW` native code does not run: a `call` of `FormResume` with `Shape.Function` 0, which a generic `Call` with `Clauses` lowers, or the `Stub` of a native one | yes, unless the continuation passes or returns other values than the site's, or the body leaves by a trap, throw, or cancellation |

A deopt stub sits out of line after the next terminator that does not fall through, so the values its map names stay live only that far. Safepoint, release, box, call, and native slow-path bridge stubs follow the body; `exec` and declined-operation bridges and an `exit` terminator exit inline.

`jit.Kind.Resumes` owns the "Resumes native" column above; `compile.stub`/`function` and `arm64.Machine.Exit` all read it instead of comparing kinds themselves. A non-resuming exit's stub ends in `BRK` and skips the `X24` (`Budget`) reload, since native code never runs past it; it materializes the run's native activations outermost-first, with the prompt of each body a native `RESUME` started (Continuations), then continues threaded.

| Exit | Resume rule |
|---|---|
| Callout | A bridge of `STRING_CONCAT`, `STRING_NEW_UTF32`, `STRING_ENCODE_UTF32`, `ARRAY_NEW_DEFAULT`, `STRUCT_NEW_DEFAULT`, `ARRAY_SLICE`, `MAP_NEW_DEFAULT`, `REF_TEST` or `REF_CAST` is served by `engine.callout`: the op's own `Interpreter` helper (the one its threaded handler calls; for `REF_TEST` and `REF_CAST`, `testCallout` and `castCallout`, which `internal/codegen` renders in `interp/threaded.go` from the fragments of those handlers, so one template owns each test and cast rule) computes the result word from the operand words, an allocating one adds the object to the heap itself, and the word reaches native code through `Context.Results`; no scratch frame, operand retain, or handler run. The helper writes no operand count, so a panic (heap exhaustion, the op's own fault) deopts as a trap with every count unchanged and threaded code reports it. A `STRUCT_NEW_DEFAULT` or `ARRAY_NEW_DEFAULT` callout also fills the type's bin (Reserve). |
| Bridge | `engine.bridge` runs the op's threaded handler once in Go, then native resumes, for every op `bridgeable` admits. It denies a control transfer (the op writes `Branch`) and `ARRAY_NEW` (its declared two-operand arity does not cover the `1+count` it pops); their bridges deopt. An op with a host-view operand deopts before its handler runs: a view runs `Registry` conversions, which are host code. |
| Walker step | The slow path of `next` is a bridge of `RESUME`: a step the machine declines, and a map step its native path does not take (Maps, Walk). An array step (`next` with an array `Shape`) passes the handle checks of a map step, with a cursor of the array family, then bridges, with nothing written, when the heap slot the cursor's container names holds another representation than the `Shape`'s itab (a `HostArray` included, which `engine.next` then deopts) or when the position reached the length read at this step, so an append or a removal during the walk is seen as `Interpreter.arrayGet` sees it; otherwise it loads the element at the position as native `ARRAY_GET` does (a raw `i64`, a reference retained), delivers a pair's position as its `i32` index, and writes the position plus one and the state byte suspended. `engine.next` serves it with `Interpreter.advance`, the step threaded `RESUME` takes when it re-arms the handle: `Context.Results[0]` is the presence word, `Results[1:]` the element's values (`jit.Staged` words in all), and the end of the walk consumes the walker and releases the handle native code passed. A handle that cannot re-arm (another reference holds it, a host walker, a walker running or consumed) deopts (`ClassDeopt`) before any write, in native code or when `engine.next` finds it, so the recompile falls back at that `RESUME`. A panic in the step (heap exhaustion) deopts and is raised at the `RESUME`, as threaded code raises it. |
| Release | The stub stores the last ref in `Context.Results[0]`; interpreter owns reclamation, then native resumes. |
| Resume | `engine.reenter` serves it (Served calls) with a stand-in frame whose code is one handler, `Interpreter.resume` under a synthetic clause of the RESUME's width that takes `Exit.Tags`, the j-th at offset j+1, so `dispatch` stops at the width on a return and past it at a clause, never inside the handler. The results or the clause's params and handle stay at the frame base, and the clause's index, the tag count on a return, goes to `Context.Results[0]`. A tag outside the clause escapes the floor: the stand-in's prompt takes the `RESUME`'s own clause (`newClause`) and the materialized resumer's ip moves to the `RESUME`'s offset plus the stand-in's, so a capture and a retried search see threaded state. `engine.admits` declines, as a fallback, a continuation whose passed or returned values are not the site's (`Exit.Args`, `Exit.Returns`); a consumed, running, or non-continuation handle is served, and raises at the `RESUME` as threaded code does. Nothing is charged while the body's native code may still come (`policy.waits`). |
| Suspend | The stub stores the handle in `Context.Results[0]`; `engine.prepare` gives the image what native code writes only scalars beside, as `Interpreter.suspend` leaves it: `Unwind.Frames` frames, one per activation from the prompt's body root up, each running its activation's function through its own reference with that function's threaded code, `Unwind.Prompts` inner prompts, stack capacity up to `Unwind.End`, and, at the `SUSPEND`, the tag; at a `RESUME`'s pad, the inner prompt it pops gets the clause `newClause` decodes, its `site` naming that `RESUME`. A handle with another reference first moves its image to a new handle that the prompt's `Cont` then names, and becomes consumed with its other holders, as `Interpreter.suspend` leaves it; with no heap room for one, the prompt's `Tags` are cleared, so the search falls back there and threaded `SUSPEND` reports the failure. Native code then checks again and suspends. |
| Box | The stub stores the wide i64 in `Context.Results[0]`; interpreter boxes it there in place, then native resumes and loads the ref. |
| Trap | A bridge whose handler panics restores each heap operand to the count it saved before the attempt, then deopts; threaded code runs the op again and reports its trap. The declined attempt leaves only heap and count storage growth, stack slots above the frame, and the scratch frame changed: no admitted handler writes heap contents, allocates, or retains anything but its operands before its last panic point. A box trap deopts the same way. |
| Cast serve | `REF_TEST` and `REF_CAST` are callouts: `callouts` returns the result word (a callout that allocates calls `Heap.Add` itself), computed as threaded does. A `REF_CAST` miss panics, so the serve deopts as a trap and threaded code raises `ErrTypeMismatch`. It is priced `priceCast` (Prices). `arm64.Machine.cast` takes it only for an object the inline check cannot decide: the same itab with another declared type (a structurally equal type, or a struct that extends the target), a host view, or null. |
| Cast inline | `ref.test` and `ref.cast` to a reference type: a word that is no reference misses; a reference hits when its itab and its declared type pointer (`Struct`, `Array`, `Map`, `Function`, `Closure`) equal the target's, a typed array of a scalar element by itab alone; a `String` or `Error` target is decided by the itab alone; both to `any` hit for every word. |

A bridge or callout runs the opcode at its state's IP with the state's stack, so a bridge is admitted only when the opcode decoded at `Frame.IP` performs the exiting operation (`transform.Performs`: the operation's own `Code` for `exec`, else the opcode its table row models, of the same operand count, and with a matching `Shape.Index` type index for `OpStructNewDefault`, `OpArrayNewDefault`, `OpRefTest` and `OpRefCast`); otherwise lowering fails with `compile.ErrInlined`. Code inlined by `InlinePass` (`pass-system.md`) carries its caller's `CALL` state, so an operation the machine declines would fail this way. `compile.Compile` then compiles the unit once more without the inline pass; that is its only retry.

A bridge receives its lowered `SSA Args` through `Exit.Pops`, which for every admitted op are exactly the operands its handler pops; it uses a scratch stack and leaves native registers untouched. The bridge retains every ref operand for the handler, so none reaches zero during an attempt; a boxed wide i64 is a fresh heap value the handler owns. After a completed handler, the bridge releases its retain of each operand the op adopts (`transform.Adopts`: the stored value of a heap write with no result, and the operand a `ref.cast` to a reference yields again; a cast that unboxes a scalar adopts nothing), since native code handed the op that operand's own reference; native code releases the other operands it owns. Result words are unboxed per kind; a heap-boxed i64 result is consumed into a raw word. The materializer retains borrowed refs.

### Reserve

`STRUCT_NEW_DEFAULT` and `ARRAY_NEW_DEFAULT` take their object from a tcache instead of exiting. `interp.tcache` holds, per type index and size, default structs or arrays it built ahead (`types.NewStruct` or `newArrayDefault`, then `Heap.Add`, count 1) as boxed refs in a Go array; its `jit.Bin` entry publishes the array base, the count `N`, and, for an array type, the length `Len` of every array it holds, in `Context.Bins`. A type has `jit.Sizes` (8) bins at `Bins[type*Sizes + size]`: an array's size is its length below `Sizes-1` and `Sizes-1` from there up, so size `c` below the last holds arrays of length `c` only, and the last holds arrays of one exact length at or past `Sizes-1`. A struct uses size 0.

| Step | Owner | Rule |
|---|---|---|
| fast path | `arm64.Machine` | the bin is the type's entry plus the length's size, computed with an unsigned compare so a negative length lands in the last size; `N == 0` takes the callout exit, and so does an `ARRAY_NEW_DEFAULT` whose runtime length is not `Len`, a negative or huge one always (threaded code then raises its own fault); else `N--` and the result is `Refs[N]`. Native code writes no Go pointer and no count: the bin's count becomes the result's. |
| slow path | `engine.callout` | After serving the op, `tcache.fill` handles the miss. A bin's first miss in an entry only arms it, so a call that allocates once builds nothing ahead. The next builds as many as the last entry used less the two misses served (used is taken plus missed), at most 1024, each array of the requested length, and nothing when those two covered it; a type with no history builds 16, and a miss after a covered one does too, and each later miss in the entry doubles that, up to 1024. A fill builds at most half the heap's headroom before a collection (`target` less the live count), so neither it nor the program's own allocations after it trigger one early; the entry is republished. Only the last size can hold another length: `tcache.fill` returns it first, and when the length changes a second time in an entry, the bin alternates and stops caching until `tcache.flush`, so each of its allocations costs the callout alone. Lengths below the last size each keep their own bin, so a type allocated at several short lengths stays native. An array longer than 4096 elements is not cached. A fill that exhausts the heap stops early without failing. |
| exhaustion | `Heap.Add`, through `Hooks.Exhaust` | At the heap limit, `tcache.flush` returns every cached ref and the allocation retries once; a second failure raises `ErrHeapExhausted` as in threaded code. |
| flush | `engine.run`, `engine.enter`, `Run` | Native code's return to the interpreter at depth 0, whether it returned, exited, or carries a fault to re-raise, runs `tcache.flush` when a miss has armed or filled a type: one field check otherwise, with no `defer`, which cost every entry. `Run` flushes once more as it returns, since `dispatch` recovers a panic that skipped that return. It returns every unused ref through `Interpreter.undo`, which frees the slot without finalize or a refs walk and keeps the object, an array included, for the next fill, since no one could hold it; it disarms every type. |

A batch is stored so native code takes its lowest address first, so a single-type program leaves the heap threaded would. With several types, unused refs can sit below taken ones: their slots return to `free` and `HeapLen` can read higher than threaded code's.

### Maps

`arm64.Machine` serves `MAP_LEN`, `MAP_GET`, `MAP_LOOKUP`, `MAP_SET`, and `MAP_DELETE` over the table of a `types.Map` keyed by `i1`, `i8`, `i32`, `i64`, `f32`, `f64`, `string`, or `any` (`memory-model.md`, Map Storage). Every key kind is served; the rare keys bridge (Bridges below), and a map of another reference type stays in the interpreter. It mirrors `Load`, `Store`, and `Delete` step for step, so a table that native and Go code both mutate equals the table Go alone would produce.

| Concern | Contract |
|---|---|
| Guard | `Translate` guards the map operand of an operation only when `ssa.Shape.Serves` accepts it, the one test the lowering applies too: a map keyed by `i1`, `i8`, `i32`, `i64`, `f32`, `f64`, a reference, or `any`, an operand in the key kind's register class (an `f32` map takes only an `f32` operand, an `f64` map only an `f64`, a reference map only a reference, an `any` map an operand of every kind), and an element or value that is not an `i64`. A map of a reference type other than `string` gets no guard (`Translate` skips it), because the guard compares only kinds and a `string` map and a `[]i32` map share `KindRef`; native code serves only `String` keys, so a guard that admits either map is sound. An `any` map has `KeyKind` `KindAny`, so its guard tells it from a `string` map and from every scalar-keyed map. `guard.shape` checks the heap slot holds a `*types.Map` (the itab), then loads the two bytes of `MapType.KeyKind` and `ElemKind` with one `LDRH` and compares them with the guarded key and element kinds, since one `*types.Map` serves every key and element type. Any other representation (a host view, another key kind, or another element kind) deopts. A refuted offset gets no guard, and an operation `Serves` rejects keeps the interpreter's bridge with no guard. |
| Layout | `jit.OffsetMapTyp`, `OffsetMapTypeKinds`, and `OffsetMapZero` are constant offsets; the table fields are `jit.OffsetMap*` vars taken from reflection. `TestHeap_Layout` pins every one; `jit.SlotFull`, `jit.SlotDead`, and `jit.MapHash` name the control bytes and the hash multiplier. |
| Key word | an `i64` is its register, and a wide one (outside the inline range, which the table holds as a map-owned `I64` cell) is matched by value without allocating: `SBFX` of the low `VBits` bits and `CMP` against the word separate the two, and a wide operand's key has the value as its base hash (the digest of a stored cell), the reserved tag `111` as its word (which no table word equals, so no raw register value can collide with a reference word), the value as its `ptr`, and the size -2; the probe's content check then hits a full slot of the same tag whose word is a reference to an `I64` cell (itab check, then the data word) of that value, as a `String` key hits by bytes. `MAP_GET`, `MAP_LOOKUP`, `MAP_DELETE` and a `MAP_SET` that replaces the value of a hit never bridge or allocate; a delete releases the stored key (a cell when wide, skipped when inline) before the removed value, and a `MAP_SET` that misses with a wide key bridges before the table is touched, since the stored key needs a cell the interpreter makes; an `i32` zero-extends; an `i8` keeps its low byte; an `i1` is 0 or 1; an `f32` or `f64` is its bits (`FMOV`, `f32` zero-extended) with `-0` folded into the word of `+0` (`TST` of the bits below the sign, `CSEL` to `XZR`). A float first runs `FCMP key, key` and `B.VS` to a `nan` label, since a `NaN` never hits: a `MAP_GET`, `MAP_LOOKUP`, or `MAP_DELETE` ends there as a miss (the map's `Zero`, flag 0, or no change), and a `MAP_SET` bridges to the interpreter before it touches the table, because each `NaN` store appends an entry. The operand's static type must be the key kind's register class, else the operation bridges. In an `any` map the word is what `Map.resolve` makes of the boxed value: an `i8` or `i32` retags to an `i32` carrying its payload (`SXTB`/`UXTW`, then `ORR` the `i32` tag), and an `i1` to an `i32` of 0 or 1 (`CSET`, then `ORR`), so every nonzero `i1` payload is one key, an inline `i64` is its payload under the `i64` tag after the wide check above, an `f32` is its bits under the `f32` tag with `-0` folded, and an `f64` is as in an `f64` map. An operand of kind `ref` is a boxed value of unknown kind and dispatches on its tag (tag minus the `i32` tag: 0, 1 an `i32` or `i8` to retag; 2 an `i1`, whose nonzero payload folds to 1 before the retag; -1 a reference; -2 an inline `i64`, itself; -3 an `f32`, which bridges; anything else an `f64`, tested for `NaN` and `-0` on the word shifted left once). A reference is null (bridges), a `String` (word itself, base `String.Hash`, content compared in the probe), an `I64` cell of a wide value (word itself, base and `ptr` the value, size -2, so an identical cell hits by word and an equal one by value), an `I64` cell of an inline value (bridges), or any other reference (word and base the reference word, identity). The key's size register starts at -1; a `String` gives it a length and a wide `I64` cell -2. A reference key of a `string` map must be a `String`: `expectRef`, then the heap slot's itab must be `String`'s, and a scalar word, null, or any other reference branches to the operation's bridge exit before the table is touched, so the interpreter raises the type mismatch `Map.Accepts` does. The key word is the reference word itself, and the base hash is the inline `String.Hash`: the bytes load through the string's data pointer and size, and every load stays inside the string (the tail loads back up from its end). It mixes the process `types.Hashkey()`, an immediate at lowering time, with `types.HashMix0` and `HashMix1`, and `FuzzStringHashParity` checks the home slot and control tag it yields against `String.Hash` under four table seeds. A constant `String` key (in a `string` or `any` map) takes its hash from `transform.Object.String` through `Site.Object` as an immediate, with no type check; its word, pointer, and size are the dynamic path's. |
| Probe | the hash is `(key ^ seed) * MapHash`; from the home slot `hash >> shift & mask`, linear: an empty control byte misses, a slot whose control byte is the tag `SlotFull \| hash >> (shift-7) & 0x7F` and whose key word equals the key hits, any other slot continues. A `String` key adds a content check on a tag hit whose word differs (an `any` map first skips it when the size is -1, so a key that is no `String` matches by word alone): the slot word must be a reference to a `String` of the same size and bytes (`strcmp`, the routine `string.eq` uses), else the probe continues; a map of another reference type may hold any reference, so the slot is checked. A wide `i64` key (size -2) instead requires the slot word to reference an `I64` cell of its value (see Key word). |
| Get | a hit loads the value word; a miss yields the map's `Zero`. A reference element is retained either way, and the key stays the walker's to release. `MAP_LOOKUP` adds the presence flag. An `i64` element bridges, since its word may reference a heap-promoted value. |
| Set | a hit replaces the value word. A miss takes the first dead slot the probe passed, else the empty slot that ended it, and needs `(used+1)*4 <= (mask+1)*3`, room in `order`: it writes the tag, the key and value words, `order[used]`, and `pos[slot]`, then raises `used` and `count`, and a reference operand gains the reference the map now holds (`retain` of the key word, which skips a scalar word at run time; the walker releases the caller's), which a hit never does. When `order` is full, nothing is written and the operation bridges, so Go's `set` rehashes; a delete-and-insert churn therefore bridges once per refill of the order. The value word is adopted; an element of reference or `i64` kind releases the word replaced. An `i64` value bridges, since boxing it may exit. |
| Delete | a hit marks the slot dead and lowers `count`, leaving the key and value words, and releases, in `Map.Delete`'s order, the stored key of a `string`, `i64`, or `any` map (`release` skips an inline word) and then the removed word of a reference or `i64` element. `MAP_DELETE` adopts its key, so an operation on a reference operand ends, on a hit or a miss, releasing the incoming key. |
| Bridges | A `MAP_SET` that inserts a wide `i64` operand or an `I64` cell key (the table word is a map-owned cell that `own` may copy), an `I64` cell of an inline value, a null key (so `rc[0]` stays in parity with the handler), an `f32` boxed in an `any` value, a non-`String` key of a `string` map (`Accepts` traps), a `NaN` key on `MAP_SET`, and an insert that must rehash all bridge before the table is touched. |
| Walk | native code writes only control bytes, slot words, `order` and `pos` words, `count`, and `used`, never `gen`, `epoch`, or a slice header, so a running `map.iter` sees native writes as it sees Go's. A walker step (`next` with a map `Shape`) mirrors `MapIterator.Next` and `cursor.next`: a handle that is not the only reference to a continuation of the walker layout (`transform.Continuation`), fresh or suspended, with a cursor of the map family, deopts; a finished walk, another `gen` (a clear), an epoch with a next one (a rehash since the last step), a map of other key or element kinds (one `LDRH`, as the guard), and the end of the order take the slow path (Exits, Walker step) with nothing written. Otherwise it scans `order[pos:used]` for a full slot whose `pos` points back, loads the key and value at the shape's kinds (an `i8` key sign-extended from its table byte, an `i64` raw, from its `I64` cell when wide), writes the iterator's position and flags and the state byte suspended, and retains a reference key and value. `jit.OffsetIterator*`, `OffsetEpochNext`, and `OffsetMapGen` come from reflection; `TestHeap_Layout` pins them. |

`MAP_NEW_DEFAULT` is a callout served by `Interpreter.newMapDefault`, the helper the threaded handler calls. `MAP_CLEAR` and the `MAP_SET` slow path are bridges: the threaded handler is their one implementation.

### Exit policy

`interp.engine.settle` gives every exit outcome one `jit.Class`; the class decides what the exit costs the code. A `ClassRuntime` exit is served and native code resumes; its price is its producer's (`price*` in `interp/jit.go`), charged through `Ledger.Charge`.

| Outcome | Class | Cost |
|---|---|---|
| served bridge or box | runtime | `priceBridge` |
| served callout or walker step | runtime | `priceCallout`; `priceCast` for `REF_TEST` and `REF_CAST` |
| served `ExitSuspend` | runtime | `priceCallout`, charged without refusal: at a pad the activations above have unwound, so the suspension cannot fall back |
| release | runtime | `priceRelease` |
| served `ExitCall` | runtime | `priceCall`; nothing while the callee has no code but may still compile (`pending`), which a host function never does |
| `ExitDeopt` with `ClassTrap`; a bridge or box whose handler panicked; a denied control-transfer bridge (`THROW`, `UNREACHABLE`); a cancelled safepoint; a safepoint whose tick runs threaded; an `ExitCall` under a hook; a trap, throw, or cancellation in a served call's callee | trap | none |
| `ExitDeopt` with `ClassFallback` (`exit` at an instruction the translator declines or at a `RETURN_CALL` to a function outside the translation's members, `ssa.Terminator.Fallback`); a bridge the interpreter declines without running (`ARRAY_NEW`, a host-view operand, no free frame); an `ExitCall` not served (no room, another signature than a generic call's); an `ExitResume` not served (no room, other values than the site's) | fallback | `priceFallback`; nothing is refuted or recorded; nothing for a fallback at a `RESUME` whose body's native code may still come (`policy.warming`): a fresh body whose function is `pending`, or an image a frame of which runs a `pending` function; nothing for a fallback at a `SUSPEND` of code with a rewind entry past it, which takes the suspension natively once every activation up to its prompt is native |
| `ExitDeopt` with `ClassDeopt` (guards, `exit` at a cold dynamic `CALL`) | deopt | refutation |

| Rule | Contract |
|---|---|
| Ledger | Per Go-entered address (`policy.ledgers`, charged through `policy.ledger`) and per OSR site, in work units (`Budget`'s back edges, calls, returns), credited on every exit and return. `Charge` adds an exit's price (bridge 2.4, callout 1.75, a served `ExitSuspend` included, cast serve 1.2, release 0.75, call 3.5 units, and a fallback its price in Prices; a deopt and a trap are not charged) and reports whether debt ≤ 64 units; credit is floored at −64 units. A bridge, callout, box, call, or served `RESUME` (at the call's price) is charged before it is served; a refusal deopts (replaying a call) and invalidates the run's code. A release cannot deopt: its charge takes effect at the next bridge or call. |
| Prices | Time one served exit adds over threaded code (bridge ~53 ns, release ~17 ns, call ~76 ns, fallback ~155 ns at call depth 2, 74 ns at depth 1 and 237 ns at depth 3 (deopt, materialization and threaded continuation of a tail call to a non-member, native entry and loop saving cancelled) on the reference arm64 machine; a callout 0.75 of a bridge measured side by side; a cast serve 0.5 of a bridge, 22–24 ns against 44–47 ns for a `MAP_CLEAR` bridge, each the native loop's time per served exit over a loop without the op less the threaded op's own time, interleaved with threaded, 16 rounds, an inner loop crediting the ledger so every iteration serves) divided by native time saved per work unit (~22 ns in exiting kernels); `priceFallback` is 7.2 units, from a first measurement of 158 ns at call depth 1. A later interleaved measurement gave 74, 155 and 237 ns at depths 1, 2 and 3 (3.4, 7.1 and 10.8 units). Those values bracket the price, so it is kept. |
| Fallback | A `ClassFallback` exit is a permanent condition, not a failed speculation: it is charged `priceFallback` and judges nothing, so no feedback moves and the generation does not change. A bridge that declines pays this alone, never `priceBridge` with it. A fallback in a native callee is charged to the run's ledger, which that callee's work is credited to as well, as a bridge or call there is; a refusal invalidates the callee's code in place, not the run's. A refusal invalidates the code through the same rule as any ledger refusal: a tier whose feedback did not move fails, a site is disabled. |
| Deopt | An `ExitDeopt` of `ClassDeopt` records its site in its frame's function's `transform.Profile.Refuted` (`feedback.record`). It is judged against the code that took it: the run's own code, or a native callee's still-published code, invalidated in place. That code is invalidated at once when its feedback moved since it was built, else on the `tolerance` (8)th refutation. |
| Generic site | The translator emits no container `guard.shape` at a refuted offset: the op bridges. Call sites become generic through `Callees` (replay records the new callee). |
| Oscillation | Feedback per address is monotone and finite (each change publishes a new `Profile` at the next generation, copy on write) (call sites unset → callee → mixed; refuted sites only added); an invalidation either consumes a feedback step or fails the tier. An OSR site whose feedback moved re-arms (resubmits) instead of disabling, and each re-arm counts toward `tolerance`. |

`Exit.Lent` slots are retained when a callee is materialized or the interpreter runs an ExitCall; `Exit.Kept` slots (owned arguments to borrowed parameters, which native code releases after the call) are retained for a served call and released again if its caller never resumes. `Exit.Target` locates the callee value of a closure call or a generic call: the interpreter pushes it, and the materialized callee frame runs through it with its upvals. At a native `RESUME`'s call site it locates the handle the body's prompt owns instead (ARM64 activation, Resume). `Exit.Args` is the argument count of every `ExitCall`; `Exit.Returns` are the kinds a generic call reads back from slots. An `ExitResume`'s `Target` is the handle, `Args` the values below it, `Returns` the body's return kinds, `Tags` the clause bits native code reads, `Code` `RESUME` or `RESUME_THROW`, its frame's `ip` the instruction's own, and its stack the operands below the instruction's; `Kept` are a native `RESUME`'s, as a call's.

### Served calls

`engine.reenter` serves an `ExitCall` or an `ExitResume` while its native caller stays suspended:

| Concern | Rule |
|---|---|
| Frames | The caller's activations keep frame slots from the run's start; a stand-in frame for the innermost runs only its exact-code `CALL` (code cut past it), so `Interpreter.dispatch` stops when the callee returns to it. The suspended slots stay stale until materialization, so the frames a caught `Error` records (`Interpreter.trace`) take each suspended activation's call site from its `Records` entry (`engine.spans`); a Go entry moves its caller's ip past the `CALL` before native code runs. |
| Handlers | `Interpreter.floor` hides the suspended slots from every handler and prompt search; a panic not caught above it re-panics from `dispatch` to `reenter`. |
| Native entries | Start at `Context.Level` = the suspended depth (`engine.depth`), on the same native stack below the suspended frames. A nested activation that deopts abandons the stack only back to where its entry started (`State.Abandon`), so later nested entries never overwrite the suspended frames; `Records` bounds the total depth, and no entry starts once they are full. `Context.Edge` caps native calls at the lesser of `Records` and the interpreter frames left. A Go entry above depth 0 releases its borrowed parameters itself after it returns, since `return` releases them only at depth 1. |
| State | `jit.State`, `Context.Edge`, `engine.depth`, `Interpreter.floor`, and the interpreter frame the stand-in replaces (`fr`, `fp`, `sp`, `frames[at]`) are saved before and restored before native code resumes, and `engine.spans` holds the suspended span while the call runs (a nested entry changes only a few `State` words, since it starts at `nsp`, below the suspended register file and frames; a failed call restores `jit.State`, `engine.depth`, and `Interpreter.floor`; the next entry sets `Edge` again); the nested run spends the caller's `Budget`. |
| Hook | Under `WithHook` no call or `RESUME` is served: the suspended callers' frame slots stay unmaterialized below the floor, where a hook would read them. The exit deopts and replays the instruction. |
| Callee | A generic call has `Exit.Callee` 0: the interpreter resolves its `Target` value (`target`) to a function, closure, or host function whose parameter count is `Exit.Args` and whose return kinds are `Exit.Returns`, a host function's address being its own ref; any other callee deopts and replays the call. The stand-in frame's `CALL` runs the host function's `Fn` threaded, so a host callee follows every rule of this table; one whose `Fn` returns a tag suspends at that `CALL`, whose search escapes the floor (Leaving), so its native callers are materialized and continue threaded. `policy.see` records a host callee as its signature alone, so its site stays generic. |
| Results | Register results are unboxed into `Context.Results`, a `ref` result kept as its boxed word whatever kind it holds; slot results stay at the callee frame base. A served `RESUME`'s stand-in in `engine.spans` reports its `RESUME`'s offset plus its own ip to `Interpreter.trace` (Exits, Resume). |
| Leaving | A cancellation materializes the caller under the callee's live frames and continues threaded; an `escape`, a throw whose handler search stopped at the floor or a suspension no prompt above the floor takes, since a native `RESUME` below it may hold the prompt that does, runs its `retry` over them: the raise again, or the suspension, which changes nothing before its search succeeds, so a continuation captured there holds the materialized frames as threaded ones; any other panic, a retry's included, materializes them and re-panics after the entering call returns from native code. None refutes the caller. A host call's floor (`Interpreter.nest`) pins the prompts below it, and the nested `Invoke` or `Resume` above it is a root prompt that takes every tag, so a suspension inside a host call returns to that host function and never reaches the floor. |

## Ticks

A native safepoint is the interpreter's tick (`WithTick`) when the interpreter has `WithHook` or `WithFuel`; otherwise it comes every `budget` (2^16) work units, and a `WithProfiler` interpreter samples it.

| Concern | Contract |
|---|---|
| Quota | `engine.quota` work units (Exit policy, Ledger) per safepoint: `tick` with a hook or fuel, else `budget`. |
| Fuel, profiler | The safepoint charges one tick of fuel, if any, (`Interpreter.burn`), samples the innermost activation's `(address, ip)` (`Interpreter.sample`), and resumes; nothing materializes. |
| Hook, or fuel spent | The safepoint deopts every native activation, points each materialized frame at its observed threaded code where its ip has a handler (`engine.rethread`), and parks the innermost frame with a tick due (`Interpreter.due`). `dispatch` runs `Interpreter.safepoint` before the next instruction: the hook reads and writes the state threaded code would have, and its error or `ErrFuelExhausted` returns from `Run` as is. A loop header's observer re-enters native code. |
| Fuel bound | `WithFuel(F)` gives ⌈F/T⌉ ticks (T = `tick`). Native code runs at most (ticks + 1)·T work units, plus returns past the last check (at most the native depth). A work unit executes at least one bytecode instruction and at most the longest loop-free bytecode path between budget points, so native code can execute more instructions than threaded code for the same fuel. |
| Hook rate | One hook call per T native work units, against one per T threaded instructions. |

## Cache and tiers

| Concern | Contract |
|---|---|
| Publish | Non-OSR code replaces only a lower tier at an address; OSR code installs once at `(address, ip)`. Non-OSR code writes its rewind entries into its address's `Context.Resumes` pairs, claiming a free pair for an `ip` the address has none for, while one is free. |
| Invalidate | `Invalidate`/`InvalidateAt` unpublish; invalidated code remains discoverable until safe to reclaim. |
| Reclaim | Quiescent-state: each invalidation stamps its code with the next cache epoch. Each interpreter attaches a `jit.Reader`, which publishes the epoch it observed at a quiescent point — `Run` end, or an OSR site's drain cadence at native depth 0 — with no atomic read-modify-write and a store only when the epoch moved, never per entry; `Reclaim` runs there and frees every code whose epoch all attached readers have observed. An idle interpreter, Pool members included, holds code invalidated since its last quiescent point until it runs again or closes. Entry re-checks a cached code's `Invalidated`. An exit finds its code through the reader, which remembers the last code it found until its next quiescent point: no code it holds is freed before then, so the range still names it. |
| Promotion | Baseline entries count calls; a live Baseline reaching its promotion threshold (`graduate`, raised by back-off) queues Optimized. Optimized/OSR entries do not count. |
| Failure | Code is invalidated by its exit policy (Exits). A compile failure, or an invalidation, is permanent only when no profile it read moved (`jit.Code.Deps`; a failed compile has no code, so only its root's generation counts). |
| Async | `compile.Queue` compiles one unit per address; its workers start at the first `Submit`; publication is drained at the next call, OSR observation or entry, start of a fresh continuation body (Continuations), or safepoint. `Close` discards units no worker started and does not wait: a worker still compiling frees that code. |
| Pool | `Pool` shares `Cache`, `Queue`, module data, the Baseline promotion candidate list, each address's CALL count, and each OSR/entry site's count until it submits, so a pooled workload compiles after about `t` entries in total. Each interpreter keeps its own `jit.Context`, feedback, graduate entries, refutations, ledgers, failure marks, and a submitted site's cadence. A pooled interpreter whose entries reach the graduate threshold requests Optimized even if a different interpreter drained its Baseline job. A pooled interpreter whose deopts refute shared code invalidates it for the pool and blocks only its own tier. |

## OSR

Every loop header, including module code, has an observer; module code also has one at ip 0, whether or not it has loops. Each site fixes its threshold and cadence when the JIT wakes (Entries table); an automatic re-arm raises the threshold (Policy). Past the threshold it retries submission and looks up `Cache.CodeAt` at its cadence; a resolved site drains on every entry, as a Go-entered `CALL` does, so a callee or a `RESUME`'s body reached only from its native code tiers up as soon as its compile finishes, and quiesces at its cadence. Compile failure, or an invalidation whose feedback has not moved, restores the threaded handler and disables the site; an invalidation whose feedback moved re-arms it (Exit policy).

Loop-free code reaches no safepoint, so its ip-0 site drains on every entry and declines an already-cancelled Run, leaving threaded code to report it. Its threshold floor of 2 keeps a module run once from compiling ahead of its callees.

Module code with loops reaches a safepoint at each header, so its ip-0 site does not decline a cancelled Run. Its submit waits until every header site of the address has published, failed, or been disabled (`resolved`), so it never takes the address's one queue slot ahead of them; it polls at the headers' cadence. A header at ip 0 is observed once, as a header.

`compile.Lower` rejects an OSR unit rooted at ip 0 of code with loops when a bridge or box exit lies outside every loop: its only gain is the prefix's dispatch, which a Go round trip outweighs. The rejected unit's site is disabled; its header sites keep entering.

Entry reuses the current frame (`FB = bp`, `Context.Level` = `engine.depth`); exits rewrite it in place. Materialized frames finish threaded execution without observers.

## Limits

- OSR block 0 does not accept i64 parameters.
- i64 results use X0/X1 only for one or two results; wider result sets stay boxed.
- A wide (>49-bit) i64 takes `ExitBox` at the sites listed in Exits above.
- Container lowering requires `guard.shape`; null or mismatched representation deopts.
- Bridges resume except the denied ops in Exits (above). The `ExitDeopt` of a `RETURN_CALL` to a non-member does not resume.
- A map or array walker's `RESUME` steps in native code (Maps, Walk; Exits, Walker step), a string walker's only through its slow path. A native `RESUME` (Continuations) starts a fresh body of a plain function the unit's own `CONT_NEW` made, and rewinds a suspended one, inner prompts included; a threaded `RESUME` or the host root starts a fresh plain-function body that borrows no param and suspends only tags its prompt delivers in its native code (Continuations, Start from Go), and restores a suspended one threaded; the interpreter serves (`ExitResume`) an image a frame of which has no rewind entry, an inner prompt whose body root frame runs another function than its `RESUME`'s native body or no reference of its own, or a host body's, a host or closure body, a body that borrows a param and suspends a tag a clause takes, a body of a known continuation type alone, and every `RESUME_THROW`; a `RESUME` of a handle of no known type, or of a served body with an `i64` return, falls back. A native `SUSPEND` switches to the innermost prompt that takes its tag, past native prompts that do not, through activations each entered at a resume point, re-arming a handle with one reference and moving a shared one's image to a new handle `ExitSuspend` allocates; a suspension to a prompt that takes but does not deliver its tag, from an OSR unit, across a Go entry or a closure or generic call, and every other suspension runs threaded. An inner prompt's handle may have other references: the image takes it as threaded `suspend` does. A function suspended at more than `jit.Rewinds` offsets rewinds threaded at the others.
- A catch block never runs natively: the interpreter runs it after the deopt.
- A host callee is recorded as its signature alone, never as a function address, so a dynamic `CALL` site of a host function stays generic and is served through `engine.reenter`; the callee is never compiled or speculated.
- A hoisted `guard.shape` deopts at its loop header's state, an offset no op guards: its refutation falls back to the `tolerance` count instead of a generic site.
- A `guard.bounds` (bounds-check elimination, `pass-system.md`) deopts at its loop header's state; that offset in `Refuted` makes the recompile keep the loop's bounds checks.

## Metrics

`WithProfiler` exposes `vm_jit_compiles_total{tier,outcome}`, `vm_jit_entries_total{tier}`, and `vm_jit_exits_total{kind}`.

## Related

- `architecture.md`
- `value-representation.md`
- `memory-model.md`
- `instruction-set.md`
- `testing.md`
- `jit-lessons.md`

<!-- /coderabbit-ai-generated:v1 -->
