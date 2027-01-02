# Pass System

Owns analysis caching, the SSA and bytecode transforms, and optimization composition, for contributors who write or change a pass.

## Model

```text
analysis  IR → cached facts
transform IR → mutation
pipeline   ordered transforms + invalidation
```

An analysis is a `pass.Analysis` variable, and `pass.Manager.Get` returns its result for a unit, cached; `pass.Pipeline` runs passes in order, invalidates between them, and is itself a pass. Analyses `MUST NOT` mutate IR. A pass returns what it preserved: `pass.All` when it changed nothing, `pass.CFG` when it kept every block, its id, and the edges, and `pass.None` otherwise. An analysis that depends on nothing else is marked `CFG`, gets only analyses so marked, and survives `pass.CFG`. An error preserves nothing, because an in-place transform may have partially mutated IR.

`internal/ssa` declares the analyses of a function: `Order`, `Dominance`, `Loops`, `Definitions` and `Incoming`. `Order`, `Dominance` and `Loops` are marked `CFG`. One manager serves one unit while it is worked on. A pass reads its analyses, builds a new function, and ends with `replace`, which puts it in place and compares the two graphs to report `pass.CFG` or `pass.None`: a rebuild may renumber blocks, so no pass claims `pass.CFG` itself.

## Standard pipelines

`internal/transform` `O1`, `O2`, and `O3` define the SSA pass order once. `optimize.O1`–`O3` use them directly; `optimize.O3` also inlines (see Inlining under SSA). The JIT runs `InlinePass`, then `Speculate` (simplify, forward, CSE, the speculative `PromotePass`, fold, LICM), then `BCEPass`, `KeyPass`, and `BoxPass`. Lowering needs no dead code removed, so the JIT pipeline has no DCE.

## Layers

| Layer | Owns |
|---|---|
| `internal/transform` | bytecode↔SSA conversion and SSA transforms; not public |
| `optimize` | user-facing optimization levels and program-level pass extension (`Optimizer.Add`) |
| `pass` | pipeline infrastructure |

## SSA

Each pass owns one policy. Current passes include folding, simplification, promotion, forwarding, CSE, type-test splitting, LICM, bounds-check elimination, DCE, inlining, and state stripping.

`box` (`ssa.OpBox`) is its one scalar argument as an owned boxed reference; a wide i64 becomes a fresh heap cell with count 1. Translation inserts it on an edge whose successor takes a `ref` where the block holds a scalar, because facts of differing kinds join as an owned `ref`. It writes the heap, so CSE and LICM never merge or hoist two boxes. `int.narrow` (`ssa.OpIntNarrow`) is an `i1`, `i8`, or `i32` as a place declared another of the three holds it (`value-representation.md`). Translation inserts it before each such store, call, and return, so every pass sees a value of the type of its place. `transform.SSAPass` has no opcode for it: a local of the result's type, or the place that takes the result, converts the value.

Every stack-code value is already boxed, so `transform.SSAPass` emits a `box` as its argument, and emits `ref.test` and `ref.cast` with their type operand.

Promotion (`PromotePass`) turns the entry frame's locals into SSA values: block params carry a stored slot across joins, and a load aliases the reaching value. A declared scalar slot promotes always. A static compile (`O3`, the ahead-of-time optimizer) promotes nothing else, since it has no deopt. The speculative pass (`NewSpeculativePromotePass`, which `transform.Speculate`, the JIT's pipeline, runs in its place) also promotes an `any` slot as one scalar kind k:

