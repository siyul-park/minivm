# Agent Instructions

`minivm` is a Go-native bytecode VM. Threaded execution is the semantic baseline; ARM64 native compilation is an execution tier, on by default.

## Precedence

- Direct user, system, or developer instructions `MUST` override repository rules on conflict. The agent `MUST` follow the higher instruction and `SHOULD` note the conflict in its output.
- A more-specific `AGENTS.md` `MUST` be treated as narrowing this file. On conflict, the more-specific file wins.
- `AGENTS.md` owns workflow. Topic docs own architecture facts. On a workflow-versus-fact question, the agent `MUST` follow `AGENTS.md` for process and the topic owner doc for behavior.

| Owner | Scope |
|---|---|
| `docs/coding-patterns.md` | Go design, naming, API patterns |
| `docs/testing.md` | test methodology and validation |
| `docs/refactoring.md` | structural review and simplification |
| `docs/writing.md` | document purpose, ownership, terminology, form |
| topic docs | architecture facts |

## Rules

1. The agent `MUST` inspect current code, tests, owner docs, and nested instructions before designing a change.
2. The agent `MUST` run `git status --short` before editing; it `MUST NOT` modify files unrelated to the task, and it `MUST NOT` stage, commit, amend, push, or create a PR unless the user explicitly requested it.
3. The agent `MUST` implement the smallest complete change that satisfies the contract. It `MUST NOT` add speculative abstractions, wrappers, aliases, shims, duplicate policy, or future-only extension points.
4. Every changed symbol `MUST` have one clear owner, one boundary, one purpose, and one name that expresses its role or contract. Before adding a symbol, the agent `MUST` search for existing symbols with the same or an overlapping role and extend one of them when it fits (`docs/coding-patterns.md` Structural Rules).
5. One behavior `MUST` have one implementation. Native compilation policy, when present, `MUST` stay in its compiler owner; target mechanics `MUST` stay in target packages.
6. Generated files `MUST NOT` be edited directly; the agent `MUST` change them only through their generator and `MUST` run `make generate` and `make check-generated`.
7. Every document the agent writes (docs, guides, plans, briefs, reports) `MUST` follow `docs/writing.md`.
8. A non-trivial structural change (package/type boundary, ownership, lifecycle, control flow, abstraction, public contract, or performance-sensitive structure) `MUST` apply `docs/refactoring.md` until the simplification fixed point is reached.

## Delegation

The agent `MUST` split delegated work into independently verifiable units. Every handoff `MUST` state:

- **Scope** — paths, symbols, behavior, exclusions.
- **Contract** — required result and invariants.
- **Proof** — narrowest falsifying check plus broader checks.
- **Output** — changes, decisions, evidence, risks, and the symbols added, extended, and removed.

The agent `MUST NOT` delegate a vague objective. Parallel work `MUST` have disjoint write ownership or an explicit integration boundary. Delegated output `MUST` be treated as evidence only; the agent `MUST` verify it against the tree and owner docs before accepting it.

| Work | Model | Use |
|---|---|---|
| Exploration | Haiku | bounded search, tracing, evidence |
| Implementation | Sonnet | TDD implementation, focused refactor |
| Complex debugging | Opus | root-causing miscompiles, allocator/ABI/runtime faults, multi-component failures |
| Design / escalation | Opus | ownership, representation, architecture, high-risk sequencing |

Exploration `MUST` use Haiku.

Before delegating, the agent `MUST` weigh the delegate's cost — context ramp-up, edit, verification, plus the handoff and the review of its report — against doing the work itself with its own context and more expensive tokens, and `MUST` take the cheaper path. It `SHOULD` do small, already-understood edits itself (comment or doc trims, golden fixes, merging duplicate tests, running gates or benchmarks). It `SHOULD` resume a delegate that already holds the context rather than spawn a new one. A delegate `MUST NOT` end its turn waiting on background work.

When a task exceeds the agent's own capability to resolve reliably, the agent `MUST` delegate it to an adviser of higher capability (Sonnet above Haiku; Opus above Sonnet) instead of guessing, working around, or declaring it out of scope. The handoff `MUST` carry the evidence gathered so far and the smallest unresolved decision.

## Workflow

The agent `MUST` perform the following steps in order and `MUST NOT` report completion while any applicable step is skipped without a recorded reason:

1. Check status and repository instructions; start new work from the latest `origin/main`.
2. Read affected code, tests, and owner docs; define contract and proof.
3. Follow `docs/testing.md` for test design and TDD.
4. Implement the smallest owning change.
5. Review ownership, boundaries, naming, declaration order, and semantic parity.
6. Apply `docs/refactoring.md` for structural changes.
7. Run focused checks, then repository gates.
8. Re-read every changed file against repository rules.

## Code Navigation

- The agent `MUST` use `codegraph_*` tools first for structural questions: definition, signature, callers, callees, flow, and change impact.
- The agent `SHOULD` start orientation with `codegraph_context`, then one `codegraph_explore` for the source it surfaces; for flow questions it `SHOULD` use `codegraph_trace`; before changing a shared symbol it `SHOULD` use `codegraph_impact`.
- The agent `MAY` use `grep` or `Read` for literal text (strings, comments, log messages), for files a staleness banner names, and for any file it will edit.
- The agent `MUST` treat CodeGraph results as evidence; the live tree and owner docs govern. If `.codegraph/` is missing, the agent `SHOULD` ask the user to run `codegraph init -i`.

## Task Router

For each task type, the agent `MUST` read the listed owners before implementing and `MUST` run the listed focused check. Additional checks `MAY` be added when the change touches further packages.

| Task | Read | Owners | Focused check |
|---|---|---|---|
| Opcode | `instruction-set.md`, `guides/add-opcode.md` | `instr/`, `internal/codegen/` | `go test ./instr ./internal/codegen ./interp` |
| Runtime / memory | `architecture.md`, `memory-model.md` | `interp/`, `types/` | `go test ./interp ./types` |
| Native / ARM64 | `jit-internals.md`, `jit-lessons.md`, `value-representation.md` | `internal/asm/`, `internal/jit/`, `internal/transform/`, `interp/jit.go`, `interp/policy.go`, `interp/feedback.go` | `go test ./internal/... ./interp` |
| Optimization | `pass-system.md` | `analysis/`, `internal/transform/`, `optimize/`, `pass/` | package tests |
| Verification | `verification.md` | `program/verify.go`, `instr/type.go` | `go test ./program ./interp` |
| Debug / profile | `debugging.md`, `profile.md` | `debug/`, `interp/`, `prof/` | package tests |

## Completion

The agent `MUST` satisfy all of the following before reporting completion; any inapplicable item `MUST` be reported as skipped with a reason:

- clear ownership for every changed symbol;
- necessary symbols only;
- contract-constraining tests;
- applicable structural review at fixed point;
- current generated output;
- canonical docs without stale duplicates;
- applicable checks passed.

Repository baseline:

```bash
make check
git diff --check
```

`make init` installs a pre-commit hook (`.githooks/pre-commit`) that runs the same baseline on every commit; it is where Lighthouse checks the change. `make check` installs the Lighthouse version in `.lighthouse-version` when the local one differs, and a checkout `MUST` be trusted once (`lighthouse trust`) before Lighthouse runs the commands its rules name.
