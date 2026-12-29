# Project notes for Claude Code

Standing rules and orientation. **Keep this file short** — see "Keeping this
file small" at the bottom before adding to it.

## Name

The language is **Fern**. Source files are `.fern`; the CLI is `fern`
(`compiler/fern_main.fern`, built by `make build`), whose `-lsp` is the
language server; the Go oracle `cmd/fern` (`bin/fern-oracle`); the browser
playground `web/`, running `compiler/playground_run.fern` built for WASI; and
`fern -doc`, the stdlib reference generator. Emitted runtime symbols are
`__fern_*`.

The **only** things still on the old `lang` name are the Go module path
`github.com/jakechampion/lang` and the GitHub repo URL. Both cross the
GitHub-repo boundary, so they must follow a rename of the repo itself —
otherwise `go install` breaks. Do not rename them piecemeal. The docs site is
`fern-lang.netlify.app`, at the domain root.

## Language direction

Fern started TypeScript-flavoured (functions, `var`, `if/else`, struct literals
all came from TS) but **that is no longer the target**. When designing syntax, a
type-system rule, error handling, or stdlib shape, look beyond TS — cribbing from
Roc, MoonBit, Rust, Zig, and Go is more productive than reaching for a TS
convention that does not fit. Treat the existing TS-shaped surface as
historical, not as a constraint to preserve, and never justify a design choice
with "this is how TS does it" when a better shape exists.

Fern is **general-purpose**. The two workloads it grew up around — small
fast-startup CLI tools and short-lived edge-function-style HTTP servers — are
where it is most polished, but they are no longer the boundary. Long-running,
allocation-heavy programs are in scope: the compiler itself is exactly such
a program, and it is what drove the move from arena-and-forget to reference
counting. When a design choice trades general-purpose fitness for a narrow
edge/CLI optimisation, weigh that trade explicitly rather than assuming
short-lived-process semantics.