- **Eligibility.** Every store gives the slot a k value, or, with no store, every load is cast to k. A speculative pass also leaves an `any` slot nothing loads unpromoted: it would read the entry word as k unguarded, which a host function reading the local would see. A narrow k (`i1`, `i8`, `i32`) also needs every stored value to carry the exact tag of its type (`exactness`; a checked-arithmetic result does).
- **Loads.** Each load is the raw k value: its `ref.retain`, `ref.release`, `ref.test` (folded to a constant by `FoldPass`), and `ref.cast` (folded to the value) vanish, and a deopt state's operand that names it is not owned. Every other use of a load must be a state operand, a store argument, a return value, or a call argument, which lowering boxes where a ref is expected; any other use, or a load passed twice to one call, excludes the slot.
- **Call arguments.** Promotion boxes a call argument itself: an `ssa.OpBox` of the raw scalar, taken at the call's state, which then holds the box as an owned operand, so a wide i64 is a cell the caller owns. A box the callee's parameter adopts has no release; a box for a borrowed parameter is released once after the call, whether the call's state held the load owned or lent.
- **Entry.** The entry word is read once at block 0 and guarded by `guard.kind` at the entry state, only when a load or a join reads it before a store. The guard admits only an inline word of the kind, so a slot holding a heap cell, a wide i64's or a host-allocated scalar one, deopts once and stays unpromoted: a cell's reference is an address, not the raw value the slot would be read as. A state omits a local no store has reached, because its slot keeps the entry word, which the return that releases the slot accounts for. A stored local is named even when it holds the entry value again: a host call or a suspension before may have written another value to its slot.
- **Stored refs.** A store of a block param, used only by that store and by states, in a block that stores it before any other operation, makes the param the scalar kind when every incoming edge passes either a `box` of a k scalar or another ref from a predecessor whose terminator has that one edge (its other edges would run the guard too). An edge's `box` is dropped; another ref gets, at the end of its predecessor, `guard.kind` and the `ref.release` the store would have made, under the store's state with that ref as its owned top of stack, so the deopt resumes the store, which adopts it. A store of any other ref gets the guard and release at the store.
- **Refutation.** Each guard is keyed in `Profile.Refuted` by its state's offset: the function's entry offset for the entry guard, the store's for a stored ref. An offset the profile holds as refuted leaves the slot unpromoted, so a failed guess deopts once. The entry offset is shared with every other guard there, so another refuted guard at it also skips promotion, which costs performance only.

Forwarding (`ForwardPass`) replaces a load of a slot by the value an earlier load read from it, or an earlier store wrote to it, along the dominator tree while nothing may write the slot and the types are equal; a stored i64 is not forwarded, because its load is guarded. A stored reference is forwarded only in `Speculate`: the slot owns it and a later load borrows it under the same rules, but `O3` would home the value in a second local beside the slot, where native code holds it in a register. A value held for a local is dropped at a `call` and the next load reads the slot again: a load is cheaper than a value kept live, and so spilled, across the call.

Folding (`FoldPass`) evaluates pure operations on constants and reduces integer identities:

- It decides `ref.test` and `ref.cast` of a scalar, by the cast rule (`instruction-set.md`, `REF_TEST`), only when the value's stack-code tag is exactly its type's kind (`exactness` in `fold.go`): `ref.test` folds to a constant, `ref.cast` to the value for its own type only. Exactness always holds for `i64`, `f32`, and `f64`. For `i1`, `i8`, and `i32`, which share a representation, it holds only for a const, a `ref.cast` to its own kind, a `guard.kind`, an integer arithmetic, shift, or compare result, a bitwise result whose operands are both exact and of one type, or a block param every incoming edge feeds such a value of its type. Any other narrow value (a load, an entry param) keeps both.
- A block param that every surviving edge feeds the same constant is that constant; a block a retreating edge also enters has no such param (`SimplifyPass` removes a loop-carried constant first).
- A constant absorbs the other operand (`x*0`, `x&0`, `x|-1`), on either side of a commutative operation; equal operands give a known result (`x-x`, `x==x`, `x&x`); a multiply or unsigned divide by a power-of-two constant becomes a shift.
- An integer comparison tested equal to zero becomes the inverted comparison (`int.cmp eq (int.cmp slt a, b), 0` is `int.cmp sge a, b`). A float comparison stays, since most inverses are unordered conditions no opcode performs.
- Floats are exempt from the identity and equal-operand reductions (`x+0`, `x-x`), which NaN and signed zeros break; a float operation on constants still folds. Traps (`x/x`) never fold.
- A bitwise result is of its operands' kind when they share one and `i32` otherwise, as in the interpreter; operands of different kinds do not fold.
- A branch on a `ref.test` result's comparison equal to zero (bytecode's `ref.test; i32.eqz; br_if`) branches on the test and takes the other edge, so emission sees the branch on the test.
- A branch or table on a constant, or a branch whose edges are identical, becomes a jump to the selected edge, and unreachable blocks are dropped. Where that would leave a block reachable only by a retreating edge, the terminators stay and the operations still fold.

CSE (`CSEPass`) removes, along the dominator tree, a computation or a guard equal to a dominating one; it keys commutative integer operations on sorted operands, so `a*b` and `b*a` share one value.

Simplification (`SimplifyPass`) replaces a trivial param, one whose incoming edges all feed one value of its type or the param itself, by that value everywhere, resolving chains of such params to a fixed point. A block that only one jump reaches, and whose params are all replaced, merges into the block that jumps to it, so a chain of such blocks becomes one and its values stay on the bytecode operand stack instead of crossing a block boundary. A param of the entry block is always kept.

DCE removes a block param no operation, terminator, frame or live param reads, with the edge arguments that feed it. A param of the entry block is always kept. A state's frames read their locals, so a function that keeps its states keeps the values they name.

A guard dominated by an equal guard of the same operand stays true across calls, releases, and allocations, by representation invariance (`memory-model.md`, Representation): a live object keeps its Go type and declared type.

Type-test splitting (`SplitPass`, in `O2` and `O3`, after CSE and LICM respectively) turns a branch on `int.and` of two single-read `ref.test` results into one branch per test, so each block can end in the single test whose tested value bytecode emission keeps on the stack for the cast on its hit edge. The branch may be inverted by an `int.cmp eq` against zero; the edge taken when both tests hold is the hit edge, the other the miss edge.

| Condition | Rule |
|---|---|
| Tests | each is a `ref.test` |
| Operands | the tests read two distinct references, each once |
| Miss edge | carries no args, and leads to a block other than the head and the hit block |
| Hit block | entered only from the head, and casts both tested values to the tested types; the operations before the later of those casts are inert, and no cast holds a state |
| Head | the operations after the first test but the second test and what combines the tests are inert |

An operation is inert when it computes its results from its operands and never traps, or is a load or a state: a store or a release writes no part `ssa.Operation.Writes` names yet can drop the last reference to a tested object, so the effect contract alone does not decide it.

The first test branches to a block that takes the first tested value as a param, casts it (the cast moves from the hit block), and takes the second test; its hit edge adds the first cast result and the second tested value as params of the hit block, whose second cast reads that param. Both miss edges reach one block. A test reads the heap and never traps, and the moved operations only read, so the order of the tests changes no result. Emission keeps the value only when its hit block has no other entry and neither it nor the miss block is a loop header (`emitter.fuses`); a split branch that does not fuse emits as two tests. A JIT function keeps a state on every cast, so the JIT never matches.

LICM moves pure operations that cannot trap (`op.Traps()`) and, in a loop with no `call`, shape guards on invariant refs in blocks every iteration runs and loads of the running frame's locals the loop never stores: representation is immutable and only a call writes a local, so neither goes stale across an allocation or release. A loop with a call keeps both in place: a hoisted value live across a call spills for its whole life, and its per-iteration reload costs more than the load and guard it replaced. Loads of other slots (globals, upvalues) and `array.view`s (host code may resize or replace an array's storage) need a loop that calls, allocates, and releases nothing (`quiet` in `internal/transform/licm.go`). A hoisted guard takes the loop header's entry state, so its failure deopts at loop entry. In a quiet loop, the array ops on an invariant array guard read the array through one `array.view` (`ssa.OpArrayView`) placed in the preheader of the outermost such loop; the bytecode emitter drops it.