The **standard library aims to be the fastest implementation in the world** of
everything it provides. Where a module has a best-in-class counterpart elsewhere
(simdjson for JSON, #12105), that is the benchmark to beat, measured, not a
target to approach; speed comes from the compiler and the runtime kernels first.

The **parser and self-hosted compiler aim to be among the fastest in the world**.
Measure complete compilation, memory use, and generated code as well as parser
throughput. `docs/COMPILER-PERFORMANCE.md` defines the measurement process and
the current priorities. Speed claims require repeatable comparisons.

The reach goes below the OS as well: hosted apps, guest libraries inside someone
else's firmware, drivers, and kernels are all targets, anchored by the long-term
goal of an **entire OS written in Fern** — `docs/BARE-METAL-PLAN.md` for what that
costs and in what order. The binding constraint there is the memory model, not
codegen: an interrupt handler is a second context racing non-atomic refcounts.
Unscheduled; it constrains design choices today, it is not work in flight.

## Targets

- **ARM64 Linux**: the primary target. Tests use qemu-aarch64. Baseline:
  **ARMv8.2-A with the cryptographic extensions, FEAT_FP16 and FEAT_DotProd**.
  Raspberry Pi is not a target.
- **ARM64 Darwin** (`-target arm64-darwin`): native Mach-O. Only the latest
  macOS is supported.
- **WASI / WebAssembly**: `wasm32-wasi` is a component. `wasm32-wasi-http` is a
  `wasi:http` proxy component. Tests use wasmtime.
- **x86-64 Linux ELF**: baseline **x86-64-v3 plus AES-NI and the SHA
  extensions**. There is no Darwin x86-64.
- **Also shipped:** `arm64-android`, `x86-64-android`, `arm64-freestanding` and
  `x86-64-freestanding` (`docs/FREESTANDING-CORE.md`).

A selected instruction is a hard requirement: there is no runtime dispatch and
no CPU check. To raise a baseline is a project decision, not a codegen one. The
standing direction is to raise it rather than carry an old part.
`docs/BACKEND-PARITY.md` has the instructions each baseline permits, the
support table and the known limits.

The compiler's IR (`compiler/ir.fern` and the passes over it) is target-agnostic.
**New optimisations belong there** so that all backends benefit.

**ARM32 is retired. Do not add arm32-specific code.** A comment that still says
"on arm32" is a TODO to clean up.

## Autonomy — always proceed, never ask permission

**Just start the work.** When the next step is clear (the next slice in a plan,
an obvious fix, a follow-up), begin it immediately — do NOT stop to ask "want me
to start?", "should I proceed?", "shall I do X next?", or offer a menu when one
option is clearly best. Pick the best option with your own judgement, do it, and
report what you did.

Reserve questions for genuine forks where the user's answer changes the work and
you cannot resolve it from the code or sensible defaults — not for permission,
not for sequencing you have been delegated, not for confirmation that a plan is
good. Momentum over check-ins; the PR and the report are how you keep the user
informed, not a pre-flight ask. When a decision does need the user, a design
decision included, ask it with the question tool (AskUserQuestion), never as
prose at the end of a reply.

**A question is not a request for a change.** When the user is describing a
problem, asking how something works, or thinking out loud, the deliverable is
your assessment: report what you found and stop; apply a fix when they ask.

**Check your last paragraph before ending the turn.** If it is a plan, a list of
next steps, or a promise — "I'll…", "next I'll…" — that work is undone; do it
now rather than announce it. A long session is not a reason to stop early: end
the turn when the task is complete or when you are blocked on something only the
user can provide.

## Working style

- **Say what you are doing, and recap at the end.** Long tool-calling turns go
  quiet here — one suite runs 45 minutes — so open with the plan in a line and
  close with a recap that stands on its own. The user sees at most a few lines
  of any command's output: what they need from a test log goes in the reply, not
  left in the terminal.
- **Batch independent tool calls.** Reads, greps and builds that do not depend
  on each other belong in one response; each extra turn costs a round trip, and
  on a 4-core container those add up faster than the work itself.
- **Edit surgically; never rewrite a file to change part of it.** The compiler's
  sources run to thousands of lines, and a whole-file rewrite buries the change
  in a diff nobody can review.
- **Write in Simplified Technical English.** Commit messages, PR bodies,
  `docs/`, comments, help text and diagnostics are read by people. Follow the
  ASD-STE100 rules the `simplified-technical-english` skill carries
  (`.claude/skills/simplified-technical-english/SKILL.md`): one instruction
  per sentence, about 20 words, active voice, no contractions, no semicolons,
  no metaphor, one name per thing. Code, identifiers, flags and quoted output
  are exempt. Check a document with its `scripts/ste_check.py --no-vocab`.

`docs/AGENT-PROMPTING.md` has the rest: the model behaviours these four correct
for, the harness settings no prompt can fix (effort levels, append-only history,
compaction summaries), and the two places this repo overrides that guidance.

## Working with PRs

**Every push of completed work gets a PR. Never ask first.** This includes small
follow-ups, doc-only fixes and comment corrections. The loop is:

> branch → commit → push → PR → auto-merge → subscribe → watch CI **and
> mergeability** → it merges → next task

- **Never merge a red PR, and never push to main.** Turn on auto-merge when you
  open the PR. Open a PR that must not merge yet as a draft.
- **Open the PR early.** Open it when the *targeted* suites for your change are
  green. CI is faster than this 4-core container. Say in the PR body which
  suites you ran and which are still in flight.
- **"Green" means `CI verdict`.** Subscribe to the PR (`subscribe_pr_activity`)
  instead of polling. If CI fails, push fixes on the same branch until it is
  green.
- **One red lane cancels the rest**, so a `cancelled` check is not a second bug.
  Read the PR comment from `pr-ci-report.yml` first.
- **Push a fix as soon as it is ready**, even if a run is in flight. Send all the
  fixes you have in one push.
- **Read `mergeable_state` on every wake-up.** Resolve a conflict without being
  asked. Ask only when both sides changed the same logic and one choice loses
  behaviour.
- **Re-bank a baseline that your PR moves, in that PR, without asking**
  (`scripts/rebank FILE`). Put the reason in the commit message, never in the
  file. Do not pin a row that your change does not move.
- **A red main is the next task for whoever sees it.** Look for a claim on its
  issue, and claim it before you start.
- **Each PR merges with a merge commit**, so write each commit message to be
  read. Start follow-up work from a fresh `origin/main`.
- **If `--force-with-lease` fails with `stale info`, fetch and read what landed
  before you retry.** The push can overwrite the commit of another person.
- **Do not put bracketed placeholders in a PR body or comment.** GitHub deletes
  them silently. Read the body back after you post it.

`docs/PR-WORKFLOW.md` has the detail: the CI queues, the `ci-full` label, whose
baseline row is whose, each `mergeable_state`, and the two causes of `stale info`.

## Project goal / roadmap (what "the next task" means)

When a PR merges with no more specific instruction, the default next task is the
next compiler leak in `docs/rc-log/` (newest file).

The three roadmap goals are done, and their records are
`docs/SELFHOST-AST-RETIREMENT.md`, `docs/RC-PERCEUS-SELF-HOST-PORT.md` and
`docs/NATIVE-RETIREMENT.md`. What they leave in force:

- **There is no AST fallback.** A construct that does not lower is a plain bug
  report. `FERN_STRICT_IR=1` names the bail site.
- **There is no native compiler.** Go keeps the parser, checker and interpreter
  (the oracle), plus `-fmt` and the package and literate tools. That code accepts
  bugfixes, oracle needs, and what those tools need to read the language.
- **A language feature lands in `compiler/` first.** The Go front end learns it
  so that the differentials can check it, never as a feature of its own.
- **The compiler's own sources may use a construct only once a published stage0
  can compile it** (`docs/BOOTSTRAP.md`).

**Fix slow code in the compiler, not at the call site**, so that every caller
gains on every target.

**Verify tracker state against the code before you pick anything up.** Issues
here have repeatedly described work that was already done.

## Engineering bar (non-negotiable)

- **Pick the gates that carry signal for what you touched** —
  `docs/TEST-GATES.md` says which suite proves what, which ones look
  authoritative and are not, what nothing gates at all, and the rc diagnostic
  modes in the order you reach for them. The headline trap: the fixpoint is
  SELF-REFERENTIAL — it proves the compiler reproduces itself and is structurally
  blind to a stable miscompile — so on lowering changes
  `internal/testing/e2ecompiler` is PRIMARY and the fixpoint secondary. #6018 passed the
  per-module fixpoint AND all 335 fixtures AND the native suite while segfaulting
  the driver.
- **Run the targeted suites before you push; leave whole-package sweeps to CI.**
  The targeted set includes the WASM e2e tests. **A SKIP is a missing dependency
  to fix, not a green light**, and `ok` in 0.3 s is a SKIP.
- **Never regress.** When a change lands, it must not break anything outside its
  targeted set either — that is what CI on the PR is for, and driving the PR to
  green once CI reports is part of the change, not a follow-up.
- **Never pipe a test run through `tail` / `head`.** You get the pipeline's exit
  status — `tail`'s, always 0 — so a failing suite is reported as a pass and the
  detail is discarded. Redirect to a file and grep it:
  `go test … > run.log 2>&1; echo "EXIT=$?"`, then read `--- FAIL`.
- **Every new feature ships with tests.** Parser-time desugar → parser test.
  Checker rule → checker test. Runtime behaviour → e2e test. No "the next PR will
  add coverage."
- **Fix the cause, in the right place — never a side channel.** No workaround,
  no special case shielding a symptom, no threading a value to one caller as an
  extra parameter when it belongs on the shared structure. If the coherent fix
  is wider than the bug, the wider change is the fix; give it its own PR when it
  is broad, but never ship the narrow version *instead*. A tracking list, a
  known-divergence entry, or a TODO records a gap someone else owns — reaching
  for one to get your own change green is the workaround this rule forbids. When
  something genuinely blocks the correct fix, say so and stop rather than
  routing around it.
- **Fix bugs you find on the way.** If exploring for one feature surfaces a
  separate bug, fix it in the same PR with its own test rather than leaving it.
- **A Fern quirk or bug you hit gets an issue AND a fix — never a workaround.**
  Standing order. If the fix is too broad for the current PR, file the issue,
  land nothing that routes around it, and make the fix the next PR.
- **Generic agent guidance does not relax this bar.** The published prompting
  advice for coding agents recommends deferring a pre-existing bug to a
  follow-up and committing fewer tests; here the two rules above win, because a
  follow-up issue standing in for the fix is the workaround this bar forbids.
  `docs/AGENT-PROMPTING.md` records the override.

Timings, memory budgets, sharding, the arena-vs-OOM exit codes, which instrument
to measure with, and the arm64/qemu policy all live in
**`docs/LOCAL-DEV-LOOP.md`**. Read it before running anything long — several of
its numbers were previously off by an order of magnitude, and a stale one costs
an hour per attempt. Tool versions (Go, wasmtime, …) are pinned in **`mise.toml`**
+ `mise.lock` and nowhere else; `eval "$(scripts/toolchain-env)"` installs them.

## Code comments

A comment is a brief note explaining what the code does when that is not obvious
from the implementation. It is **not a changelog**, and not a place to record the
reasoning behind a change you were just asked to make.

Write one when the code is genuinely non-obvious: a workaround for an external
bug, a non-intuitive invariant, a subtle ordering requirement. Prefer a clearer
name or a smaller function over a comment that explains awkward code.

Do not:

- **Narrate the change you just made** — "we now retry here because the stage
  was returning 502s". That belongs in the commit message or PR description.
- **Restate the code in English** — `// increment the counter`.
- **Add a header comment to a function just because you touched it.**
- **Leave "previously we did X, now we do Y" notes.**
- **Write an essay reconstructing the investigation** that led to a line of code.

That last one is the most common failure. The reader needs one fact, not the
debugging session. This is the whole comment, where a paragraph on the
alternatives is not:

```go
// Zero disables flushing rather than selecting the default.
```

If the reason for a change matters to a future reader, keep it to one short line
at the point it applies — not a paragraph at the top of the function.

## Erasure — deletion is half the job

Coding agents add by reflex and rarely subtract. Counteract this constantly: a
diff that removes lines is at least as valuable as one that adds them.

- **Swap rule.** When a task replaces X with Y, fully deleting X is part of the
  task. No "keep the old path for compatibility" unless explicitly requested.
  "Lambda is `\x.f` now, not `λx.f`" — bad: parser accepts both; good: `λx.f` is
  gone from parser, tests, and docs. Bug fix — bad: a special-case `if` shields
  the symptom; good: the cause dies. Behaviour change — bad: old-behaviour tests
  linger or get dodged; good: deleted.
- **Comments.** A refactor that makes a comment stale deletes or rewrites it in
  the same diff. A done TODO leaves with the fix. Same for stale notes in `docs/`
  and this file. What a comment should say in the first place is above.
- **New code.** Scan for an existing concept to reuse before introducing a new
  one; find the simplest shape. If something confused you while reading, that is
  a bad abstraction — untangle it if it is in your blast radius.
- **Scope.** Full force on everything the current task touches. Deleting beyond
  that (retiring a backend, unifying parallel emit layers) is a roadmap decision
  — propose it, do not drive-by it. The backends' `emit_*` instruction-selection
  layers are deliberately parallel.
- Before finishing any task: what did this change make obsolete, and did I delete
  it?

## Subsystems with their own docs

Short pointers — the detail lives in the doc, and belongs there when you extend
it.

- **Literate programming** (`.fern.md`, tangle/weave, multi-module documents,
  importable literate libraries) — `docs/LITERATE.md`. Engine:
  `compiler/literate.fern` and `compiler/weave.fern`. When extending the chunk grammar or the remap, add cases
  at the layer you touched; the **diagnostic remap (generated line → document
  line) is the most regression-prone surface**.
- **Test runner** — `internal/stdlib/std/test.fern.md`, the pure-Fern TAP-13 runner
  the project migrates to once Go-side `*_test.go` files retire. Programs
  `import "std/test";` and call qualified (`test.new`, `test.assert_eq`,
  `test.fail`, …) with the type written `test.TestRunner`; receiver methods
  (`.it`, `.finish`) stay bare. Examples in `tests/stdlib/`; the Go-side gate is
  `internal/testing/e2e/test_runner_test.go`. **When adding an assertion helper, add a
  case to `runner_self_test.fern` covering both the passing and the failing
  path** — the failure-reporting contract (predicate name in the message, actual
  + expected both quoted) is the runner's most regression-prone surface. Migration
  audit: `docs/TEST-RUNNER-MIGRATION.md`.
- **Linter** (`fern -lint`, cyclomatic complexity, change risk from a `-cover`
  run, `[lint]` config, `// fern-lint: allow` suppression) — `docs/LINT.md`. Engine: `compiler/lint.fern`. It runs on the
  PARSE tree, so a rule needing types belongs in the checker instead. This
  repository's own Fern sources are held to ratchets that compare a change
  with its base commit (`scripts/check-ratchets`, in the Lint lane and the
  pre-push hook). No count is pinned. A per-function exception is an `allow`
  comment on the function.
- **Bootstrap** (`make bootstrap`, `bootstrap/stage0.lock`, `make distcheck`) —
  `docs/BOOTSTRAP.md`. The pin is a release asset, refreshed by dispatching
  `bootstrap.yml` with `publish` on the branch that needs it, never by hand.
- **Module loading** — there is no prelude injector; a program sees no stdlib
  module it does not `import`, but the builtins stay visible until #14400
  lands. `docs/PRELUDE-TO-MODULES.md` covers mangling, the transitive-import
  dedupe, `pub use` re-exports, and the in-memory (`modload.LoadSource`) path.
- **Reference counting** (the semantic graph, ownership inference, the unit
  plan and its replay, the physical lowering, the certifier, the runtime box
  contract, and how to debug a leak or a copy) — `docs/RC-DESIGN.md`. The
  design as it stands; `docs/rc-log/` is its history.
- **SSA backend** (`-backend ssa`, per-function register allocation,
  the only emitter on the native ISAs, the compiler half of #4112) —
  `docs/SELFHOST-SSA-BACKEND.md`. A function the lift cannot take is a
  refusal naming the op, never a fall-through.
- **Capabilities** — two independent systems. `internal/pkg/platforms` gates what a
  *target* provides (the OS boundary; E066 post-tree-shake) —
  `docs/FREESTANDING-CORE.md` has the core-vs-host rule and every judgement call.
  `internal/pkg/caps` gates what a *package* may reach — `docs/PACKAGE-CAPABILITIES-BRIEF.md`.
  **A new builtin usually needs classifying in both**; a completeness test in each
  fails when one is missed. The compiler mirrors both — the target half in
  `compiler/platforms.fern`, the package half in
  `compiler/caps.fern` — each pinned entry-for-entry by a parity test
  in the Go package it mirrors, so **a new builtin is now four classifications**.

## Keeping this file small

This file is prepended to every turn, so its length is a permanent tax on every
task. It reached 859 lines by accumulating a changelog: each correction appended
a paragraph explaining what the previous paragraph got wrong, and closed issues
kept their narrative.

When you learn something here:

- **A measurement, an issue's status, or a war story goes in `docs/`**, not here.
  Add a pointer only if a task would go wrong without one.
- **State the current fact; do not narrate the correction.** "The arena is
  16 GiB" — not "this note used to say 8 GiB, which was wrong". Git history keeps
  the diff.
- **A closed issue's detail leaves with it.** Keep it only if it still changes
  what someone does today.
- Prefer editing an existing line over appending a new caveat under it.