Inlining (`InlinePass`, ahead of the `O3` passes in the JIT and in the bytecode `optimize.O3`) replaces a `CALL` of a constant callee with the callee's body when the callee is a pure scalar leaf (`leaf` in `internal/transform/inline.go`): no call, handler, capture, write or allocation, only scalar params, locals and results (no i64 or ref), at most 32 instructions, and no backward branch. Every state-bearing operation of the inlined body takes the `CALL`'s own state, so a deopt resumes the interpreter at the `CALL`, which reruns the pure callee unobserved. A feedback-guarded callee keeps its guard ahead of the body. Lowering's check on bridged operations in such a body is owned by `jit-internals.md` (Exits). The bytecode path has no state to resume from, so there a trap in the body would be reported in the caller's frame: it inlines only a leaf none of whose operations may trap, where a division or remainder by a nonzero constant cannot. Removing the call also removes that call's frame and stack use, so a frame or stack limit reached only at that call no longer traps; a resource limit is not program semantics. The bytecode path reads each callee as it was before any round trip rewrote it, so a rewrite that is rolled back leaves nothing in a caller.

State stripping (`StripPass`) removes every state operation and the state each operation and terminator holds. Bytecode emission never reads a state, and a state's frames keep dead values alive, so `transform.SSAPass` strips ahead of its pipeline and after inlining, and the pipeline's DCE then removes what only a state named. A later pass may add a state back (`PromotePass` seeds one for i64 locals), which emission ignores. Stripped SSA is outside the `ssa.Verify` contract, which requires a state on every data operation (any can bridge), guard, store, `exec`, `ref.release` and call, and on every exit terminator; it is only emitted to bytecode, which `program.Verify` checks. The JIT keeps its states.

Result boxing (`BoxPass`, JIT only, last in the JIT's pipeline) boxes each raw i64 that a `return` or `complete` terminator hands its caller as a reference. A wide i64's box can be refused, which deopts at the state it was taken in, so each box is an `ssa.OpBox` with a state of its own that names the earlier boxes as owned operands in place of their raw values, and the terminator's state names them all; the interpreter then finishes the return holding every cell already made. `compile` constructs the pass with the function's register-convention kinds: `return` keeps result i raw unless kinds[i] is a `ref` (or the function has no register results), `complete` boxes every i64. It runs last because promotion leaves a promoted `any` local raw at a return. It fails the function when the terminator's state does not name its results as the top of its last frame's stack.

Bounds-check elimination (`BCEPass`, JIT only: it reads `Profile.Refuted`) drops the check of an array op on an `array.view` indexed by a loop's induction variable `i`: the header tests `i <s n` with `n` invariant, `i` enters at a constant ≥ 0 and every latch adds a constant ≥ 1 that cannot wrap past `n` (any step for a constant `n`, else 1). The index becomes an `array.bound` (`ssa.OpArrayBound`). `n ≤ length` is checked once, even when `n` is the array's own `array.len`, by a `guard.bounds n, length` in the preheader at the header's entry state; a loop whose header entry offset is refuted keeps its checks.

Lookup keys (`KeyPass`, JIT only: it reads `Profile.Refuted`) drop the allocation of a struct that only serves as the key of one `map.get` or `map.lookup`, by value: `struct.new`, `ref.to_value`, the lookup, and the key's release, in one block, with nothing between them but states, guards, and the release of the map. The `struct.new` becomes a `struct.key` (`ssa.OpStructKey`) of its fields, which no object stands behind and only a lookup takes. An allocation is no effect, so every exit up to the release resumes at the `struct.new`, which the interpreter runs again: no exit map describes the struct. The pass requires what lowering needs to run the lookup without a bridge: a guarded map `ssa.Shape.Serves`, keyed by the struct's own type, of at most four scalar fields. A `struct.new` whose offset is refuted keeps its struct.

SSA transforms are target-independent and `MUST` accept any valid `ssa.Function`.

## Bytecode

A size-changing transform `MUST` repair position-sensitive metadata or leave the function unchanged. `transform.SSAPass` `MUST` decline invalid encodings.

`transform.SSAPass` also declines a function whose translation holds an `exit` terminator (an uncalled `CALL`, or an instruction the translator falls back at): bytecode re-emission has no exit. An `unreachable` terminator emits nothing: the `THROW` or `UNREACHABLE` its block ends in is already the end of that path, and what lies beneath it on the operand stack is the trap's to unwind.

Of the continuation operations, `transform.SSAPass` declines a function holding `SUSPEND` or `RESUME_THROW` before translating it, and a `RESUME` becomes either a walker step (`ssa.OpNext`, `jit-internals.md`, Translate) or an `exit`. It re-emits a walker step as a `RESUME` with one clause, the walker's tag, to the step's hit block, and falls through to the end of the walk; the `*.iter` keeps its tag (both operations hold the tag's index in `ssa.Operation.Const`, as the exec of a `closure.new` holds its constant's, see `ssa.Immediate`), and the clauses of other tags, which the walker never takes, are dropped. The walker stays on the operand stack, beneath every other value, from its `*.iter` to its step, as the input held it: a load from a local would leave it a second reference, and the step would then not run in place (`Continuation.steps`). The hit block swaps each element above the walker, keeps the deepest on the stack, and stores or drops the others. The pass declines a step unless it ends its block with a branch on its presence to two distinct blocks that only it enters, which take no params or args; its walker is a `*.iter` result that only the step reads, so no probe or store copies it; and every block the walker is held through (the one the `*.iter`'s block jumps to, or the hit block when the step ends that block, and every block they reach but through the end of the walk) is entered only from those blocks or the `*.iter`'s block, and returns or completes nowhere.

`CompactPass` keeps every constant slot that code reads or that an import or export names, and moves `Imports`, `Exports`, and the constant boundary of each `Origins` entry with the slots (`linking.md`).

Source positions (`debugging.md`) are such metadata. `transform.SSAPass` replaces a function's `Positions` together with its `Code` and `Locals`, and restores all three on rollback; `CompactPass` keeps code size and so the table. Each SSA operation and terminator carries the source of the instruction it came from (`ssa.Operation.Source`). Translation stamps it through the builder's current source (`ssa.Builder.At`), as an IR builder's current debug location does; an operation or terminator a pass adds without one takes the source of the one being rebuilt.

| Rewrite | Source kept |
|---|---|
| move | the moved operation's |
| merge | the first (dominating) operation's |
| inline | the callee's; the call's when the callee has none, and for the jumps the splice adds |
| emitted support instruction (rematerialized constant or load, `dup`, spill, edge move, branch) | the operation's or terminator's it serves |
| block entry store | the block's first source |
| `local.tee` replacing a `local.set` | the set's |

When every input instruction has a source, every output instruction has one from its own body or from a callee inlined into it. Source `0` is not preserved: an instruction without one may take a neighbouring instruction's.

Passes `SHOULD` stay local, reuse existing analyses, and keep target policy out of target-independent code.

`transform.SSAPass` emits each constant again at every use, and each load of a local slot too when no store to the slot runs on a path from the load to a use (an opcode that writes locals the IR does not name counts as storing every slot); it never homes them. A value whose uses within its own block consume it in turn is duplicated (`dup`) instead, except ahead of an operation that traps or enters a frame.

It homes every other value that crosses a block or leaves stack order, except the results a block's last operation leaves beneath the condition of the branch that ends the block, when the branch's two edges go to distinct blocks that only it enters, that take no params, and that it passes no args: each successor takes them off the stack as the bytecode did (`i64.add_ovf_s; br_if` keeps the sum beneath the overflow flag), and drops the ones it never reads. Such a value is never duplicated, and one a successor reads out of stack order, or a later block reads, is homed. A homed value takes a declared local that no emitted operation touches, or another homed value's local, when their live ranges do not overlap and their types are equal, and only a value left over gets a new local. A homed value's type is its kind, and for a reference the type its definition guarantees: the type of the slot a load reads, a constant's type, the common type of a block param's incoming values, an array view's array type, or else the type of the slots it is stored to when every such store is in its defining block ahead of every other use; otherwise `any`. Params and views are solved together, unknown below every type and `any` above, so the result does not depend on visiting order and a value left unknown is `any`. A constant or load nothing reads is not emitted.

A block that only jumps reach, and that a later block jumps back to, keeps its params in locals: each jump into it writes them, so no value but a held walker (above) is on the operand stack across a back edge. A jump stores a value to its param as soon as the value is computed unless a later operation, or another argument of the same jump, reads that param's local, which keeps the producer and its store adjacent; otherwise it stores the values together after the last one, in reverse.

A value that a later operation takes behind rematerialized or homed arguments is not homed when it is the result of an expression tree: a contiguous run of operations, none a call, each reading rematerialized or homed values or the single-use result of the run's previous operation. Those leading arguments are loaded before the tree's first operation, unless the tree produces or reads them, so the result lands beside them.

Blocks are emitted with block 0 first and, after a jump to a block that only it enters and that heads no loop, that block; after a branch, its fall-through successor when the condition is not a comparison with an exact inverse (a float ordered comparison, because NaN makes both false; a constant; a bitwise result; a param or call result), so a loop's body is not placed behind its exit. A branch on a comparison with an exact inverse falls through to its successor inside the loop it heads, when only one edge stays in it, so an iteration takes the back edge alone. A branch emitted with its tested value kept on the stack (the last row below) falls through to its hit edge, whatever the condition. Otherwise the next block is the lowest not yet placed that does not end the function, so a module's exit falls off the end of the code and needs no `br`.

Branch emission:

| Branch | Emitted as | Condition |
|---|---|---|
| comparison with an exact inverse whose taken edge falls through | `br_if` on the inverted comparison (`ssa.Cond.Invert`, looked up in `transform/opcode.go`; a condition with no opcode, an unordered float one, has none) | none |
| two edges passing different args | the branch to the edge that passes the longer list, inverting the condition (with `i32.eqz` when it has no inverse) if that edge is the second; the other path drops the extra values before going to the other edge | one edge's args begin the other's, and neither edge goes back to its own or an earlier block; else the branch, and so the function, stays unemitted |
| type test whose result only the branch ending its block reads | `dup; ref.test; i32.eqz; br_if` to the miss edge: the hit block falls through, takes the tested value on the stack, and opens with its own `ref.cast` | the test is a `ref.test`; neither edge goes to a loop header; the hit block, which only this branch enters, first casts the tested value to the tested type; nothing is loaded ahead of that cast; the hit edge passes the value, held on the stack rather than in a local, on top of the miss edge's args (the miss edge passing that value too, or not), or neither edge passes args and the miss block too is entered by this branch alone; module code, whose exit falls off the end of the code, needs both edges to pass the same args |
| `br_table` | `br_table` | every edge passes equal args |

Such a branch whose miss edge passes fewer args goes through a stub after the last block that drops the rest, and a miss block that takes no args drops the value itself. When neither edge passes args, the values the block computes that either successor reads, other than constants and loads, stay on the stack beneath the tested value instead of being homed.

An `int.cmp eq` against a `const 0` is emitted as that constant and `eq`, never `eqz`. The zero an `eqz` compares with is of its operand's lane, so an i1 or i8 operand compares with `i32.const 0`, never a pooled `const.get`.

Given a program that verifies, `transform.SSAPass` leaves one that verifies. It verifies the whole program once after rewriting. On a fault it restores every changed function and verifies again: a program that still fails was invalid, and the pass returns it unchanged. Otherwise it reapplies the changed functions one at a time and keeps each only if the program still verifies, so a function whose emitted code would not verify is left as it was. Constants added for functions that are not kept are dropped. It does not read the failing function from the verifier, which reports a function shared by identity at the first slot reaching it.

Module code is rewritten like any function: its results stay on top of the operand stack, but its locals, which sit beneath them, are not program semantics. A pass may change their values, reuse them for homed values, or add locals, so the stack a module leaves can hold different or more values below its results.

## Related

- `architecture.md`
- `jit-internals.md`
- `verification.md`
