# Which gates prove what

Status: [reference] which CI lanes and suites prove what, and which do not.

A guide to picking the suites a change actually has to pass, written after two
compiler bugs shipped past three heavyweight green gates in a row.

This document is about *which* lanes carry signal for *which* kind of
change, and — more usefully — which ones look authoritative and are not.

## Start here: the gates for your change

Do not read this document from start to end. It is a reference.

1. Find the row for your change, and run its gates before you push.
2. Find each gate in "Gate → what it actually proves" to learn what it cannot see. Use `grep` for the name of the gate.
3. For an area with no row, read "Quick sets per area" in `docs/LOCAL-DEV-LOOP.md`. That section also has fast commands with times.
4. When a gate fails with heap damage, read "Diagnostic modes" in this document.

The pull request runs the full suite, so this table gives the first signal and not the last one.
In the table, `e2e` is `./internal/testing/e2e` and `e2ecompiler` is `./internal/testing/e2ecompiler`.
Give `-timeout 60m` to each `go test` command of these two packages.

| You changed | Run before you push | Know this |
|---|---|---|
| Any source in `compiler/` | `make check-sources` | It checks types only. Add the row for your area. |
| The lexer or the parser | `go test ./internal/syntax/...`, and `e2e -run 'TestGrammar'` | Add a parser test for each desugar. |
| A checker rule | `go test ./internal/check/...`, and `e2ecompiler -run 'TestSelfHostCheckerCode'` | The two checkers must accept and reject the same programs. |
| Lowering, or a pass over the IR | The `e2ecompiler` tests for the shape that you changed, and `e2ecompiler -run 'TestSelfHostIRVerify'` | `e2ecompiler` is primary. A green fixpoint does not show that the output is correct. |
| Reference counts or ownership | `e2e -run 'RcCorpusLeakGate$'`, `e2ecompiler -run 'TestSelfHostLeakMatrix'` and `e2ecompiler -run 'TestSelfHostRcCertifyCases'` | Select tests by the shape of the fixture, not by the name of the test ("Practical rules", rule 14). |
| Emission for a native target | `e2ecompiler -run 'TestSelfHostSSA'`, and the `TestFernFixturesSelfHost` leg of the target in `e2e` with `FERN_SELFHOST_FIXTURES=1` | Without the variable, the fixture leg skips. |
| Emission for wasm | `e2e -run 'TestFernFixturesSelfHostWasm(V8)?$'` with `FERN_SELFHOST_FIXTURES=1`, and `e2ecompiler -run 'TestSelfHostWasm'` | The second set took 887 s on the 4-core container. |
| A stdlib module | `make check-sources`, and `e2ecompiler -run 'TestSelfHostStdTestE2E$/cases/NAME'` for its `tests/stdlib/` program | `NAME` is an entry of `selfHostStdTestCases`. A wrong name passes, so read the `--- PASS` lines with `-v`. |
| A builtin | `go test ./internal/pkg/caps ./internal/pkg/platforms` | A new builtin needs four classifications. |
| The formatter | `go test ./internal/syntax/printer ./internal/syntax/fmtsource`, and `e2ecompiler -run 'TestSelfHostFmt'` | |
| The linter | `e2ecompiler -run 'TestSelfHostLint'` | |
| The literate tools | `e2e -run 'TestLiterate'`, `e2ecompiler -run 'TestSelfHostLiterate'` and `e2ecompiler -run 'TestSelfHostWeave'` | |
| A utility in `coreutils/` | `go test ./internal/testing/coreutils -run` with the name of the utility | The tests compare with GNU coreutils and fail when there is none. `FERN_GNU_COREUTILS` gives its path. |
| A document | `go test ./internal/testing/sourcelint -run 'Doc'` | It checks paths and the index in `docs/README.md`. |
| A workflow or a CI script | `make ci-selftest actionlint testnames` | |

## How CI selects and runs the lanes

`.github/workflows/ci.yml` is the shared CI entry point.
Each suite lane uses `workflow_call`.
The registry and planner select its dependencies for pull requests and main.

Every pull request runs `Lint`, the `changes` job that picks the lanes, and
the selected suite through `ci-suite.yml`.
The dependency planner skips lanes unrelated to the change.
A docs-only change retains repository checks without compiler regression jobs.
An empty selection skips the suite. `CI verdict` accepts that skip.
`Preflight` remains available through a manual workflow dispatch for diagnosis;
it does not replace the full suite on pull requests.

Main uses the same full suite. Main can reuse successful
lanes proven on an identical merged PR tree, and `main-red.yml` opens an issue
per red lane. The `ci-full` label makes a pull request run every lane,
whatever its diff, and stops one red lane from cancelling the others. Use it
when the complete failure list is needed. The `changes` job reads the label
when it starts, so add the label before the push, or run the workflow again.

Pull requests take two queues (`pr-ci-even` / `pr-ci-odd`, `queue: max`, first
in first out, chosen by the parity of the PR number): at most two PRs' suites
run at a time and each one's lanes run in parallel inside its run. More queues
add no throughput, because two suites and main fill the runner pool.
`docs/ci-log/2026-12-29-ci-recalibration.md` has the measurements.

Main runs one suite at a time (`ci-main.yml`), and no run of main waits.
`main-start.yml` starts the suite for a push to an idle main. During a suite it
does nothing, because the last job of the suite (`main-next.yml`) starts the
next one if main moved. Thus one run of main can test several merges.

Two starts can select the same commit. `main-newest.yml` ends the second run,
and a green run with `Validate` skipped tested nothing. `perf-main.yml` starts
in the same way.

## Main-only variants

A pull request does not run each variant of each suite. Two pull request
suites share the runners, so the time of a pull request is its total work,
and each variant is work for each pull request. Main runs each variant, and
`main-red.yml` opens an issue when one fails. A pull request with the
`ci-full` label runs them too, and so does a manual dispatch.

| Not on a pull request | Why main is sufficient |
|---|---|
| The `Fuzz` lane | It runs for a fixed time and finds new inputs. It does not check the change against known inputs: the corpus tests of the other lanes do that. |
| `selfhost-stdtest-wasm` | `selfhost-stdtest-wasm-sanitize` builds each program of this leg under `-sanitize` and makes the same comparison with the interpreter, with the checks of the sanitizer added. The wasm fixtures and the wasm e2e lane run code with no sanitizer. |
| `selfhost-stdtest-x86-64-harden`, `-arm64-harden`, `-arm64-harden-bidi`, `-wasm-harden` | They run the suites of the plain legs under `-harden`. The plain legs run on the pull request. |
| `selfhost-stdtest-x86-64-few-registers` | It runs the suites of the plain leg with one integer register, to load the spill paths. |
| `checker-stdlib-aarch64` | It compares the self-host checker with the Go checker on each stdlib test and example. The result does not depend on the host, and the x86-64 legs run on the pull request. |

On 2026-11-29 these were 187 of the 1,334 job-minutes of a full pull request
run. `changes` in `ci.yml` gives the `extras` output: false for a pull request
with no `ci-full` label. The legs of `selfhost-stdtest` in this table are in the
job `selfhost-stdtest-main-only`, which a pull request skips. A leg that does
no work must not start, because it waits for a runner. The `Every variant` job of `ci.yml` marks a run that has the
variants. A main push takes a lane with such variants as proven by the run of
its pull request only when that run has the mark.

Add a variant to this list only when another suite on the pull request makes
its checks, or when it does not check the change. A variant that is the one
check of a code path stays on the pull request.

## Dependency selection

`.github/ci/targets.json` declares component inputs and the workflows that consume them.
`cmd/ci-plan` builds the dependency graph from this registry and the checkout.
The selector returns a lane map and a structured test selection.
Each workflow receives its applicable part of that selection.

The graph includes these dependencies:

- Go production imports and test imports. A test-file change does not propagate through production imports.
- Package resources and deleted files. A new package without a known dependency selects broad validation.
- Fern imports, relative modules, re-exports, and literate modules.
- Test references through helper functions and shared declarations.
- A change to a test file of `internal/testing/e2e` or `internal/testing/e2ecompiler`
  selects the tests that refer to its declarations, at any depth. The
  `Test affected consumers` lane runs them. The lanes of the package run in
  their place when more than 40 tests are selected, or when the file has a
  function that no declaration refers to: `init`, `TestMain`, a fuzz target,
  a benchmark, an example, or the initializer of a blank variable.
- Workflow scripts and composite actions.
- Explicit inputs for dynamic reads, such as the grammar check over repository sources.

The unit lane runs affected packages and their reverse dependencies.
The printer group runs only when the selection includes the printer package.
Repository checks remain enabled for each PR.
A documentation-only selection runs these checks on x86-64 without a compiler build.
These packages use Go and repository tools without the wasm or cross-compilation toolchains.

The consumer lane runs exact test names on both Linux hosts.
It checks each name against the source and filters host-specific test files with the Go test list.
The Darwin workflow receives separate profiler, coreutils, native, fixture, and example groups.
Its native steps use the affected Darwin test names.
Tests with special environments or larger budgets retain their dedicated workflows.

Lint always checks CI configuration, test names, and Go format.
The selection controls Go analysis, Fern format, compiler source checks, and generated-source checks.
An application change checks the format of its changed Fern files.
A compiler change checks the format of the complete source tree.
Selective test commands disable the Go test cache because child processes read external source files.

Compiler, runtime, stdlib, and bootstrap changes retain broad downstream validation.
Shared CI or build inputs select the complete suite.
Unknown paths, incomplete diffs, and planner failures also select the complete suite.
The selector includes both paths of each rename.
A malformed registry fails `CI verdict`.

Main retains successful-lane reuse and compares each lane against its last successful input tree.
Unit-package and Darwin scopes use that same comparison.
This comparison includes source changes that queued main runs did not validate.
Manual runs request the complete suite.
The daily `CI audit` also requests the complete suite at 03:17 UTC.
The audit does not use PR path selection or main result reuse.

### Inspect and maintain the graph

Inspect a change with this command:

```sh
printf '%s\n' '["coreutils/cat.fern"]' | go run ./cmd/ci-plan
```

Use `go run ./cmd/ci-plan -full` to inspect the complete selection.
The JSON output lists components, lanes, unit packages, consumer tests, and Darwin groups.

Add each new workflow target to the registry.
Declare its Go packages, component dependencies, direct inputs, and Fern program roots.
Use `depends` for component dependencies.
Declare unbounded or computed test inputs under `opaqueTests`.
The planner rejects unknown fields, dependency cycles, and opaque declarations that name a missing test.
An undeclared source root selects broad validation.

### Compiler artifact cache

The shared setup caches complete `bin/fern` and `bin/fern-selfhost` artifacts.
The key includes the host, compiler sources, runtime, stdlib, diagnostic explanations, bootstrap sources, build scripts, Makefile, and toolchain lock.
The Makefile stages both binaries only after the shipped compiler build succeeds.
An exact restore installs them after checkout, so Make can reuse their timestamps.
The compiler retains the commit identifier from its original build.
Release and bootstrap verification disable this cache and build fresh binaries.

`go test ./internal/ciplan ./internal/testing/sourcelint` checks the graph and workflow contracts.
`make ci-selftest actionlint testnames` checks selector failures, main reuse, consumer execution, and workflow syntax.

## The report on a pull request

When a CI run of a pull request ends, `pr-ci-report.yml` puts the result in one
comment on the pull request (`scripts/ci-failure-report.mjs`). For a run that
failed, the comment names each failed job, its failed step and its failed
tests. Each test has the lines of its output, and a failure that is not a Go
test has the lines before the first error. A later run changes the same
comment, and a run that passes says so there. One failed lane cancels the rest
of a run, so the report also takes a cancelled run that has a failed job.

Two meta-gates keep the lane set honest, and they are inverses. `make testnames`
(`scripts/testname_gate.sh`) fails when a lane's `-run` names a test that does not
exist — a selector that matches nothing selects nothing, with exit 0.
`TestEveryGoTestIsSelectedByALane` (`internal/testing/sourcelint`) fails the other way:
it enumerates every `func Test*` in the tree and asserts some lane runs it. Only
the first question was ever asked, and four coverage holes stood behind it at
once (#8470, #8471, #8472, #8474).

The unit lane installs wasmtime and qemu-aarch64: the wasm and arm64 EXECUTION
tests in the unit packages `t.Skip` on a missing runtime, so without them that
whole family reported `ok` having run nothing.

## Networking foundations (#9853)

`TestSelfHostSyscall6IRX86_64` and `TestSelfHostSyscall6IRArm64` execute a
file-backed mapping at a nonzero offset through the self-host runtime's
six-argument syscall primitive. They verify mapped bytes, unmap/close results
and negative errno for a bad descriptor. `TestSelfHostArm64DarwinSyscall6`
executes the same probe on Apple Silicon in the macOS lane.
`TestSelfHostWasmUnsupportedBuiltins` verifies that both wasm drivers reject
the intrinsic before producing WAT. `TestSelfHostIRKindRegistry` pins its
stable op ID alongside the existing registry.

These tests prove the syscall floor needed by the networking runtime. They
do not establish socket correctness, leak freedom or a performance result.

Through the fern CLI the floor (`__syscall3` … `__syscall6`, `__store_u8`)
is gated by `TestNativeSyscallFloor` in `internal/testing/e2e`, one leg per ISA
(x86-64 and arm64),
`TestArm64DarwinNativeSyscallFloor` in the macOS lane, and
`TestSyscallFloorRefusedOnWasm`, which wants the E066 refusal to name the
callee. `TestSelfHostSyscallFloorX86_64` / `…Arm64` run the same probe
through the self-host driver. `TestSelfHostSandboxRefusesRunTimeSyscallNumber`
in `internal/testing/e2ecompiler` pins that `FERN_SANDBOX=1` records a literal
syscall number and refuses a run-time one rather than emitting a filter
that kills the program at its first call; the `sockets` case of
`TestSeccompDoesNotBreakWorkingPrograms` runs the self-host's Fern-bodied
socket helpers under the filter. The socket helpers themselves are gated by the
tests that were already on the builtins (`TestTcpLocalPortRoundTrip` on
every native leg, `TestArm64TcpListen`, the `Serve*` and `Fetch*` tests,
the Darwin lane).

`TestSelfHostBytesFloorX86_64` and `TestSelfHostBytesFloorArm64` run
`e2eharness.BytesFloorProbe`: a byte array shortened by `__arr_set_len`, and
an inline and a heap string read through `__str_bytes` with scratch to spill
into and without.
The bodies written on the floor, `tcp_recv_into` and `tcp_send_bytes`, are
gated by every socket, serve and fetch test that was already on the
builtins, on every backend.

The per-request gates of #9853's exit criterion A: `TestBumpPerRequest`
(built through the `fern` launcher, x86-64 and arm64) and
`TestSelfHostBumpPerRequest` (the self-host CLI under `FERN_STRICT_IR=1`,
x86-64) send requests on one keep-alive connection to a handler that answers `__heap_bump_bytes()`.
The native gates use 100k requests, and the ARM64 gate uses 10k under qemu.
The heap baseline requires at least one tenth of those requests and a Date header change.
A ten-second deadline bounds the wait for that clock tick.

The remaining nine tenths of the requests must retain the same heap high-water mark.
`TestBumpPerRequestWaitsForDateChange` covers fast requests that exceed the old count limit before the Date change.
These gates do not count allocations.

Two gates count those. `TestSelfHostFramingAllocs` counts the
framing path: what parsing a hello request from two call sites, as
`std/serve` does from six, with the one parsed before it as the parse's
`prev`, and serializing its reply into one builder kept across requests,
as `std/serve` does, allocate per request on x86-64, arm64 and wasm,
pinned per target as a ratchet. Its parse and serialize both read 0 on
every target.
`TestSelfHostServeAllocsPerRequest` and its `Arm64` and `Wasm` legs count
what every request still allocates through the rest of the serve loop: a
hello handler served on one keep-alive connection, `__heap_alloc_count()`
read through the server's own `/count` path around 100k requests on x86-64
and 10k on arm64 under qemu and on wasm under wasmtime, pinned at 0 on all
three (`docs/NET-P0-MESSAGE-LAYER-PLAN.md` §6). The pin is a ratchet the same
way: a count above it fails as a regression and one below it fails until
the pin is lowered. The slack it allows is per second of the run, for the
Date the loop reformats once a second.
`TestSelfHostServeSyscallsPerRequest` counts the same request's syscalls,
under ptrace, pinned at 3 the same way (the reactor wait, the read and the
send) with no `clock_gettime` among them: the clocks read through the vDSO
(#12537), where before it they were eight more per request.
`TestSelfHostVdsoClockNoSyscall` is the same zero for a program of 100k
bare reads. Both run on the host's own ISA only, x86-64 and aarch64 alike
(`ci.yml`'s self-host shards and `perf.yml`'s bench job each run on both):
under qemu the guest vDSO's `clock_gettime` is a trampoline that makes the
syscall, so an emulated leg would count one per read whatever the runtime
did.
`TestSelfHostRouterAllocs` (`internal/testing/e2ecompiler`) counts what
std/http/router adds to a request on x86-64, arm64 and wasm, pinned per
target as a ratchet: a literal route costs its handler alone, and a route
with one parameter adds the value's copy, the values array and the Params
record.
`TestSelfHostServeAllocsPerRequestTwoFetch` counts the same way around a
handler that makes two `plat.http` requests through a proxy, the nightly
two-fetch profile, over 10k requests on x86-64: the fetch client's
allocations with the loop's. It is a ceiling rather than a pin, like the
HTTP/2 leg, and fails both above it and eight or more below it.
`TestHTTPHandlerCensus` and its wasm and self-host twins are the leak
half: a bounded serve loop under `FERN_LEAKCHECK` frees what it allocated.
`TestServeListenFailure` and `TestSelfHostServeListenFailure` pin a server
whose port is taken: `serve.exit_code` answers 98 and the reason in words,
from the single loop and the supervisor. `TestServeListenErrorTyped` and
`TestSelfHostServeListenErrorTyped` pin the `Err(serve.ListenError)` itself,
with the port and `AddrInUse`, for the server's port single-process,
supervised and per worker under `reuse_port`, and for `metrics_port`. `TestEscapingMatchPayloadIsReclaimed` is #8003's gate,
the per-request leak of a match on a call result whose payload escapes.

`TestSelfHostArm64DarwinPoll` exercises the self-host kqueue helper with
inherited pipes and a loopback TCP listener on Apple Silicon. It checks ready,
timed-out, empty, negative, invalid and duplicate descriptors, the lowest
ready index, and zero/infinite timeouts. Every case requires balanced
`FERN_LEAKCHECK` counts and zero live bytes; descriptor reuse checks that
the helper closes each temporary kqueue. It runs under the macOS lane's
`TestSelfHostArm64Darwin.*` selector. This is the compatibility `poll` helper;
the persistent reactor has its own gates below.

`TestX86_64EprintWholeLines`, `TestArm64EprintWholeLines` and
`TestArm64DarwinEprintWholeLines` pin that `eprint`, and so `plat.log` on
the host platform, writes a line and its newline in one `writev(2)`: four
forked workers each print a thousand lines to one inherited stderr pipe and
every line reads back whole with every worker's count exact. Two writes per
line, the payload then the newline, let another worker's line land between
them, which is what the supervisor's workers logging to a shared stderr
would show as spliced JSON lines.

`TestMetricsServeInterp` and `TestMetricsSupervisedServeX86_64` pin
`serve.Config { metrics, metrics_port }`: the loop's request-duration
histogram by method and status, its connection counts and the handler's own
counter read back off the metrics port, together with `/healthz`, `/readyz`
and the 404 for anything else; the x86-64 leg runs two forked workers, so
the counts it reads are the supervisor's sum of the snapshots the workers
shipped down their pipes, and it proves no scrape reached a worker only in
that the sum arrives whole. `tests/stdlib/metrics_test.fern` in the stdtest
differential pins the exposition text, the merge and the scrape answers.

The examples lanes (`examples.yml` on arm64 Linux, `macos.yml` on Apple
Silicon, `make examples` locally) compile `examples/*.fern` and
`examples/tests/*.fern` and run each binary through `scripts/ci-run-example`
against `.github/examples-expected-exits.txt`; a `norun` row (the
`examples/api.fern` server) is built and linked but not run, and
`examples/tests/api_sim.fern` runs the same routes against a simulated
directory and must exit 0. `TestEveryExampleHasAnExpectedExit` keeps the
table and both directories in step.

### The bag boundary (E080)

`internal/check/ambient` refuses a function handed a `platform.Platform` that reaches a host
effect around it, over the call graph `internal/check/effects` builds. Its unit
tests pin the rule's shape: an effect through a helper is the handler's, a
function value named in the body is followed, a call through a value the walk
cannot name charges nothing, a platform's own methods are the route and not
handlers, and the platform is found by type in any position.
`TestCheckRefusesAmbientEffectInHandler` / `TestCheckAllowsEffectsThroughTheBag`
in `cmd/fern` pin that a bare `-check` runs it (it is target-independent) and
what the message carries: the chain and the platform method to call.
`TestSelfHostAmbientEffectDifferentialX86_64` runs the self-host checker and
the Go oracle's `-check` over the same programs and wants the same verdict,
site, handler, builtin and capability from each; the chain is not compared,
since the two walks order callees differently.
What nothing gates: a lambda that takes a `Platform` is not a handler in either
checker, and the self-host resolves a method call by name alone, so a
same-named method on another type is followed there and not by the oracle.

### Experiment 3: the HTTP codec as a `fip` plane

`TestFipHttpCodecAgreesAndDoesNotAllocate` in `internal/testing/e2e` compiles
`examples/fip/http_baseline.fern` and `examples/fip/http_fip.fern` for
x86-64 and runs both: the `fip` plane must report zero steady-state
allocations over 128,000 requests and the baseline must allocate, the two
must agree on the served and refused counts and on the digest over every
response byte, every one of the six refusal classes must fire, and both must
report a latency tail. `docs/FIP-HTTP-CODEC.md` holds the numbers the gate
protects. It does not measure throughput: a slower build passes.

### Experiment 4: the HTTP-like application pipeline

`TestFipHttpAppDisciplinesAgreeAndDoNotAllocate` in `internal/testing/e2e` compiles
`examples/fip/httpapp_baseline.fern`, `httpapp_fbip.fern` and
`httpapp_fip.fern` for x86-64 and runs all three: the two disciplined planes
must report zero steady-state allocations over 128,000 requests and the
baseline must allocate, the three must agree on every answer class, on the
final counter table and on the digest over every response byte, the table
must fill and refuse (256 live, a non-zero 503 count), both limits and both
application errors must fire, every one of the six refusal classes must
fire, and every variant must report a latency tail. `docs/FIP-HTTP-APP.md`
holds the numbers the gate protects. It does not measure throughput: a
slower build passes.

### The key/value core as a `fip` plane

`TestFipKVDisciplinesAgreeAndDoNotAllocate` in `internal/testing/e2e` compiles
`examples/fip/kv_baseline.fern`, `kv_pmap.fern` and `kv_fip.fern` for x86-64
and runs them at the default load and at 150% of the table's capacity: the
`fip` plane must report zero steady-state allocations in both runs, the two
conventional variants must allocate, all four reports (the persistent map runs
uniquely owned and with a live snapshot) must agree on the counters, the live
count and the digest over every response byte, the over-capacity run must
produce `full` responses, and every report must carry a latency tail.
`docs/FIP-KV-CORE.md` holds the numbers the gate protects. It does not
measure throughput: a slower build passes.

## std/net addresses and errors

`TestNetAddrInterp`, `TestNetAddrX86_64`, `TestNetAddrWasm` and
`TestNetAddrArm64` run one probe (`e2eharness.NetAddrProbe`) through
std/net's address and error layer: IPv4 and IPv6 text parsing with the
rejections RFC 4291 requires, RFC 5952 canonical rendering, the bracketed
`[v6]:port` form, the loopback / private / link-local / multicast /
unspecified predicates, IPv4-mapped unwrapping, the `Eq` / `Display` /
`error.Error` adoptions, and the errno table the compile target selects.
`TestSelfHostNetAddr` compiles the same probe with the production
self-host driver for x86-64, arm64 and wasm under strict IR with complete
semantic lowering required; `TestSelfHostArm64DarwinNetAddr` runs it on
Apple Silicon. `TestNetErrnosMatchStrerror` and
`TestNetErrorVariantsFollowErrnoList` (`internal/stdlib`) read the module
as data and pin its Linux, Darwin and WASI errno lists to
`internal/tables/strerror` row for row, and the `NetError` variant order to the
errno-name list.

`TestSocketCtl{Interp,X86_64,Arm64,Wasm}` and `TestSelfHostSocketCtl` run
probes over loopback on the socket controls, the datagram sockets and the
started connect, among them:
`e2eharness.SocketCtlProbe` on the raw `tcp_listen_with` /
`tcp_socket_ctl` builtins (a chosen backlog, `SO_REUSEPORT` with a second
listener on Linux, no-delay and keep-alive, a non-blocking read that
answers empty, a write-side shutdown the peer reads as EOF, the `-EINVAL`
of an unknown op, the wasm `-ENOTSUP` answers, and op 8's CPU steering of
a `SO_REUSEPORT` group: attached on Linux, `-ENOPROTOOPT` where the host
lacks the option, as qemu-user does, `-ENOTSUP` on Darwin and wasm, and
`tcp_accept_with` handing back a connection that is non-blocking when
asked), `e2eharness.AcceptWithCloexecProbe` on the compiled Linux targets
(the flags of an accepted descriptor read from `/proc/self/fdinfo`:
close-on-exec on both forms, non-blocking only when asked), and
`e2eharness.NetSocketOptsProbe` through std/net's `listen_with`,
`set_nodelay`, `set_keepalive`, `set_nonblocking`, `read` (the
`WouldBlock` of an empty non-blocking socket, the bytes written, then
`Ok(0)` at the end of the stream), `write` and `shutdown`, plus the
`AddrInUse` a second plain listener and the `ConnectionRefused` a dial of
the closed port report; `e2eharness.UdpSocketProbe` on the raw `udp_bind`,
`udp_sendto`, `udp_recvfrom` and `udp_connect` (two sockets on host-picked
ports, a datagram whose bytes and sender the receiver reads back, a reply
through a connected socket, a short buffer that truncates, the refused
second bind of a held port, the would-block of a non-blocking receive, and
the close of both), and `e2eharness.NetUdpProbe` through std/net's
`udp_socket`, `send_to`, `recv_from`, `set_peer`, `send`, `recv`,
`local_port` and `close`, plus the `AddrInUse` and the `WouldBlock`;
`e2eharness.UdpReuseProbe` on `udp_bind_with` (a second `SO_REUSEPORT`
socket on a held port, a datagram that arrives on exactly one of the two
and a second from the same sender on the same one, and the refusal of a
plain bind and of one with `reuse_port` false; on wasm the second
`reuse_port` bind refused too, since the flag is not read there);
`e2eharness.ConnectProbe` on `tcp_connect_with` and
control op 5 (a started connect settled by asking until it is no longer
`-EINPROGRESS`, then accepted and used both ways, and the
`-ECONNREFUSED` a connect to the closed port ends with, whether it fails
as it starts or once it settles), and `e2eharness.NetConnectProbe` through
`connect_start`, `connect_result` and `connect`. Each checks the
received bytes, not only their count. `TestSocketV6{Interp,X86_64,Arm64,Wasm}`,
`TestArm64DarwinSocketV6`, `TestSelfHostSocketV6` (x86-64, arm64 and wasm)
and its Darwin twin run `e2eharness.SocketV6Probe` and `NetV6Probe` over
`::1`: a listener, a dial and the reply read back, two datagram sockets
whose sender comes back as family 6 with its sixteen bytes, and a
connected reply; off wasm, a `::` listener and a `::` datagram socket from
`udp_bind_with` each take an IPv4 peer, reported v4-mapped. The IPv6 leg is the one gate with a skip rule: where Go
itself cannot listen on `::1` the probe must answer "nov6" and the test
skips, and everywhere else it must pass. `TestUnixSocket{Interp,X86_64,Arm64}`,
`TestArm64DarwinUnixSocket`, `TestSelfHostUnixSocket` and its Darwin twin
run `e2eharness.UnixSocketProbe` and `NetUnixProbe` over a socket file
under /tmp (a listener, a connect, both directions through the tcp verbs,
the refused second listener, the `ENOENT` of a removed path and the
`ENAMETOOLONG` of a path too long for the address); `TestWASMUnixSocketRefused`
pins the E066 the `unix` capability draws on wasm32-wasi.
`TestReactorFloor{Interp,X86_64,Arm64,Wasm}`, `TestArm64DarwinReactorFloor`,
`TestSelfHostReactorFloor` (x86-64, arm64 and wasm) and its Darwin twin run
`e2eharness.ReactorProbe`: a readiness set watching a listener and a
connection, the waits that report the accept, the bytes, the writable side
and the peer's close, `tcp_recv_into`'s bytes and its -EAGAIN when nothing
is queued, the quiet timeout, and the -EINVAL of a refused op or event
buffer; a wait is checked for the pair it must contain, since a host may
report readiness spuriously. `TestReactorSignal{Interp,X86_64,Arm64,Wasm}`,
`TestArm64DarwinReactorSignal`, `TestSelfHostReactorSignal` and its Darwin
twin run `e2eharness.ReactorSignalProbe`: SIGUSR1 watched, delivered by a
child shell (subprocess on the interpreter, fork and exec natively) and
reported as (-signal, 1) twice over, unwatched and watched again, and the
-ENOTSUP wasm answers. `TestSimReactor{Interp,X86_64}` pin the sim leg of
the Driver's reactor half (`e2eharness.SimReactorProbe`: the virtual clock
advancing to a scripted readiness or the timeout, interest bits selecting
it, an unwatch dropping it). The serve loops run on the reactor, so every
serve, fetch and handler-census gate below exercises it.
`TestSelfHostHeldConnectionsHeapBoundX86_64` is the per-held-connection
bound of #9853 and #9854: a serve loop whose handler
answers `__heap_bump_bytes()` holds 64 idle connections, then 64 more, and
the growth the second batch cost must be under 1 KiB per connection (the
first batch carries the table's one-time growth, so the bound is on the
second). It holds three shapes on a server each: connections accepted and
never used, connections kept alive after one served request, which is
the exit criterion's idle keep-alive connection, and connections each with
a request whose handler is parked on the fetch upstream's `/hold` target
(P3's suspended handler, `docs/NET-P3-SUSPENSION-PLAN.md` §4 slice 5),
released at the end so every parked handler is seen to answer; and a
fourth shape parks the same handlers on the streams of one prior-knowledge
HTTP/2 connection (P6, `docs/NET-P6-HTTP2-PLAN.md` slice 8), so the growth
is a parked stream's. The self-host's loop costs 992 bytes per connection
for the first two, about 7.0 KiB per suspended handler under an 8 KiB
bound (the connection's own cost plus the flight, the task's record and
save area, and the fetch client's request, pooled connection and parked
frames), and about 8.0 KiB per parked stream under a 12 KiB bound (the
handler's cost without a connection, plus the stream's slot in the state
machine and the request it handed over, about 2.5 KiB together).
`scripts/net-bench` records all three figures nightly as
`net/fern/held.bytes_per_connection`, `.bytes_per_suspended_handler` and
`.bytes_per_stream`. The test compiles with the production driver:
the per-module driver's older lowering keeps an array of arrays it cannot
prove fresh, so the connection table it rebuilds per accept leaks there
by that lowering's design, and a gate on it would measure the lowering
rather than the loop.
`TestSelfHostSocketCtl` compiles them with the production self-host
driver for x86-64, arm64 and wasm under strict IR with complete semantic
lowering required (it is what caught the self-host socket receive body
adopting its buffer before the copy loop, #10486; the rest of that idiom
in asmcore is `TestSelfHostRawOwnerAfterLastRead`'s, below);
`TestSelfHostSupervisedServeReusePortWorkers` serves
through two workers binding their own `SO_REUSEPORT` listeners and prove
a replacement worker binds anew after a trap.
`TestSelfHostServeHandlersOverlap` is the blocking-handler conformance case
of #9851 §5 as #9857 flipped it: a one-worker server whose handler waits on
`plat.http` to an upstream answering after 100 ms parks that handler, so a
hello on a second connection is answered inside the upstream's delay, two
such handlers on two connections finish inside one delay, two requests
pipelined on one connection are answered in order, and a client that goes
away mid-wait leaves the worker serving before and after its upstream
answers. The interpreter keeps the blocking fallback, so only the compiled
build is held to it.
`TestSelfHostServeStreamBodies` (x86-64, and `…Arm64`) is the streamed
request body's gate (`e2eharness.StreamBodiesServerSource`,
`serve.Config.stream_bodies`): an upload sent slowly holds nothing — a
hello on another connection is answered while the body is still arriving —
and then the sequential checks: a chunked upload with a request pipelined
behind it answered in order, a stalled body answered 408, a chunk past the
cap answered 413, `Expect: 100-continue` invited only when the handler
reads and never by one that refuses, a client gone mid-body leaving the
worker serving. `TestServeStreamBodiesSequentialInterp` holds the
interpreter's blocking fallback to the sequential checks alone.
`TestSelfHostTaskScheduler` is the suspension pass's gate
(`docs/NET-P3-SUSPENSION-PLAN.md` §4, slice 2): `e2eharness.TaskSchedulerProgram`
parks a task twice, three calls deep, inside a loop and a branch, with a
string held across both parks, drives it by hand through `task_resume`, and
then runs the same functions with no task; the self-host's x86-64 and arm64
output must show both parks and the readiness word reaching every frame.
`TestSelfHostFetchTask` is slice 4's gate: `e2eharness.FetchTaskProgram`
runs a `fetch.send` to the harness upstream's 100 ms `/slow` target inside a
task, fetches `/plain` from the program's own loop while the task is parked,
and waits on the task's wait set itself; the self-host's x86-64 and arm64
output must show the task parked and the plain fetch answered first.
`TestSelfHostTaskCombinators` is slice 6's gate: `e2eharness.TaskCombinatorsProgram`
waits with `async.wait` on a `race`, a `gather` and a `with_deadline` of
spawned tasks that park on timers, and on a `gather` of plain futures,
inside a task driven by hand. Then it cancels a second task from outside
while its race is parked. Every entry has a `defer`. The self-host's x86-64 and arm64 output
must show the race's loser and the deadline's late entry cancelled through
their defers, the parks the task made, and the outer cancellation reaching
both children.
`TestSelfHostTaskFrame` pins what a parked frame keeps
(`e2eharness.TaskFrameProgram`): `str` views of a parameter's and of a
local string, a byte view and a closure sharing a mutated scalar with its
frame, all read after a park, answer the plain run's figure on x86-64 and
arm64.
`TestSelfHostTaskPortable` is the task runtime's gate on every target
(`e2eharness.TaskPortableProgram`): the parks nap on a bound alone, so no
descriptor is needed, and an i64, an f64 and a string are held across them;
the self-host's x86-64, arm64 and wasm output must show both parks and the
plain run's figure. The wasm leg embeds `cmd/fern/wit`'s world and adapts
the module before wasmtime runs it. `conformance/cases/tasks_agree_without_a_scheduler` is
the row that holds the two lowerings to one answer: the task combinators
and a hand-driven task called from `main`, built so nothing depends on
which entry runs first, the same bytes on the interpreter, the Go
compiler's x86-64 and arm64 and the self-host's x86-64 and arm64 (the
self-host wasm fixture leg runs the core module without the preview-2
clock the naps subscribe to, so that leg is waived to the task-portable
gate above).
`TestSelfHostSimTasks` is the sim's task gate (`e2eharness.SimTasksProgram`):
three handlers' `plat.http` calls over a `SimPlatform` run as tasks under
`sim.run_tasks`, parking in virtual time, one cancelled while it waits; the
self-host's x86-64, arm64 and wasm output must be the same bytes — the
handlers finishing in virtual-time order, the cancelled one's fetch
answering `cancelled`. It is the only gate on `FetchError.Cancelled` reaching
a handler.
`TestSelfHostArm64DarwinSocketCtl` and `TestArm64DarwinSocketCtl` run them
on Apple Silicon (the Darwin socket leg of #9853, which `macos.yml` selects
by the `TestArm64Darwin` prefix). `TestSelfHostServeConfig` serves through
`serve.run` with a backlog of 4 and `SO_REUSEPORT`, and prove the
option reached the kernel by binding a second `SO_REUSEPORT` socket to the
served port while the loop answers. A wasi:cli/run
component reports only 0 or 1, so the wasm legs read the probe's "ok" on
stdout instead of the exit code. `TestWasmSocketSetupReclaimsOnError` and
its self-host twin write each wasi:sockets result's error-code at the byte
the canonical ABI names, so a helper reading the wrong one fails there
rather than reporting whatever the return area held. The std/net address
gates above cover text and tables only: no socket is
opened, so they say nothing about what a primitive reports at runtime.

## HTTP Content-Length parsing

`TestHttpContentLength*`, `TestArm64DarwinHTTPContentLength`,
`TestSelfHostHTTPContentLength` and `TestSelfHostArm64DarwinHTTPContentLength`
exercise the public request parser against an unbounded decimal oracle.
The corpus includes lengths that wrap to zero or small positive i32 values,
leading zeros, incomplete bodies, duplicate Content-Length, Transfer-Encoding,
and acceptance/rejection at the body limit. It runs in the interpreter, on
x86-64, arm64 and arm64 Darwin, and on WebAssembly; the self-host legs require
complete semantic lowering. The decimal parser must reject overflow before
multiplication, so the later body limit never sees a wrapped length.

## Native compatibility poll storage

`TestPollScratchReclaimed` checks the poll helpers, built through the `fern`
launcher, on x86-64 Linux and ARM64 Linux.
`TestArm64DarwinNativePollScratch` covers the Darwin helper on Apple
Silicon. Each exercises empty, negative and invalid descriptors, a timeout,
readiness and first-index selection. Duplicate descriptors must return the
lowest index. A failed registration must not hide a ready descriptor or block
on another idle one, even with an infinite timeout. Repeated calls must balance
allocations and frees, leave zero live bytes and produce no RC underflow. These gates
cover temporary poll buffers; they do not establish leak freedom for a whole
HTTP server.

## WASI poll storage

`TestWasmPollGuestStorage` and `TestSelfHostWasmPollGuestStorage` exercise
32 calls per host case through the production poll helpers and allocator.
Cases include empty results, first-ready indices zero and one, multiple
returned indices, and timeout-only readiness. Both legs' finite-wait
cases require exactly one drop of the created timer, including handle zero;
caller pollables remain borrowed. Repeated calls must stop growing the heap.
`TestWasmPollLifecycleCensus` and `TestSelfHostWasmPollLifecycleCensus` also
run real timer polls and require balanced allocation counts with zero live
bytes. Both direct `wasm_poll` and compatibility `poll` are covered.
Host fixtures check the exact timer duration at zero, finite and maximum
`i32` milliseconds, with negative timeouts creating no timer.
`TestWasmPollDeadlines` and `TestSelfHostWasmPollDeadlines` run real ready,
pending and empty pollable lists. They require correct deadline results,
monotonic lower bounds, and zero live heap storage after 32 waits.

## HTTP handler ownership through semantic lowering

`TestSelfHostHTTPHandlerCensus` and `TestSelfHostArm64DarwinHTTPHandlerCensus`
bound the existing std/serve accept-loop body to 32 requests and run it through
the production self-host compiler. They verify every HTTP response, require
the compiler to produce every reachable declaration through semantic lowering,
and require equal allocations/frees with zero live bytes. Linux x86-64, ARM64
and native Darwin run the same fixture; QEMU is permitted for correctness.
`TestHTTPHandlerCensus`, `TestArm64DarwinHTTPHandlerCensus` and
`TestWasmHTTPHandlerCensus` run the same fixture built through the `fern`
launcher (x86-64 and arm64, native Darwin, and real wasi:sockets), the
bounded-serve exit criterion of #9853.

`TestSelfHostServeShutdownDrainsAndExitsClean`,
`TestSelfHostServeShutdownAbortsAtDrainDeadline`,
`TestSelfHostSupervisedServeForwardsShutdown` and
`TestSelfHostServeInheritsListenFds` pin the shutdown (#9854): after SIGTERM
a request in flight is answered with close, the readiness path answers
503 within the grace, an idle keep-alive connection is closed and the
process exits 0; a request that never completes is cut off at the drain
deadline and the process exits 1; the supervisor forwards the signal to
two workers and exits 0 once they drained, logging no death; and a
listener handed in through `LISTEN_FDS` is served. The scenarios are
`internal/testing/e2eharness/serve_shutdown.go`'s.
`TestSelfHostSupervisedServeWorkersServeSideBySide` pins two workers over
one listener answering side by side and surviving one worker's death, and
`TestSelfHostSupervisedServeHandlerStallsItsWorker` the converse on one
worker: a request behind a /slow that computes for 1.5 s waits for it,
since a park needs a wait and a busy handler has none (the waiting
handler's case is `TestSelfHostServeHandlersOverlap` above);
`TestSelfHostSupervisedServeOneWorkerPerCPU` counts the default worker set
against the processing units, and
`TestSelfHostSupervisedServeShutsDownAfterBurst` requires every one of four workers to exit on SIGTERM after a burst of
connections over the shared listener.
`TestSelfHostServeResponseRateCutsStalledReader` and
`TestSelfHostServeResponseRateKeepsSteadyReader` pin the minimum data rate on the write side: an 8 MiB
response to a reader that stops reading is cut off after the grace, and
one to a reader pacing itself above the rate goes out whole however long
it takes, which needs the socket's send queue (`tcp_socket_ctl` op 6)
rather than a writable event for the peer's progress.
The remaining serve-loop scenarios live in
`internal/testing/e2eharness/serve_scenarios.go` as well, each a server program
and a client-side check, driven by the tests in
`internal/testing/e2ecompiler/self_host_serve_test.go`; `internal/testing/e2e` keeps only
the interpreter legs.
`TestSelfHostServeInitProvidedState`, with `TestSelfHostServeHandleOnly`,
pin the `main` the compiler synthesises for a handler program that
writes none (`flatten.with_handler_main`; the Go checker synthesises the
same for the interpreter): it serves on `PORT` and threads `init`'s state.
`TestSelfHostServeResultHandler` and
`TestSelfHostServeStatefulResultHandler` pin the handler that answers a Result: the
compilers wrap it so `?` fails into an RFC 9457 problem and the state
survives the failure; `TestResultHandlerIsAdapted` (`internal/check/checker`)
pins the rename and the wrapper's shape. `TestSelfHostServeShutdownHook`
pins the `shutdown(reason, state)`
hook: after two requests and SIGTERM the hook reports "sigterm" and the
count; `TestSynthesisedHandleMainWiresShutdown` and
`TestSynthesisedHandleMainTakesInitOptions` (`internal/check/checker`) and
`TestSelfHostHandlerStateX86_64` pin the wiring, the `init(plat)` and
`(serve.Config, S)` shapes, and the E075 pairing in both checkers. The
synthesised main serves under the supervisor, so every handler-program
server test above runs its workers through `serve.supervise*`; the
stateful ones answer `workers: 1` from `init` so the count each request
sees is deterministic. On wasm32-wasi, which has no processes, the
synthesis serves single-process: `TestSynthesisedHandleMainFollowsTargetProcesses`
(`internal/check/checker`), `TestHandlerKindsMatchWhatTheCompilerAccepts` and
`TestSelfHostWasiCliHandlerProgramBuilds` pin that in both front ends.
`TestServeStreamingBodyInterp` and `TestSelfHostServeStreamingBody` pin
the produced bodies: a three-million-byte
file streamed whole under its length on a keep-alive connection, a chunk
producer under chunked transfer coding and close-delimited over HTTP/1.0,
an empty chunk skipped, and a bare head for HEAD.

`TestHTTPCorpus` runs the request fixtures of llhttp and httparse and this
repository's request-smuggling cases (`internal/testing/e2e/testdata/http-corpus`,
522 requests, its README for the columns and the sources) through
`http.parse_request_framed` on the
interpreter, checked against the verdict pinned beside each request, and on
wasm, x86-64 and arm64, checked against the interpreter;
`TestSelfHostHTTPCorpus` is the same program through the self-host compiler
(#9854). The pin is std/http's own rule, so the corpus file is where a
disagreement with the upstream parser is recorded, and a changed pin is a
parser change that has to be meant (`FERN_HTTP_CORPUS_DUMP=1` re-records).

`TestHTTPKeepAlive`, `TestArm64DarwinHTTPKeepAlive`, `TestWasmHTTPKeepAlive`
and the self-host `TestSelfHostHTTPKeepAlive`, `TestSelfHostArm64DarwinHTTPKeepAlive`
and `TestSelfHostWasmHTTPKeepAlive` drive the same bounded loop with
`e2eharness.HTTPKeepAliveRequests` (#9854), over a loop whose cap is 200
requests per connection and whose read deadline is 300 ms: a pipeline
of 200 requests in one write, answered in order across several waits (the
loop's burst is 32 per event, so the rest come from the backlog) and closed
by the cap; an HTTP/1.0 request and a `Connection: close` request each
ending their own connection; a pipeline of 33 requests whose peer
half-closes behind them, one more than the burst so the last is answered
from the backlog on the next wait, all answered and the connection then
closed (whether that last answer says `close` is a race with the end of
stream on the wire, so either is accepted there); a complete request with
the start of another behind it, which the read deadline must close rather
than the idle span; a pipeline of 33 requests whose handlers (pure work,
since a handler may not sleep around its Platform bag) together outlast
that deadline, all of which must be answered (the deadline bounds the wait
for the peer, not the handlers), and whose peer half-closes behind them,
so the last, read from the backlog after the end of stream, must say
`close` and be followed by the close;
a pipelined request answered to a peer that has reset the connection,
whose failed write must close it before the request behind it is answered
(the handler reports that request on stderr, which fails the run); a
request with a malformed one pipelined behind it (a bare LF ends its
request line), whose first response must say `close` and which is then
closed with no response to the second;
a request of 101 header fields, answered 431 by the loop itself and
closed; an HTTP/1.1 request without a Host, answered 400 and closed; a
body past the cap, answered 413 before it arrives and closed; a chunked request
with a request pipelined behind it, whose decoded body the handler echoes
and whose framing must leave exactly the second request to answer; a HEAD
with a GET pipelined behind it, answered with the Content-Length and none
of the body, then a 204, answered with neither; a request whose header
block says `Expect: 100-continue`, answered `100 Continue` before its
body is sent and then with the body's echo, and one whose expectation
the server cannot meet, answered 417; an HTTP/1.0 keep-alive request
followed by an HTTP/1.1 one; a body delivered in pieces over twice the
read deadline but well above the minimum body rate, answered with its
echo, and one trickled below the rate, closed at the read deadline
without a response; and, with the loop capped at two open connections,
a third connection's request unanswered until one of the two closes.
Every response's `Connection` and
`Date` are
checked, every close the server owes is read as EOF (a connection the
server merely left open fails), and the census must balance. The bounded
loop these and the census twins run stops only once every connection is
gone: a persistent connection outlives its response until the client's
close arrives, and on wasm an open connection owns a heap record, so a
loop stopped on the count alone left the last one to the exit sweep and
read as a leak. Blind to the idle timeout, which no client here waits out.

`TestReactorFloorWasm` runs `e2eharness.ReactorProbe` under the leak
census: its would-block and end-of-stream reads are the empty lists the
host lowers through `cabi_realloc`, and a zero-size request answered with
a block from the allocator was a count nothing gave back (#10608). x86-64
and arm64 take no such list and their legs stay count-free.
`TestLeakCheckPairPayloadBorrowedArgX86_64` and its arm64 twin run std/http's
header-loop shape under the x86-64 and arm64 leak census: a pair-form match payload
handed to a callee that only borrows it (`HeaderMap.append`, which retains
the value it keeps) must still be released by the arm (#10669).
`TestWasmClockCensus` runs each clock builtin, and the date formatter
over the wall clock, a hundred times under the same census: the wall-clock
helpers read the host's datetime record through a scratch block they
allocate, and one not given back was a block per read (#10666), which
the serve loop's once-per-wait `Date` turned into a block per wait.
`TestSelfHostWasmSemanticTCPPollable` separately checks semantic lowering and
live socket subscription/drop on WASI. `TestSelfHostWasmHTTPHandlerCensus`
runs the bounded handler against real WASI sockets, with a guest-selected
ephemeral port and the same response and ownership assertions. External
Preview 1 adapter stacks use separate memory pages, outside the Fern heap
census; this does not claim zero live WebAssembly linear memory.

The x86-64 and arm64 handler fixture catches missing builtin contracts or
ambiguous deadline operand widths, which the semantic lowering refuses. It
does not establish zero allocations per request or throughput.

## WASI socket lifecycles

`TestWasiSocketErrorTableParity` pins all socket error discriminants to the
vendored WIT and the self-host table. `TestSelfHostWasiSocketErrors` injects errors through the emitted TCP listener.
It covers all 21 host error cases and an out-of-range byte. In particular,
WASI's zero-valued `unknown` must return a negative errno, never success.
Live TCP connection/server and UDP component tests cover helper inclusion and
host integration. These gates do not establish socket resource reclamation.

`TestWasmSocketSetupReclaimsOnError` and
`TestSelfHostWasmSocketSetupReclaimsOnError` replace host imports in compiled
core modules with an ownership-tracking host stub. Every setup stage can fail;
zero and nonzero resource handles exercise the same cleanup. Successful TCP
setup must transfer ownership, while UDP success and errors release their
socket and streams. Child resources must be dropped before their parent and
double drops trap. Guest-memory scratch reclamation is outside these gates.

`TestWasmSocketCloseZeroHandles` and `TestSelfHostWasmSocketCloseZeroHandles`
extend that host stub through `tcp_close`: listener, connect and accept must
release all owned resources, including valid handle zero. A separate presence
word distinguishes absent listener streams from live connection streams.

`TestWasmSocketGuestStorage` and `TestSelfHostWasmSocketGuestStorage`
repeat each TCP success/failure case 32 times. After the first operation,
the heap high-water mark must stay flat. Each operation allocates one
return area, reused as the successful connection record and released by
close, or released immediately on error. Host resources still pass the
same ownership checks. The self-host gate also validates a close-only
module so reclamation does not depend on a constructor pulling in the heap.
These tests do not establish reclamation for UDP or stream-I/O scratch.

The same repeated-operation gate covers `tcp_local_port` success and error
returns using a borrowed socket: IPv4 port zero and IPv6 port 65535 must
survive scratch reclamation, without dropping the caller's socket.

`TestWasmTcpLifecycleCensus` and `TestSelfHostWasmTcpLifecycleCensus`
run 32 real WASI loopback lifecycles: listen on an ephemeral port, query it,
connect, accept, and close both connections and the listener. Both allocator
censuses must report nonzero, balanced allocations and zero live guest bytes.
This covers socket records and setup/local-address scratch; it does not
exercise stream I/O, UDP, or the lifetime of the instance-network capability.

`TestWasmUDPGuestStorage` and `TestSelfHostWasmUDPGuestStorage` repeat
UDP sends through the ownership-tracking host stub. Every setup/send failure
and successful send must stop growing the heap after warmup, including empty,
inline and heap-form payloads and malformed addresses. Borrowed input strings
must retain their contents. `TestWasmUDPLifecycleCensus` and
`TestSelfHostWasmUDPLifecycleCensus` send 32 real loopback datagrams per payload
form, verify every payload at the receiver, and require balanced allocator
counts with zero live guest bytes.
The self-host census composes its Preview 1 adapter with
`--realloc-via-memory-grow`: the adapter's component-lifetime stack pages
stay outside the Fern allocator census. This does not measure total linear
memory or remove the adapter's stack overhead.

`TestWasmTCPSendGuestStorage` and `TestSelfHostWasmTCPSendGuestStorage`
cover empty, inline, heap and chunked sends with bounded heap growth. A host
stub reads every submitted byte and returns success, closed, or an owned error
resource with handle zero/nonzero, including failures after the first chunk.
Owned errors must be dropped exactly once. `TestWasmTCPSendLifecycleCensus`
and `TestSelfHostWasmTCPSendLifecycleCensus` verify complete real TCP payloads
over 32 connections and require zero live Fern heap bytes after close.

`TestWasmTCPRecvGuestStorage` and `TestSelfHostWasmTCPRecvGuestStorage`
exercise returned data allocated through the real canonical allocator, empty
success, closed streams and owned errors with handles zero/nonzero. Repeated
reads preserve bytes and stop growing the heap after warmup. Nonpositive read
limits must return empty arrays without calling the host. The corresponding
`TCPRecvLifecycleCensus` tests read real loopback data through EOF, including
payloads crossing a read-buffer boundary, and require zero live Fern heap bytes.

## Native socket setup ownership

`TestNativeSocketSetupReclaimsDescriptors` and its `TestSelfHost` twin
exercise failed binds and connects on x86-64 and ARM64 Linux, including QEMU.
The `Arm64DarwinSocketSetupReclaimsDescriptors` tests cover native Darwin.
The Go-compiler legs run x86-64 and arm64 Linux; self-host tests
compile through the production driver with strict IR enabled.

Each probe repeats a setup failure 32 times and requires the kernel to reuse
the next available descriptor, including descriptor zero. It also checks
the original errno. A separate probe exhausts a bounded descriptor limit
and verifies that socket-creation failure leaves existing listeners open.
These are descriptor ownership checks, not throughput or heap-allocation
measurements. Listen failure cleanup is not fault-injected by these probes.

## Native TCP send errors

`TestNativeSocketSendSuppressesSIGPIPE` and its self-host twin inherit a real
TCP socket, shut down its write half, and require 32 consecutive sends to
return `-EPIPE` without terminating the process. Their Darwin counterparts
run on native Apple Silicon. Linux covers x86-64 and ARM64, including QEMU,
through the `fern` launcher and the strict-IR self-host production driver.
Empty, inline, heap, and 4097-byte payloads also cover successful sends,
exact received bytes, and invalid-descriptor errno. These tests do not yet
exercise pending-write buffers or nonblocking backpressure.

## Native TCP lifecycle allocation census

`TestNativeTCPLifecycleCensus` and its self-host twin run 32 complete local
listen/connect/accept/send/read-through-EOF/close cycles. Payloads cover
empty, 1-byte, 7-byte and 4097-byte messages. The same corpus checks failed
receives and nonpositive receive limits. Every case requires exactly one
allocator report, equal allocation and free counts, and zero live bytes.

Linux x86-64 and ARM64 run through the `fern` launcher and the strict-IR
self-host driver, including QEMU. The `Arm64DarwinTCPLifecycleCensus`
tests cover native Darwin through both. These tests measure primitive
ownership; they do not prove bounded HTTP handlers, zero-allocation framing,
or native throughput. The Wasm lifecycle census is a separate gate.

## Runtime bodies adopting a raw block before their last read of it

`TestSelfHostRawOwnerAfterLastRead` compiles one program with the
production self-host driver for x86-64 and arm64 under `FERN_LEAKCHECK`
and requires every answer plus a balanced count. The runtime bodies in
`asmcore.fern` give a `__raw_alloc` block back by binding a string over it
that nothing reads, and the semantic lowering releases such an owner at
its own step, so a body that bound it before its last raw read of the
block read memory the freelist had handed out again (#10486). The program
picks the sizes so the released block is the one the next allocation
pops: `remove_dir_all` over a directory whose one child has a name of 1
to 20 bytes (its child path shared the path buffer's class, and the final
rmdir named the child, so the directory stayed behind), `read_file_bytes`
at every length from 1 to 80, the `NotFound` path of `read_file`,
`open_reader` and `remove_file` at every length from 1 to 40, `cpu_count`
and `getgroups`. The fs reclaim gates
(`TestSelfHostFsPathBufferReclaimX86_64`,
`TestSelfHostFsErrorPathBufferReclaimX86_64`) run the same leaves through
the `asm_ir_run` driver, whose AST lowering releases at scope exit and
reads a param passed to any call as escaping: a body has to hold on both,
which is why `__fern_path_copy` indexes its owner rather than taking its
pointer. Blind to a body whose late read has no observable answer at the
sizes chosen, and to the wasm bodies, which are `wasm_ir.fern`'s own.

## Generated digest sources

The lint lane runs `make digest-check` on every PR and main push. It compares
the generated region of `internal/stdlib/std/crypto.fern.md` with
`scripts/gen_digests.py` without writing the file. A stale region or missing,
duplicated, or reversed markers fails the gate. Tests also prove a deliberate
generated edit is rejected while handwritten content outside the markers is
preserved. Missing `uv` or a failed generator is a failure, not a skip.

Regenerate with `uv run --no-project scripts/gen_digests.py`. Digest test vectors
remain the separate check of algorithm correctness; this gate checks that a
future regeneration cannot silently overwrite a hand-applied fix (#9057).

## The memo of the checker

The checker keeps the answers of its queries on a call in a memo
(`QueryMemo` in `compiler/checker.fern`). An answer is for one query, one
scope, one call and one destination type. Three gates keep the memo exact.

`make ast-eq-check` runs in the lint lane. The memo compares two calls by
value with `compiler/asteq.fern`. `scripts/gen_ast_eq.py` writes that file
from the declarations in `compiler/ast.fern` and `compiler/typeinfo.fern`.
The gate fails when the file is not current. Thus a new field of a syntax
node cannot stay out of the comparison. Regenerate the file with
`uv run --no-project scripts/gen_ast_eq.py`.

`TestCheckerScopeCopiesTakeANumber` (`internal/testing/e2ecompiler`) reads
`compiler/checker.fern`. The memo reads the number of a `Scope` as the
identity of the scope. The test fails when a copy of a `Scope` with a change
keeps the number of its source.

`TestSelfHostCallNestChecksInPolynomialTime` checks nests of generic calls
at one depth and at twice that depth. It fails when the time grows more
than sixteen times. One of its nests is a call in an array literal. The time
of that nest grows as the cube of its depth, which the test permits.

One nest is a `match` value in an array literal. The tree of a `match` holds
the body of each arm two times: in its lowered form and in its written arms.
The comparison reads the body in the lowered form only (`WRITTEN` in
`scripts/gen_ast_eq.py`). A walk that reads the two copies is exponential in
the depth of the nest.

`TestSelfHostCheckOfACallOnALargeValueIsFast` checks a generic call on a
nest of 21 `match` values. A comparison reads a limited number of nodes
(`LIMIT` in `scripts/gen_ast_eq.py`). The memo keeps no answer for a call
above the limit. The test fails when the memo compares such a call again and
again.

## The constant-time gate

`__ct_secret(b)` tells valgrind's memcheck that the bytes of `b` are
undefined and `__ct_public(b)` that they are defined again, through
valgrind's client-request sequence, which does nothing outside valgrind.
Memcheck then reports any branch or address computed from a secret byte.
`TestSelfHostCtGateX86_64` (`internal/testing/e2ecompiler`) compiles probes
with the self-host CLI and runs each one natively and under
`valgrind --error-exitcode=3`: a secret byte steering a branch or an index
must exit 3, a secret used branch-free and then declassified must be clean,
and `std/crypto/chacha20poly1305`'s and `std/crypto/aes_gcm`'s seal and
open over a secret key and plaintext must be clean, where `open`
declassifies only its tag verdict. The AES-GCM case runs AES-128 and AES-256,
so it covers the AES-NI and `pclmulqdq` kernels; memcheck tracks definedness
through both.
Valgrind decodes no SHA extension instruction on x86-64, so the x86-64 gate
compiles its probes with `FERN_DEBUG_NO_SHA_EXT=1`. SHA-256 and SHA-1 then
take the rounds of std/crypto, and memcheck checks the code around them.
The gate does not run the SHA-NI kernels, which have no branch and no
address that a message byte sets.
`TestSelfHostCtGateArm64` is the same on an arm64 host, where valgrind
decodes the SHA-2 instructions.
`TestSelfHostCtMarksArm64` (under qemu), `TestSelfHostCtMarksWasm` and
`TestSelfHostInterpCtMarks` (both interpreters) run the same probes where the
marks are no-ops, so each must answer as it would unmarked. The gate runs
in `perf.yml`'s bench job on both ISAs, which installs valgrind and sets
`FERN_REQUIRE_VALGRIND=1`; memcheck cannot run a binary under qemu, so each
runner gates its own ISA. It proves only what the probes execute: a
secret-dependent path the inputs do not take is not reported. Every later
crypto kernel adds its own case.

The ChaCha20-Poly1305 probe seals and opens 1000 bytes. Thus it reaches the
groups of the fused kernels on x86-64 and on arm64. In these groups, Poly1305
runs among the ChaCha20 rounds. The probe also gives the 1000 bytes to
`chacha20_xor` and `poly1305`. Thus it reaches the ChaCha20 kernel's groups
of eight blocks. It also reaches the x86-64 Poly1305 kernel's groups of four
blocks.

The AES-GCM kernels (`__aes_expand_key`, `__aes_ctr32`, `__aes_dec_blocks`, `__ghash`, and the
in-place pair `__aes_gcm_seal_into` / `__aes_gcm_open_into`) are checked on
their own against known answers on every target by
`TestSelfHostAESGCMKernelsX86_64`, `…Arm64` (qemu), `…Wasm` and
`TestSelfHostInterpAESGCMKernels` (both interpreters). The answers are
FIPS-197's key schedules and blocks, GCM's test case 2 GHASH, test cases 4
and 16 sealed and opened in place, a counter whose low word wraps, and the
inverse cipher for each key size. Every
length to 80 bytes is also covered, which crosses each kernel's unrolled
stride and partial last block. Seal and open are held to what the separate
kernels compose to, under a sequence number folded into the nonce. An open
must leave its verdict byte 1 for a changed tag, ciphertext or aad byte and
for the wrong sequence number; a buffer with another holder, or a literal,
is copied before it is written. `…MisuseX86_64`, `…MisuseArm64`,
`…MisuseWasm` and the interpreter leg hold each region outside the buffer,
a short schedule and a wrong-length iv to stopping the program. A wrong
kernel on one backend fails that backend's leg even when the others agree.

The ChaCha20 kernel (`__chacha20_xor_into`) is checked on its own by
`TestSelfHostChaCha20KernelX86_64`, `…Arm64` (qemu), `…Wasm` and
`TestSelfHostInterpChaCha20Kernel` (both interpreters). The native legs run
the in-process assembler and GNU as. Each leg must print the same lines as a
Go model.

The lines start with RFC 8439's block and cipher answers. Then the program
prints a digest of the whole buffer for each length to 1024. It also prints
one for lengths around the groups of four and eight blocks. A block counter
that wraps, and views for the key and the counter, come last. A buffer with
another holder, or a literal, is copied before the kernel writes it.

`TestSelfHostChaCha20KernelCensus` runs the same program under the leak
census on each target. In `TestSelfHostChaCha20KernelMisuse`, each backend
and both interpreters must stop the program for a bad call. A bad call has a
range outside the buffer, a key that is not 32 bytes or a counter block that
is not 16 bytes.

The Poly1305 kernel (`__poly1305_blocks`) is checked on its own by
`TestSelfHostPoly1305KernelX86_64`, `…Arm64` (qemu), `…Wasm` and
`TestSelfHostInterpPoly1305Kernel` (both interpreters). The native legs run
the in-process assembler and GNU as. Each leg must print the same lines as a
Go model in `math/big`.

The lines start with RFC 8439's Poly1305 tag. Then the program prints the
state after the kernel absorbs each length to 1024 and some longer lengths.
The x86-64 kernel takes groups of four blocks from 256 bytes, so these
lengths cross each path and each tail. There are three start states: a
pattern, all ones with 0xff messages (the largest r and the most carries),
and h above p with high bits in h2 that the kernel does not read. A state
with another holder, or a literal, is copied before the kernel writes it.
Two calls split at a block boundary must give the state of one call.

`TestSelfHostPoly1305KernelCensus` runs the same program under the leak
census on each target. In `TestSelfHostPoly1305KernelMisuse`, each backend
and both interpreters must stop the program for a bad call. A bad call has a
range outside the message or a state that is not 40 bytes.

`TestSelfHostChaChaPolyKernelX86_64`, `…Arm64` (qemu), `…Wasm` and
`TestSelfHostInterpChaChaPolyKernel` (both interpreters) check the fused AEAD
kernels, `__chacha20_poly1305_seal_into` and `__chacha20_poly1305_open_into`.
The native legs run the in-process assembler and GNU as. Each leg must print
the same lines as a Go model, which composes the ChaCha20 and Poly1305
models.

The lines start with RFC 8439's AEAD answer. Then the program seals each
length to 1024 and lengths around the first group and the later groups. The
first group has 448 bytes of text on x86-64 and 192 on arm64. The later
groups have 512 and 256 bytes. For each length, the program prints a digest
of the whole buffer. A block counter that wraps, and views for the key and
the counter, come last.

In the program, each seal must give the buffer of `__chacha20_xor_into` and
`__poly1305_blocks` in turn. Each open must give the text back with the
verdict 0. Then the program changes one bit in the additional data, the
ciphertext or the tag, and the open must give the verdict 1. A buffer with
another holder, or a literal, is copied before the kernel writes it.

`TestSelfHostChaChaPolyKernelCensus` runs the same program under the leak
census on each target. In `TestSelfHostChaChaPolyKernelMisuse`, each backend
and both interpreters must stop the program for a bad call. One bad call has
a text and a tag outside the buffer. Another has additional data outside the
buffer. Others have a negative offset or length, a key that is not 32 bytes
or a counter block that is not 16 bytes. The constant-time gate seals and
opens through these kernels, because `std/crypto/chacha20poly1305` calls
them.

`TestSelfHostMontMulKernelX86_64`, `…Arm64` (qemu), `…Wasm` and
`TestSelfHostInterpMontMulKernel` (both interpreters) check the Montgomery
product kernel (`__mont_mul`). The native legs run the in-process assembler
and GNU as. Each leg must print the same limbs as a Go model of the CIOS
steps. The test checks that model against `math/big`. The moduli have 1 to 40
limbs, with the top bit set and clear. The values are zero, all ones and
pseudo-random limbs, as views and as arrays.

`TestSelfHostScryptKernelX86_64`, `…Arm64` (qemu), `…Wasm` and
`TestSelfHostInterpScryptKernel` check the scrypt BlockMix kernel
(`__scrypt_block_mix`). Each leg must print the same blocks as the Go model
for r from 1 to 5 and for r = 8. The test checks the Salsa20/8 core of the
model against the vector of RFC 7914. The program keeps a second holder of
the array, so the kernel must copy it. `TestSelfHostScryptKernelMisuse`
stops a block outside the array and an output that overlaps an input.
`std/crypto/scrypt` checks the full KDF against RFC 7914 and OpenSSL.

`TestSelfHostMontMulKernelCensus` runs the program under the leak census on
each target. In `TestSelfHostMontMulKernelMisuse`, each backend and both
interpreters must stop the program when a value does not have the limb count
of the modulus.

`TestSelfHostHalfKernelX86_64`, `…Arm64` (qemu), `…Wasm` and
`TestSelfHostInterpHalfKernel` check the half-precision kernels
(`__half_of` and `__half_rows`). Each leg must print the same bits as the Go
model. `TestHalfStepModel` checks one step of that model against `math/big`.
The counts of rows, outputs and numbers cover each block of the kernels and
the rest after it. The numbers include subnormal halves and sums that become
infinite.

`TestSelfHostHalfKernelCensus` runs the program under the leak
census. `TestSelfHostHalfKernelMisuse` stops matrices whose lengths do not
agree.

`TestSelfHostBf16KernelX86_64`, `…Arm64` (qemu), `…Wasm` and
`TestSelfHostInterpBf16Kernel` check the kernel over BF16 matrices
(`__bf16_rows`) in the same way. `TestBf16RowsModel` checks the Go model
against exact sums. It also checks one step where a product and a sum that
round two times give a different number. `TestSelfHostBf16KernelCensus` and
`TestSelfHostBf16KernelMisuse` are the census and the lengths that do not
agree.

`TestSelfHostBlockKernelX86_64`, `…Arm64` (qemu), `…Wasm` and
`TestSelfHostInterpBlockKernel` check the kernel over blocks
(`__block_rows`) in the same way. The counts of blocks cover each group of 4
blocks and the rest after it. The bytes have each value, and the scales
include subnormal halves and negative halves. `TestBlockRowsModel` checks
the Go model against sums that an `f32` holds with no rounding.
`TestSelfHostBlockKernelCensus` and `TestSelfHostBlockKernelMisuse` are the
leak census and the lengths that do not agree.

`TestSelfHostNibbleKernelX86_64`, `…Arm64` (qemu), `…Wasm` and
`TestSelfHostInterpNibbleKernel` check the kernel over blocks of 4 bits
(`__nibble_rows`) with the same counts and scales. `TestNibbleRowsModel`
checks that the Go model gives the bits of `BlockRows` for the blocks with
the same values. `TestSelfHostNibbleKernelCensus` and
`TestSelfHostNibbleKernelMisuse` are the leak census and the lengths that
do not agree. `tests/stdlib/ai_gguf_test.fern` checks the values of the
types Q4_0, Q4_1 and Q6_K against the `gguf` library of `llama.cpp`
(`scripts/gen-ai-gguf-vectors.py` makes the blocks and their values).

`TestSelfHostAttendKernelX86_64`, `…Arm64` (qemu), `…Wasm` and
`TestSelfHostInterpAttendKernel` check the two kernels of the attention
(`__attend_dots` and `__attend_sums`) in the same way. The numbers of a
head cover the runs of 16 and the rest after them. The heads cover a cache
that query heads share, and one case is large enough for the helper
threads. `TestAttendModel` checks the Go model against sums that an `f32`
holds with no rounding. `TestSelfHostAttendKernelCensus` and
`TestSelfHostAttendKernelMisuse` are the leak census and the shapes that
do not agree.

`TestSelfHostKernelThreadsX86_64` checks the helper threads of the two kernels
("Threads of the matrix kernel" in `docs/BACKEND-PARITY.md`). It runs a
program 50 times on each of 1, 2 and 4 processors, with `taskset`. Each run
must have the bits of the Go model and one thread for each processor, in the
process and in a worker process. `TestSelfHostKernelThreadsArm64` compares
the bits under qemu. The other kernel programs are too small for the
helpers.

## Netlify deploys and the standalone smoke script

Netlify runs `scripts/netlify-build`, which builds the playground's wasm
bundle (the self-host compiler by itself), generates the stdlib reference,
and builds the docs site. It does not invoke
`scripts/netlify-smoke-test`. A green deploy therefore proves the site build
succeeded; it provides no unit, conformance, or self-host test result (#9071).

The smoke script is available for an explicit run from the repository root:
`scripts/netlify-smoke-test`. Its stages cover `go build` and `go vet`, the
unit-test packages, the conformance corpus on interp / x86-64 / Wasm, and one
self-host x86-64 IR driver. ARM64, fixpoints, and differentials are outside
that script's coverage.

When invoked, the script reports PASS / FAIL / SKIP per stage, with reasons
and fixture counts. Stages skipped for the time budget provide no test
evidence. `FERN_SMOKE=advisory` reports failures without a failing exit status;
`FERN_SMOKE=off` disables an explicit run. These variables do not cause the
Netlify build to invoke the script. Read its summary to establish what ran.

## The one that surprises people: the fixpoint is self-referential

The per-module / whole-compiler **fixpoint** tests compile the self-host
compiler with itself and assert gen0 and gen1 are byte-identical. That is a
strong property and it is easy to over-read. What it proves is that the
compiler **reproduces itself**. It is structurally blind to any miscompile
whose effect is confined to shapes that do not occur in the compiler's own
sources — and equally blind to one that occurs there but is *stable*, because
a consistently-wrong compiler still reproduces itself byte-for-byte.

Both bugs behind #6021 were live during green fixpoint runs. The rc
over-release corrupted the driver's freelist on nearly every program it
compiled, and the fixpoint did not care: a doubly-freed block gets recycled,
the emitted bytes are unchanged, gen0 == gen1.

So for a change to self-host lowering or to the RC/Perceus machinery:

- **`internal/testing/e2ecompiler` is primary.** It runs *programs the compiler does
  not contain* through the self-host compiler and checks their behaviour. Give it
  `-timeout` even for a single `-run` leg — at the default it panics mid-run, and
  the dump names compiler code rather than a test (`docs/LOCAL-DEV-LOOP.md`).
- **The fixpoint is secondary.** It catches nondeterminism and
  self-compilation breakage — real failure modes, different ones.

Several comments in the tree read the other way around. They are wrong, and
#6018 is what that cost: it passed the per-module fixpoint, all 335 fixtures,
*and* the native suite while segfaulting the driver. `internal/testing/e2ecompiler` is
what caught it.

Since 2026-09-29 the drivers those suites run are built by the pinned
stage0 self-host compiler (`bootstrap/stage0.lock`, resolved through
`bootstrap/bootstrap.sh stage0`; `internal/testing/e2eharness/self_host_compiler.go`),
not by Go, so the suites need no Go-built compiler to build what they run.
A driver is the current source compiled by the pin, the way
stage1 is under `make bootstrap`, so every driver is held to what the pin can
compile — a driver using a newer construct fails to build here, and the answer
is the pin refresh `docs/BOOTSTRAP.md` describes. What these runs prove is the
current SOURCE's behaviour; the current compiler's own output is what the
fixture, differential and `cli` lanes run. The pin also builds a driver for
`-target arm64-linux` (`BuildSelfHostBinFor`), which is how the module
self-tests (`TestSelfHostParserArm64` and its siblings) and the cross-host
mmc gate run the self-host sources as aarch64 programs under qemu, and it
emits the arm64-darwin assembly the Mach-O gate assembles. The suite calls no
Go emitter: what used to be compared against a native build is compared
against the interpreter (`e2eharness.RunInterp`, the oracle
`docs/NATIVE-CONVERGENCE.md` §3 names), and a row the interpreter cannot
model (the bump allocator, the rc==1 cliff counter, process exec) carries its
expected value in the test.

### An answer is not proof the IR path produced it

A case that asserts only an exit code cannot show a shape **stayed on the IR
path**: a per-function bail can reach the same answer by another route, so the
case passes on the commit the fix has not landed on. No asm-label witness
separates the two either — a module that bailed still emits `.Lssa_*` labels for
the functions that did lower.

Use `runCaptureStrictIR` instead of `runCapture` when that is the point (#6602).
It sets `FERN_STRICT_IR=1`, so a bail exits 3 naming the site and fails the test.
Most `*_ir_test.go` suites still use plain `runCapture` and have not been
audited against the flag; any that stop passing under it were pinning a bail
rather than the IR path.

## Gate → what it actually proves

| Gate | Proves | Blind to |
|---|---|---|
| `make check-sources` (the two `compiler-sources` jobs of Lint on a PR that changes the compiler or the stdlib; main-housekeeping.yml on every push to main) | The self-host sources and every stdlib module (each as a standalone import — `scripts/stdlib_check.sh`, the CLI twin of `TestStdlibModulesImportStandalone`) type-check under `bin/fern -check`. Every self-host lane needs this but asks it only implicitly, by building a driver, so a type error surfaced as a build-step failure in a job named for something else — and a merge race landed an unbuildable main with every contributing PR green (#7317). The main-push leg reports that against the merge that caused it | Whether anything RUNS — no codegen, no link, no execution |
| `TestSelfHostFixtureSourcesCheck` (rides `make check-sources`) | The Fern fixtures `internal/testing/e2ecompiler` embeds in Go string literals still type-check. They are assembled at test time and live in no `.fern` file, so the line above cannot see them: a field added to a struct they name -- `ssasem.Func`, `ssa.SFunc`, `ssa.SBlock`, `ssa.SInst`, `semrecords.Record` -- was clean locally and E005 on every self-host shard, a CI round per attempt on the longest lane (#9805). 9 s, and the failure names the Go function that built the fixture | Whether a fixture ASSERTS the right thing. It compiles them and stops; the owning test still owns the behaviour |
| `scripts/selfhost_driver_check.sh` (rides `make check-sources`) | That every one of the 46 drivers (`compiler/playground_run.fern` and `compiler/drivers/*_run.fern`) type-checks, not just the compiler whose modules they import. They are outside `fern.fern`'s import tree, so a deleted or renamed function one of them still calls is clean under `-check compiler/fern.fern` and red only where a test builds that driver — #9969 deleted `semsource.modes_differ` with `semsource_census_run` still calling it, and four `internal/testing/e2ecompiler` tests failed for it forty minutes into a CI round. Whole-program per driver, seconds in total. `playground_run` and `semsource_census_run` get `-embed internal/stdlib` because they call `__fern_assets()`, which is otherwise an error for a reason that is not a type error — a gate that cries wolf gets switched off. The driver COUNT is asserted, not printed: a glob that matched nothing would otherwise report success | Whether a driver RUNS or measures the right thing, which is its own test's. And the same class of gap outside this glob: a `.fern` file that is neither in `fern.fern`'s tree nor named `*_run.fern` is still invisible here |
| The reached gate differential (`internal/testing/e2ecompiler` `TestSelfHostGateReadsReachedBodies`) | That a program compiles to the same bytes when the build gate reads only the bodies that the program can reach and when it reads each body (`FERN_DEBUG_GATE_ALL=1`), on x86-64 and on wasm. `TestSelfHostGateReadsUncalledProgramBody` shows that the gate reads a function of the program that nothing calls. | The compile that starts again. No program in the suites makes the second tree shake keep a function that the first one drops. |
| The range proof differential (`internal/testing/e2ecompiler` `TestSelfHostRangeProofsOff`) | That a program does the same with the range proofs and without them (`FERN_DEBUG_NO_RANGE_PROOFS=1`), on x86-64, on arm64 under QEMU, and on wasm32-wasi under wasmtime: the same lines, the same exit code, and the same cause line of an abort or none. The programs are the guard cases of `self_host_guard_bounds_test.go` and a set of loops, word reads and quotients with indexes at the ends of the array and of `i32`. Each program that aborts has a twin that does not. Each proven twin of `guardBoundsTwins` must have more bounds traps without the proofs, so the switch is known to remove them. This count is done on the x86-64 assembly only | A proof that no program of the list reaches. A wrong check: the two builds agree when the check that stays is wrong, and the interpreter comparisons of the guard tests and of the sweep cover that |
| The concurrency differential (`internal/testing/e2ecompiler` `TestSelfHostConcurrentProgramsWithoutPasses`) | That a program with workers does the same with each pass, with no range proofs, and with almost no optimization: the same lines, the same exit code, and the same cause of an abort or none. The programs use `spawn`, `join`, `outcome`, a pool and a service, on x86-64, and on arm64 under QEMU. `spawn` also runs on wasm32-wasi. Each program that aborts in a worker has a twin that does not | Threads that share memory: `TestSelfHostLitmus` has these. An output that depends on the order of the workers, because each program prints in a fixed order |
| `internal/testing/e2e` fixtures (`TestFernFixtures`) | The interpreter gives each case its expected answer, the checker rejects each `expected.error` case and lowering each `expected.lowering-error` one | Any compiled target: the `TestFernFixturesSelfHost*` legs run the corpus through the self-host compiler. Anything about *how much* a program allocated |
| `TestFernFixturesSelfHost{X86_64,Arm64,Arm64Android,Arm64Darwin,Wasm,WasmComponent,WasiHttp}` (`FERN_SELFHOST_FIXTURES=1`, in the `fixtures-selfhost-*` jobs of `test-e2e-selfhost.yml` and, for darwin, in `macos.yml`) | The self-host compiler gives each case the fixture's expected exit and output, once per shipped target. Each leg has its own `backends` name (`conformance/README.md`). The `Wasm` leg runs the preview-1 core module, and `WasmComponent` the default wasi:cli/run component, which reports any nonzero exit as 1. `wasm32-wasi-http` accepts only a handler program, so `WasiHttp` serves each case that carries `expected.http` and compares `GET /` with it. The Linux legs produce the finished binary by themselves (emit + assemble + link in-process), so they are also the gates on `arm64_native.fern` and `x86_native.fern`. NOTE what that does NOT gate: an assembler that DROPS an instruction still emits a plausible binary, so a green leg is not evidence the assembler is complete — `rep stosq` was silently ignored at 63,637 sites and this leg stayed green on the programs that did not depend on zeroed memory. The gate for THAT is a decoded-instruction differential against the same program built via `-target x86-64-linux -emit asm` and linked by gcc | Values >= 126 on the core wasm leg, which WASI cannot express, and every nonzero value on the component leg — the native legs check those. On `wasm32-wasi-http`, each case without `expected.http`: its handler reaches a capability the proxy world does not provide, or the case has no handler. Each leg's `testdata/selfhost-<target>-known-divergences.txt` rows, which are listed rather than fixed |
| The CPU baseline census (`internal/testing/cpubaseline`; in the `TestFernFixturesSelfHost{X86_64,Arm64}*` legs, and `TestCPUBaselineOfTheCompiler` and `TestFernFixturesSelfHostArm64DarwinBaseline` in the `fixtures-selfhost-cpu-baseline` job) | That no instruction in the code of an image needs a CPU feature above the baseline of its target (`docs/BACKEND-PARITY.md`). The census reads each instruction with GNU objdump and finds its feature in `internal/tables/x86tbl` or `internal/tables/arm64tbl`. An instruction with no row is refused, so a new instruction cannot pass before its row gives a feature. It runs on each corpus case for the Linux and Android targets in the leg that runs the case, on each corpus case for arm64-darwin in a compile-only leg on Linux, and on the build of the compiler for x86-64-linux, arm64-linux and arm64-darwin. An ELF image gives the range of its code only under `-sections`, so these legs build with that flag. `TestCPUBaselineRefusesAnInstructionAboveIt` puts one AVX-512 or SVE instruction in an image that passes and makes sure that the census refuses it. `TestEveryRowHasAFeature` in `cmd/x86tblgen` and `cmd/arm64tblgen` refuses a table row with no feature | That the feature of a row is correct: a person writes it. Code that the corpus and the compiler do not contain. The read-only constants, which are not code. A wasm image. An instruction whose first bytes are the four bytes ahead of an `endbr64` and a `jmp`: the census reads those four bytes as the signature word of a `-harden` stub |
| The CPU model of each emulated run (`Arm64BaselineCPU` and `X86_64BaselineCPU` in `internal/testing/e2eharness`; `TestEmulatedCPUIsTheBaseline`) | That each program a test runs on an emulated CPU runs on the model nearest to the baseline (`docs/BACKEND-PARITY.md`), so an instruction above that model is a SIGILL in the test. `TestEmulatedCPUIsTheBaseline` runs one SVE or VAES instruction and makes sure that it stops | An instruction of a feature that the model adds to the baseline: the census refuses those. An arm64 `-harden` image, which runs on the `max` model because its protections are above the baseline. A program that a test runs on the host CPU. A CPU below the baseline: no qemu model removes the cryptographic extensions |
| The `-harden` runs (`internal/testing/e2e` `TestFernFixturesSelfHostX86_64Harden`, in the `fixtures-selfhost-x86-64-quarantine-harden` job; `TestFernFixturesSelfHostArm64Harden`, in the `fixtures-selfhost-arm64-harden` job; `internal/testing/e2ecompiler` `TestSelfHostStdTestHarden`, in the `x86-64-harden` legs of the stdlib suites job; `TestSelfHostStdTestHardenArm64`, in the `arm64-harden` legs; `TestFernFixturesSelfHostWasmHarden`, in the `fixtures-selfhost-wasm-harden` job; `TestSelfHostStdTestWasmHarden`, in the `wasm-harden` legs) | That each corpus case and each std/test program gives the same result when it is built with `-harden` for x86-64-linux, for arm64-linux under qemu-aarch64, and for wasm32-wasi under wasmtime. The wasm std/test runs compare with the interpreter. On arm64, `-harden` also signs each return address and puts a landing pad on each indirect-call target. Under `-harden` a released block is zero, so a read of released storage gives a wrong value, a failed assertion or a hang. The release build reads the old bytes and shows nothing. #15942 and #15952 are the two defects that these runs found. The std/test build also has `FERN_LEAKCHECK`, and each program must end with a balanced census: as many frees as allocations and no live bytes. `TestEveryStdlibTestProgramIsRun` in `internal/testing/sourcelint` makes sure that each program in `tests/stdlib` is in a list that a test runs | A read of released storage whose result the program does not use, and one where zero is also the correct value. The census of the wasm runs. A case that is marked reclaim-observable is held to its exit code only. The census of a std/test run that leaves through `exit()`, which does not unwind its frames |
| The wasm `-sanitize` runs (`internal/testing/e2ecompiler` `TestSelfHostStdTestWasmSanitize`, in the `wasm-sanitize` legs of the stdlib suites job; `internal/testing/e2e` `TestFernFixturesSelfHostWasmSanitize`, in the `fixtures-selfhost-wasm-sanitize` job) | That each std/test program, built with `-sanitize` for wasm32-wasi and run under wasmtime, gives the TAP stream and the exit code of the interpreter, and reports no `fern-sanitizer:` line. That each corpus case of the `Wasm` leg gives the same result when it is built with `-sanitize`, and reports no `fern-sanitizer:` line. A case that is marked reclaim-observable is held to its exit code only. Under `-sanitize` a released block holds the poison word until the quarantine evicts it. A read of released storage gives the poison, and an rc operation on a released box reports a use-after-free. It also reports an over-release, a write after a release, a write past a block and a leak (`docs/SANITIZER.md`) | A read of released storage after the quarantine evicts the block, which the `-harden` runs above cover, and one whose result the program does not use. A program that leaves through `exit()` gets no leak verdict. The `wasm32-wasi-http` outputs |
| The V8 run (`internal/testing/e2e` `TestFernFixturesSelfHostWasmV8`, in the `fixtures-selfhost-wasm-harden-v8` job) | That each corpus case of the `Wasm` leg gives the same result on a second engine. It runs the binary module that `watbin` writes, on V8 with the WASI host of node | A case that uses sockets, which need a component host. A trap of V8 in the browser, which the playground suite covers |
| The reference encoder (`internal/testing/e2ecompiler` `TestSelfHostWatbinInstructionsMatchWasmTools`, `TestSelfHostWasmModulesMatchWasmTools`) | That `watbin` gives the bytes of `wasm-tools parse` for each instruction that it knows, and for 14 complete modules | The custom sections, and the operand order of a nested form that no module has |
| The few-register run (`internal/testing/e2ecompiler` `TestSelfHostStdTestFewRegisters`, in the `x86-64-few-registers` legs of the stdlib suites job) | That each std/test program gives the same verdict when `FERN_DEBUG_SSA_DENY=16319` leaves the x86-64 allocator one integer register, `rcx`. Each other integer value is in a frame slot, so each emitter reads its operands through the scratch registers. An emitter that reads one operand to a scratch register that holds a different operand gives a crash or a failed assertion. Without the repair of #16046, 18 of 124 programs stop with a segmentation fault | A scratch conflict that needs a different set of registers. `TestSelfHostAllocatorDenyMask` runs one program with five more masks, and no gate runs the suites with them. The arm64 output |
| The bounds guard sweep (`internal/testing/e2ecompiler` `TestSelfHostBoundsGuardSweep`) | That x86-64, arm64 and wasm do what the interpreter does with 32 programs of guards, loops and index arithmetic, made from fixed seeds: the same lines, and the same abort or none. The interpreter checks each access, and the targets remove the checks that `compiler/ssabounds.fern` and `compiler/semversion.fern` prove. A wrong proof is a line that differs or an abort that does not occur. Each target also runs a build with `FERN_DEBUG_NO_RANGE_PROOFS=1`, which keeps those checks, so a difference that only the default build shows comes from a proof. `FERN_BOUNDS_SWEEP=N` runs N programs from the seed after `FERN_BOUNDS_SWEEP_BASE`. The `bounds-guard-sweep` job of `nightly-fuzz.yml` runs 400 new seeds each night. `docs/security/BOUNDS-AUDIT.md` has the record | A proof that the 32 programs do not reach: the sweep is a sample. A program whose loop does not end in 10 seconds in the interpreter is not compared, and the test fails when more than one program of four is such a program. The Go interpreter |
| The grouped access sweep (`internal/testing/e2ecompiler` `TestSelfHostGroupedAccessSweep`) | That x86-64 and arm64 give the value or the abort of a model in Go for functions that read and write at one index plus constants. The constants go to the ends of `i32`, so the sums wrap. Each case is its own process, so an abort hides no other case | wasm, loops, and an index that is not a value plus a constant: the bounds guard sweep has them |
| The sanitized compiler (`internal/testing/e2ecompiler` `TestSelfHostSanitizedCompilerCompilesItself`, `FERN_SANITIZED_COMPILER=1`) | That the compiler built under `-sanitize` compiles itself with two workers: no report, a balanced census, and the image of the plain compiler. The nightly `sanitized-compiler` job runs it, because the compile takes about six minutes | A fault on a path that the source of the compiler does not reach, and each target but x86-64 Linux |
| `internal/testing/e2ecompiler` | The self-host compiler is right on programs outside its own sources | Whole-program self-compilation; memory |
| `fern -remarks` (`internal/testing/e2ecompiler/self_host_remarks_test.go`) | That each source of remarks gives each reason at its line of one program, that the output has the same bytes with and without the flag on four targets, and that the language server shows, moves and hides the remarks. It does not prove that a reason is true: the program of the test has each reason where its comment says so. |
| `fern -lsp` (`internal/testing/e2ecompiler/self_host_lsp_test.go`, `self_host_lsp_workspace_test.go`, `self_host_lsp_hover_test.go`, `self_host_lsp_complete_test.go`, `self_host_lsp_refs_test.go`, `self_host_lsp_nav_test.go`; the playground's `-lsp` mode in `self_host_playground_overlay_test.go`, the shim suite and the playground Playwright suite) | That the language server publishes exactly `-check`'s findings for a document — every one in the document, at its position in UTF-16 units, with its code, severity and message, and nothing else — over every `expected.error` conformance case (`TestSelfHostLSPPublishesCheckFindingsX86_64`, one long-running server for the whole corpus). That on a curated corpus it places diagnostics, follows an editing session (publishing only on change, clearing on close) and answers formatting exactly as written out as data. That in workspace mode an open document stands in for its file wherever an import reaches it (a sibling, a manifest dependency), and a check publishes what it found in every open module it loaded, at that module's positions, leaving an open document outside its imports alone. That hover and definition answer their hover, definition and workspace cases — written out as data, in UTF-16 units, through a literate document's line map, into another module's file, and never out of a sibling module at the same position. That completion, signature help, document symbols and inlay hints answer their cases, written out as data, plus members after a `.`, a call that does not parse, a literate document and an import. That references, rename, semantic tokens and code actions answer their cases — a variant's references staying in its enum and semantic tokens covering only the requested file among them — written out as data, across modules, inside nested patterns, in a literate document and in UTF-16 units, and that each fix the checker attaches is published and applied. That type definition, implementation, highlights, `prepareRename`, call hierarchy, folds, range formatting, organized imports and workspace symbols answer their cases, traits and a literate document among them. That its lifecycle, error answers, exit codes and framing are the spec's. And that the playground driver's `-lsp` serves the same sessions from its embedded stdlib, byte for byte the same hosted in wasm with no preopens as natively, and that the page shows its diagnostics, hover and completion in Chromium. Mutating the UTF-16 conversion or the per-file attribution fails the subtests that should catch them | Whether the findings are RIGHT: they are the self-host checker's, so its gaps reach the server unchanged, and the checker differentials own them. Anything an editor sends that the tests do not: incremental sync (the server advertises full). An open module whose own imports changed is refreshed only by the next check that loads both, not when the import changes. Hover on a shape the cases leave out (a type reached through a `pub use` re-export). Which completion bindings are in scope at the cursor: every binding of the enclosing function is offered |
| The tree-sitter grammar and the editor queries (`internal/syntax/grammar`: `TestTreeSitterParsesEveryParsedSource`, `TestTreeSitterCorpus`, `TestTreeSitterParserIsGenerated`, `TestEditorQueriesFitTheGrammar`) | That `editors/tree-sitter-fern` parses each Fern source that the Go parser accepts with no error node, a literate document as its tangled text. That the cases of `test/corpus` have the trees that they give. That `src/` is what `tree-sitter generate` writes, and that each query of each editor names only nodes of the grammar. | That a tree outside `test/corpus` has the right shape. That an editor starts the server or shows the colours: nothing runs an editor. The commit that Zed gets the grammar from. The tests skip with no `tree-sitter` on the `PATH`; CI sets `FERN_REQUIRE_TREE_SITTER` |
| `TestSharedVariantNameEmitIsDeterministic`, `TestCrossModuleVariantOrdinalEmitIsDeterministic` (`internal/testing/e2e`) | That a variant name two enums or two modules share resolves the same way on every compile: the self-host's assembly for each program is byte-identical across 32 compiler processes. An arm resolves against its scrutinee and a constructor within its own module, never by a program-wide scan whose order can vary; the Go compiler's map-ordered scan answered 79 or 69 between compiles of identical source (#6944), and a single compile-and-run agrees with the oracle often enough to look green | Whether the resolution is RIGHT, which the answer tests beside them check. Order dependence in any other shape |
| `internal/testing/coreutils` (lane: `test-coreutils`, two shards per host) | That `coreutils/*.fern` matches GNU coreutils 9.x byte for byte — stdout, stderr, exit status or signal — over a corpus of invocations, with GNU as the ORACLE rather than golden files, so a case cannot record a wrong expectation. Its `TestSelfHostCoreutils*` leg then compiles every utility with the SELF-HOST compiler under `FERN_STRICT_IR=1` and runs the same corpus against those binaries, requiring them to agree with the `fern` launcher's build: the only gate that compiles this tree both ways, and the one that found `Writer.close()` swallowing its error (#8569) and the getopt cursor's tuple refusing to lower (#8407) | `--help` / `--version` TEXT and `cksum --debug` for the CRC, which are ours by design (`docs/COREUTILS.md`): the harness gates the first two's exit status, stream and shape instead, and the corpus holds everything about the third but the one line only the CRC prints. Anything not in the corpus — a case is one invocation, so an option nobody wrote a case for is untested. Missing GNU coreutils is a FAILURE, not a skip, so a green run means the oracle really ran. Until #9645 it ran on LINUX ONLY: the `macos-15` lane now runs the same corpus there against a from-source 9.12, minus the `TestSelfHost*` leg, which is what the thirteen `target_os() == "darwin"` branches and the hundred utilities with no Darwin branch at all had no oracle for |
| Formatter corpus properties (`internal/syntax/printer/corpus_test.go`, plus `TestSelfHostFmtCorpusParityX86_64`) | That `-fmt` does not rewrite the program. Five properties over all 425 `.fern` files under examples/ + internal/stdlib rather than a fixture list: the formatted output still TYPE-CHECKS (where the input did), it re-parses to the same AST modulo position (the structural one — the only property that sees data loss whose output still compiles, e.g. `Box[i64]` dropping to `Box[i32]`), formatting is idempotent, every comment stays above the same line of code (`TestFormatCorpusPreservesCommentAnchor`), and a blank line between two comments survives (`TestFormatCorpusPreservesCommentBlanks`). The self-host leg adds byte-parity with native over the same corpus, against an allowlist that is exact in both directions. `TestSelfHostFmtWrittenForm` states the structural + byte-parity + type-check properties for the SELF-HOST formatter over the fixture cases without a cross toolchain, by running the self-host CLI built for the host — every other self-host `-fmt` gate is suffixed `X86_64` and skips on any other host | A comment shape the corpus has no instance of: the two comment properties hold over what the corpus contains, so a placement rule for a shape nobody wrote yet is pinned only by its fixture row in `comment_attachment_test.go` and `fmtParityCases` |
| The check of formatted output (`compiler/drivers/fmtcheck_run.fern` through `TestSelfHostFmtCheckX86_64`, `internal/syntax/fmtsource/verify_test.go`, `TestSelfHostFmtRefusesOutputThatDoesNotKeepTheProgram`, `TestOracleFmtRefusesOutputThatDoesNotKeepTheProgram`) | That `-fmt` writes nothing when its output does not keep the tokens, the comments and the syntax tree of its input (`docs/FMT-CHECK.md`). The first two give the check pairs of input and output. The last two give each formatter a fault with `FERN_DEBUG_FMT_FAULT` in each mode, and make sure that the input file does not change. Each other `-fmt` test also runs the check, so a rule of the formatter that the check does not permit fails its own fixture | That the check permits each correct output of an input that no fixture and no corpus file has. A refusal of a correct output is a fault of the check, and only a fixture with that input finds it |
| Self-host IR verifiers (`TestSelfHostIRVerify{Structure,Stack,Fip,Rc}`, the compile-path gate, and `TestSelfHostIRVerifyProvidedCorpusClean`'s sweep) | The op stream the self-host backends are handed is WELL-FORMED: local indices inside the frame, balanced scopes, in-range branch depths, call arity, the element width of an array op, the width of an integer arithmetic, compare, bit-count, conversion, load, store or lane op, and the lane or permute mode that a lane op names (`irverify.fern`), and that every op finds its operands, every scope leaves the stack where it found it, and nothing is left dangling at the function's end (`irverifystack.fern`). A body with an op outside the stack pass's arity table is refused, not skipped. Its distinguishing value is that it is not self-referential — it does not care whether the compiler reproduces itself, only whether what it emitted can be lowered at all. It runs on the compile path in every compile (`irverifygate.fern`), which is where the arity half gets a real signature index; `FERN_IR_VERIFY=0` leaves it out, and the test harness sets `quiet` for every self-host compile | Whether the ops MEAN the program: a perfectly well-formed stream can compute the wrong answer. Operand KINDS, which the IR does not carry. Any function that did not lower, which has no IR to verify. The ownership half (`irverifyrc.fern`) checks three things. A reuse site's uniqueness gate, allocation token and decline release all name ONE donor. No donor's box is claimed by two sites reachable from each other without a rebind between (sibling `if` arms are exclusive and are deliberately not reported). No call changes the donor's count on the reuse path from the gate to the reuse call. A carried donor, whose gate is in an earlier block, is followed back along each path of the flow graph to its gate. It says nothing about the balance of counts on other paths: `rccertify` checks that. |
| Emitted-RC certifier (`compiler/rccertify.fern`; `TestSelfHostRcCertifyCases`, the physical-RC driver's `certifier-refuses-missing-retain`, `TestSelfHostRcCertifyMemo`, and every self-host compile) | That the reference counting the physical lowering EMITS balances, read off the lifted SSA of each function with nothing of the plan: every fresh unit (an allocation, an owned call result, a counted parameter, a child read off a box the frame proved unique) is released, moved, stored or returned exactly once on every path, nothing releases a borrow, and nothing reads a box after the frame released its last unit. It is the check `ssaunits.verify_planned` cannot be: the replay proves the abstract plan, this proves what ssarc made of it, so an omitted retain, a release on the wrong arm or a child released outside its unique region is a compile refusal (exit 70) naming the function and the value. A call to a callee with no rc signature and no ABI is a refusal too, because the callee could keep or spend any argument. `FERN_RC_CERTIFY=report` prints every finding and a per-function census (tracked and unproved values, an `at=` field that names each unproved value, and settle rounds) instead of refusing, and `FERN_RC_CERTIFY=mutate` adds three mutants of each function that passes (`TestSelfHostRcCertifyMutants`); `FERN_DEBUG_RC_CERTIFY_DUMP=<fn>` prints the SSA it read, under the report mode and with a refusal, and a trailing `*` (`semsource__*`) prints every function with that prefix. Runs in EVERY compile, through a memo (`compiler/rcmemo.fern`) of the functions each target has certified clean, keyed by a digest of the compiler's own bytes, the function's ops, its contract and its callees', kept under `$FERN_CACHE_DIR`, `$XDG_CACHE_HOME/fern` or `~/.cache/fern` in `certified/`; a function the memo knows is not certified again, so a steady-state compile pays the digest and nothing else. `FERN_RC_CERTIFY_MEMO=0` turns the memo off, `FERN_RC_CERTIFY_MEMO=DIR` moves it, and `FERN_IR_VERIFY=1` adds a `memo hits=… misses=…` line. Record: `docs/rc-log/2026-10-11-emitted-rc-certifier.md` | A count the paths DISAGREE on where no reuse token the function branches on decides it: a join a token decides is walked under each of the token's values (the function pruned to the paths that value selects, from the token's block on, seeded with the rows the walk without an assumption settled; `docs/rc-log/2026-10-13-d-the-certifier-walks-under-each-tokens-value.md`), and what no tested token decides is left UNPROVED (the census counts it), not reported, and a leak of exactly that shape is only visible to `FERN_LEAKCHECK`. A read of a released box that the frame also moved, or of a child of a released box: the sanitizer finds these. Whether a value's TYPE is what the lowering thinks: it reads the lowering's own marks (`ir.counted` on the loads and producers of references) and a producer left unmarked is a word it does not count, caught only when something releases it ("spent a word nothing counts"). Runtime helpers' bodies are certified by name-derived contracts (`rcsigs.fern`, `rccertify.Abis.lookup`), so a helper that consumes an argument the table calls borrowed is a false finding there, and the reverse a hole. A suspending function is certified as its body before `suspend.transform_state` added the task frame, so the frame's saves and restores are outside the proof. A deliberately broken program (the sanitizer tests' planted double frees) must opt out with `FERN_RC_CERTIFY=0` to reach the runtime at all. A COLD compile pays the certifier in full (the walks under each token's value are most of it: 30 s against 20 s for the compiler compiling itself on the 4-core container), An entry that another compiler build wrote is never a hit. Where the compiler cannot find its own binary (an `argv[0]` with no `/` off Linux), the memo is off. |
| Plan replay (`ssaunits.verify`, `verify_planned`; `TestSelfHostSSAPhysicalRCRejects`, and every self-host compile under `FERN_IR_VERIFY`) | That the unit plan the planner wrote is one the units can carry: re-deriving the owned values, takes, holds and payloads from the graph and the modes, it replays every step and refuses a unit moved, dropped or returned other than exactly once, a borrow spent, or a unit still counted at a return. It then replays the plan's REUSE TOKENS (`verify_reuse`): a token is taken once, from a value the step drops, held in its donor's local, and spent by the one construction it was handed to, which reads nothing of the box it builds in; a kept donor is its construction's token; a carried token is held on every path into a block or on none, spent where the carry says, freed where its way leaves, and held at no return. The rejection driver plants each fault into a good plan (a token spent twice, taken where its value does not die, taken twice, a construction reading its own box, a token no construction spends, a carried token held at a return, spent where no path holds it, taken where the donor does not die) and requires the named refusal, so a planner bug that writes a bad table is a compile refusal, not a freed box the construction overwrites | A plain compile: the replay runs under `FERN_IR_VERIFY=1` or `quiet` (the test harness sets it for every self-host compile), not in production, where the certifier (above) reads the lowered ops instead. Whether a pairing is WORTH making: it checks the discipline of the tables, not that the donor's slot count is the construction's, which the runtime's own test degrades safely when it is not. The lowering's own emission of a token step, which `TestSelfHostCrossBlockReuse`, `TestSelfHostLoopReuseIR*` and the allocation-count suites pin |
| rc corpus leak leg (`TestX86_64RcCorpusLeakGate`, `TestArm64RcCorpusLeakGate`, `TestWASMRcCorpusLeakGate`) | That no corpus case leaks at exit, on all three targets: every `rc_corpus_*` conformance case reclaims everything, and keeps doing so. The other direction from the underflow counter, on the same programs: a drop handler that only LEAKS does not bump the counter, so it reads 0 too. Baselines are per case and per backend, pinned at exact `live_bytes`; a case absent from the table must be 0, so a NEW leaking case fails rather than joining silently, and a case that leaks LESS fails asking to be banked so a fix cannot leave the table stale. All three tables are empty, which is the state they hold | Over-RETAINS that do not reach the exit seam. Anything outside the rc corpus. A case with a sibling module: each test of the rc corpus builds a copy of `main.fern` alone, so such a case has a name without the `rc_corpus_` prefix |
| Kernel boots (`TestSelfHostKernelBootsOnQemu`, `TestSelfHostKernelUserModeOnQemu`, `TestSelfHostKernelX86UserModeOnQemu`, `TestSelfHostKernelX86ProcessOnQemu`, `TestSelfHostKernelX86SchedulerOnQemu`, `TestSelfHostKernelAtomicsOnQemu`, `TestSelfHostKernelX86AtomicsOnQemu`, `TestSelfHostKernelSecondaryCountsOnQemu`, `TestSelfHostKernelTwoCoreSchedulerOnQemu`, `TestSelfHostKernelSavesItsRootOnQemu`, `TestSelfHostKernelServesFromAProcessOnQemu`, `TestSelfHostKernelProcessOnQemu`, `TestSelfHostKernelSchedulerOnQemu`, `TestSelfHostKernelCompilesOnQemu`, `TestSelfHostKernelEarlyHookOnQemu`, `TestSelfHostKernelX86EarlyHookOnQemu`, `TestSelfHostKernelLinuxImageOnQemu`, `TestSelfHostKernelX86BootsOnQemu`, `TestSelfHostKernelTicksOnQemu`, `TestSelfHostKernelX86TicksOnQemu`, `TestSelfHostKernelFramesOnQemu`, `TestSelfHostKernelX86FramesOnQemu`, `TestSelfHostKernelMapsOnQemu`, `TestSelfHostKernelX86MapsOnQemu`, `TestSelfHostKernelDMAOnQemu`, `TestSelfHostKernelX86DMAOnQemu`, `TestSelfHostKernelRawOnQemu`, `TestSelfHostKernelX86RawOnQemu`, `TestSelfHostKernelVirtioNetOnQemu`, `TestSelfHostKernelX86VirtioNetOnQemu`, `TestSelfHostKernelVirtioBlkOnQemu`, `TestSelfHostKernelX86VirtioBlkOnQemu`, `TestSelfHostKernelUDPEchoOnQemu`, `TestSelfHostKernelX86UDPEchoOnQemu`, `TestSelfHostKernelHTTPOnQemu`, `TestSelfHostKernelX86HTTPOnQemu`, `TestSelfHostKernelHTTPByInterruptOnQemu`, `TestSelfHostKernelX86HTTPByInterruptOnQemu`, `TestSelfHostKernelServeMatchesHostedOnQemu`, `TestSelfHostKernelX86ServeMatchesHostedOnQemu`; the `kernel-boot` job of `test-e2e-selfhost.yml`) | That an `arm64-kernel` image boots on `qemu-system-aarch64 -M virt` and an `x86-64-kernel` image on `qemu-system-x86_64 -M microvm`: the reset entry, the identity map, the board's `log` and `exit` providers, `std/fdt` and `std/pvh`, the privileged ops, and `@interrupt` handlers. The tick tests are milestone 2 of `docs/BARE-METAL-PLAN.md`: a timer interrupt through the GICv3 or the local APIC into a `@norc` top half, a `std/async` task that takes 20 wakes from `async.irq` while the main context allocates and frees, and a `FERN_LEAKCHECK` image that prints a balanced census through the board (`docs/SANITIZER.md`). The frames tests are the first slice of milestone 3. The image reads its RAM from the boot protocol and builds `std/frames` over it. It takes and returns every frame, moves the heap onto a run of frames with `__heap_adopt`, and runs the tick program there. The maps tests are the second slice. `std/pagetable` builds the kernel mapping in frames, and `activate` makes it the translation. A load from an unmapped address faults: a stepped-over data abort on arm64, a page fault that ends the run on x86-64. The tick program then runs on the new mapping. The DMA tests take a `std/dma` buffer outside the heap, which splits a block of RAM into pages. Its pattern is intact after the heap churn. The raw tests store a frame through `std/raw` at every width and load the bytes back where the little-endian layout puts them. The virtio-net tests open the virtio-net device of the VM over `std/virtio_net`, with the rings in `std/dma` buffers, and exchange an ARP request and an ICMP echo with the gateway of qemu's user network. The atomics tests store, fetch-and-add, compare-and-swap with a current and a stale word, and load one word, and check each old value. The two-core test starts the second core of the VM with PSCI `CPU_ON` at the `@secondary` entry. Both cores add to one word with `__atomic_fetch_add`, and the total is exact. The user-mode test runs EL0 code through `__user_run`: two `svc` calls that the kernel answers through the trap frame, and a load of a kernel address, which faults. The process test loads three static `arm64-linux` programs from the initrd with `std/user_process`, each in its own page tables. A Fern program prints its argument, fills its heap reservation and recurses deep into its stack reservation, so each page of both comes in on a fault. A hand-made ELF gets `EFAULT` for a write from a kernel address, and a Fern program that loads a kernel address is killed. A fourth program reads the initrd through `read_file` and `read_dir`, by an absolute path, a relative path and a symbolic link, and a missing file and a write over the archive fail. A fifth program reads the stats of a file and a directory, its own image through `/proc/self/exe`, the wall clock, the monotonic clock, and random bytes from the `std/virtio_rng` device of the VM. A sixth program makes, writes, renames, reads back and removes files in memory, and the kernel reads the output that it leaves. After each program, the kernel gets back every frame that the program used. The scheduler test is the "done when" of milestone 4 on arm64. Two Fern workers allocate and free strings in a loop under a timer of 1 ms, and the kernel runs the next process at each tick during EL0. Both workers get the correct total, and both were preempted. A process with a bad syscall argument and a process that loads from the code address of the workers end while the workers still run. The VM has no entropy device, so a process that calls `getrandom` gets `ENOSYS`. The two-core scheduler test runs four workers on two cores. Core 1 runs the EL0 code of a worker from a `std/user_process` mailbox, and core 0 runs another worker and answers the events of both. Each core has its own timer, and a preempted worker can continue on the other core. Each worker gets the correct total and ran on both cores, and core 1 ran while core 0 ran. The compile test runs the `arm64-linux` compiler, unmodified, on the kernel: it compiles a program from the initrd, its output is byte-identical to the output on Linux, and the kernel runs the output. `TestSelfHostKernelSelfCompilesOnQemu`, the self-compile on the kernel, runs only in `fernos-nightly.yml`, because it takes about one hour on a hosted runner. The early-hook tests boot an `@early` hook that writes a system register and takes a breakpoint before the heap starts, and `main` prints both results. The Linux Image test boots the `-emit image` form with an initrd, which the image finds in `/chosen` of the device tree in x0. The virtio-blk tests read a `std/cpio` archive from the disk of the VM over `std/virtio_blk`, and sum a file that takes two requests. Then they write the last sector, and the Go test reads it in the disk file. The save test boots twice with one disk. In the first boot a process writes a file. The kernel writes the root of the process to the disk as a cpio archive, and the Go test reads it. The second boot takes that archive as its root, and a process reads the file back. The process server test runs an unmodified `std/serve` program as a process, over `std/user_net` and the virtio-net device. Go's client fetches three paths through a forwarded host port. Then the kernel sends SIGTERM, and the program exits with 0. The x86-64 image also reads the archive as the initrd of the PVH module list. The UDP tests run a `std/ip` echo server on port 7 behind a forwarded host port: the Go test sends three datagrams and reads each one back, which exercises the ARP reply, the IPv4 and UDP parse and the UDP send of the stack. The HTTP tests run a `std/tcp` listener on port 80 behind a forwarded host port, with `std/http` for the request and the response: Go's client fetches three paths, each on its own connection, which exercises the handshake, the data and the close of `std/tcp/conn` against a real peer, with the retransmission timers on the board's timer ticks. The interrupt variants of the HTTP tests sleep in `async.race` on the IRQ line of the device and on the timer line, instead of polling: the arm64 board enables the SPI of the device's node at the GIC distributor, the x86-64 board routes the GSI of the device's command line entry at the IOAPIC, and the bottom half acknowledges the device and drains the listener on each wake. The serve tests run one handler under the hosted `std/serve` on the runner and under `std/tcp/serve` on the kernel, send both the same scripted requests, and compare the answers: the status, the headers but the date, and the body. The script has a GET, a POST with a body, a HEAD, two pipelined requests on one connection, an HTTP/1.0 request, a request that expects `100 Continue`, and a request line that no parser frames. Only the `kernel-boot` job and `fernos-nightly.yml` install the full-system emulators, and `FERN_REQUIRE_QEMU_SYSTEM=1` there turns a missing one into a failure, so the tests SKIP everywhere else. The compile tests also need `qemu-aarch64` for the result on Linux, and `FERN_REQUIRE_ARM64_TOOLING=1` makes its absence a failure | Real hardware: qemu TCG has no caches, so the write-back identity map of the x86-64 image hides an uncached-MMIO fault. SMP: only the two-core tests start a second core, and that core runs only `@norc` code, so the top half and the reactor never run at once. A deadline on a kernel wait, which the program refuses, because a kernel has no clock. Caches: the kernel mapping keeps the Normal memory non-cacheable on arm64, as the reset entry does |
| Signal preemption (`TestX86_64SignalPreemption`, `TestArm64SignalPreemption`) | That a signal handler touches no Fern object (#11914): a census build doing heavy count traffic is interrupted by signals sent from outside, and must print what a quiet run prints with the same allocation and free counts | That any other context boundary is held. `docs/RC-DESIGN.md` §2.1 lists them |
| `TestSharedLibBusyLock` | That a `-shared` object's `__fern_busy` lock makes threads that enter at once take turns, with heap traffic and same-thread C callbacks, and that a thread that waits gets its turn beside a thread that asks for the turn again at once, on x86-64 and on arm64 under qemu | Real arm64 hardware: qemu runs the threads, but its memory model is the host's |
| `TestSharedLibNoRCCallsCDirectly` | That in a `-shared` object the call of a `@norc` function to a C import goes through the `__c_callN_unlocked` shim, which takes no step of `__fern_busy`, and that the call of other code keeps the `__c_callN` shim with the lock steps. It reads the assembly of the four `-shared` targets and builds each object | That the call runs: only `TestSharedLibBusyLock`'s `norc` mode runs it, on Linux. No test loads the object on Android |
| `TestSharedCSignatures` | That Fern and C agree on random signatures of scalars, structs and variadic arguments, from Fern to C and from C to an export or a callback. GCC and Clang compile the C side, on x86-64 and on arm64 under qemu. A pull request runs 1,000 signatures, and `nightly-fuzz.yml` runs 100,000. Set `FERN_C_SIGNATURES_SEED` to the seed in the name of a failed subtest to run it again | The Apple convention of arm64-darwin, and a variadic function that C calls in Fern, which Fern does not have |
| conformance leak census (`TestConformanceLeakCensusX86_64`) | That no conformance fixture leaks MORE than its pinned count of unpaired allocations (`internal/testing/e2e/testdata/conformance-leak-census.txt`): every runnable fixture is compiled by the self-host with the heap tracer on, run, and its `rctrace` records paired by pointer, so an alloc with no matching free is memory the program never gave back on the path it took. **Run it on any change to the self-host's rc lowering** (`ssaunits`, `ssarc`): it is the only gate that measures leaks over the whole conformance corpus. It also holds a crash floor: a fixture killed by a signal fails | WHERE the leak is: it pins counts, not sites, because a site is a return address that moves with any codegen change (the top sites print on failure). An over-RELEASE, which reads as a clean 0 — that is the underflow counter's half. Anything a fixture's own path does not execute, and anything outside `conformance/cases` (`examples/` whole programs are not in it). x86-64 only, like the tracer |
| Per-module / emit-all fixpoint | The compiler reproduces itself, deterministically | Any *stable* miscompile, including one affecting every program it sees |
| `make bootstrap` (bootstrap.yml `verify`, all three hosts) / `make distcheck` | That a checkout with NO Go toolchain reaches a working compiler: the pinned stage0 compiles the whole compiler, and the result compiles and runs a program. `distcheck` is the whole-program fixpoint — the compiler stage1 built recompiling the compiler, and the result doing it once more, byte-identically (stage2 == stage3) — the configuration no per-module fixpoint runs. Green since 2026-09-28 at 5.7 GB peak, in the same CI job (`docs/BOOTSTRAP.md`). Each stage's wall time and peak resident set are measured by `bootstrap.sh` and, on main, recorded to the commit's note under `refs/notes/perf` as lane `bootstrap-<host>` (`scripts/perf-history show bootstrap/x86-64-linux/stage2.peak_rss_mb`), so a regression in the compiler's own memory or speed on any host is a step in that trend. stage1 is left out of the comparison: its code was generated by the pin, which predates any codegen change since | `bootstrap` says nothing about what stage1 emits beyond the smoke program; a stage1 that miscompiles everything but `return 42` passes. `distcheck` is blind to a stable miscompile the same way every fixpoint is. On every host the fixed point is measured from the PIN; on arm64-linux the `verify` leg also runs the chain from a candidate the pin builds from the current source, and on arm64-darwin nothing at PR time does |
| `TestSelfHostArm64DarwinMachO*` (macos.yml) | That a Mach-O the SELF-HOST toolchain assembled and ad-hoc-signed actually LOADS and runs: the encoders and the Mach-O container of `arm64_native.fern`, executed by the XNU kernel. The exec half needs Apple Silicon, and it needs a driver the host can run — on darwin the `wasm_run` driver is built for `arm64-darwin` rather than as an x86-64 ELF, which is what the Linux shards use. Until #6849 the exec half ran on NO lane and an `add Xd, Xn, Xm, lsl #N` whose shift the self-host assembler silently dropped read every array element as `a[0]` | The Linux shards reach only the structural half (parse the Mach-O); they cannot launch it. And a kernel rejection is a hard failure here, not a skip — that distinction is #6042 |
| `TestSelfHostStage2FixpointArm64` (own CI job) | The arm64 emit is a fixed point of itself AND independent of the host arch: generation 2 is a real aarch64 compiler linked from generation 1's own asm, run under qemu, and the two must emit byte-identical output. Its distinguishing value is that generation 2 runs THROUGH the assembler's own output, which is what separates "the emitter is wrong" from "the assembler is wrong" — three arm64 assembler bugs were each mis-attributed to codegen first. **Run it before pushing any change to an exit-sweep CREDIT** (105 s locally): it is the only gate that has caught a whole-compiler miscompile the entire x86-64 set missed — #7548 shipped a reclaim credit that segfaulted gen2 while both construction matrices, `TestSelfHostRcPlanDiff`, the per-module fixpoint and all three x86-64 fixpoints were green | Everything the two generations get wrong *identically*, which is the same blindness every fixpoint has. The `self` case (gen2 recompiling the whole compiler) is behind `FERN_STAGE2_SELF=1` and does not run in CI, so the span it actually gates is four inputs, not the compiler |
| `TestSelfHostWholeCompilerArm64SingleProcessEmit` (cli job) | That the self-host CLI emits the WHOLE compiler for `-target arm64-linux` in ONE process: ~63 MB of text through its output accumulator, the shape that overran the accumulator's fixed 64 MiB buffer and segfaulted with no diagnostic (#8212) while the per-module whole-compiler build (one unit per process) and the fixture corpus stayed green | What the bytes say: it asserts exit 0 and a compiler-sized output, and leaves the text to the fixpoint and fixture legs |
| rc corpus (`conformance/cases/rc_corpus_*`, every conformance leg) | No rc over-release on the shapes it enumerates | Shapes it does not enumerate — add one when you fix an rc bug |
| arm64 high-heap gate (`TestArm64HighHeap*`, `internal/testing/e2e/arm64_high_heap_test.go`) | That heap pointers survive a round trip through memory when they are ABOVE 4 GiB — the address regime arm64-darwin runs in. Every other Linux/qemu lane sits at the 256 MiB arena hint, so a 32-bit load / store / compare of a heap pointer is green everywhere and wrong only on Apple hardware; that is exactly how the 4-byte Map-handle deref in the IR's wide `keys()` / `values()` builders reached main and SIGSEGV'd `map_keys_values_header_churn_free` on the macos-15 rc-corpus lane. `FERN_HIGH_HEAP=1` in the compiler's environment makes `asm_arm64_ir.fern` raise the hint to 8 GiB and qemu-aarch64 honours it, so the regime is reachable without a Mac. Three legs: the map half of the rc corpus re-run high (name-selected, with a floor so a rename cannot empty it), a set of non-Map pointer-round-trip shapes, and the same shapes at the DEFAULT hint so a failure is attributable to the address regime | Everything the two selections do not contain — this is a corpus, not a static analysis, and a truncation on a path no case walks is invisible. It also does not reproduce macOS: the hint is honoured here and IGNORED there, so it moves only the ARENA — .rodata, the binary image and the stack stay where Linux puts them, and a truncation of a non-heap address still needs the real `macos-15` lane |
| self-host arm64 high-heap gate (`TestSelfHostArm64HighHeap*`, `internal/testing/e2ecompiler/self_host_arm64_high_heap_test.go`) | The same property for the SELF-HOST arm64 emitter: `FERN_HIGH_HEAP=1` makes `asm_arm64_ir.fern` emit the 8 GiB arena hint, and the native gate's pointer-round-trip shapes (minus the two `Map[i64, _]` cases the self-host refuses, #10005) run under qemu on that heap, with the same shapes at the default hint as the control and a probe test pinning that the knob moves the hint. Until this gate, the self-host arm64 emit had never run with a heap pointer above 4 GiB except on the `macos-15` lane, where the stage-3 arena exhaustion (#8479) lived until it stopped reproducing on 2026-09-29; `bootstrap.yml`'s `verify-arm64-darwin` gates the darwin fixed point since | The same blind spots as the native gate: only the arena moves, and only the enumerated shapes are walked. It compiles the shapes with the self-host CLI built for x86-64, so it is not a run of the self-host compiler ITSELF on a high heap — that is the stage-2 self-compile, which needs the aarch64 compiler emitted with the knob (`docs/LOCAL-DEV-LOOP.md`) |
| Cliff corpus (`rc_arr_push_cliff_test.go`, `rc_call_result_materialise_test.go`, `rc_cliff_bytes_test.go`) | The compiler's x86-64 output emits no stray retain on the accumulator shapes it enumerates — i.e. they are not quadratic — and that the crossing COUNT and its byte WEIGHT stay in step | Over-*retains* on any other shape, and the arm64 and wasm emitters |
| Driver rc guard (`util.rc_underflow_guard`) | The compiler's OWN heap accounting stayed balanced while compiling | Leaks (an over-*retain* is silent), and anything outside the drivers |
| `TestSelfHostCompilerFreesWhatItAllocatesX86_64` | The self-host compiler, built with `FERN_LEAKCHECK`, frees every allocation it makes: one program to every target and output form (binary, `-emit asm`, `-g`, Android, Darwin, the wasm core module) and `checker.fern` to x86-64 asm. Also a `-check` with errors, a session of `-lsp` and of `-repl`, and `-interp`, `-fmt`, `-lint`, `-doc`, `-tangle`, `-weave`, `-vendor` and `-explain`. Also a signed index: `-index-keygen`, `-sign-index`, and a `-resolve` that accepts the signature, refuses a changed index and refuses a lower serial | An emitter path or a mode that no input reaches |
| `TestShippedFernPackageDownloadsFreeWhatTheyAllocate` | The shipped `fern`, built with `FERN_LEAKCHECK`, frees every allocation of a run that downloads a package: `-fetch` from a manifest and from a lock, `-add` of a URL, `-resolve` with an index, and each refusal (hash mismatch, an entry that escapes, a symlink, bytes that are not gzip, a cut archive, status 404, no server) | A download through TLS or a proxy, which `TestShippedFernTLSAndProxyDownloadsFreeWhatTheyAllocate` runs: TLS to a server with trust and to one without, and an HTTP proxy that gives the archive or status 502 |
| `TestSelfHostWasmHostResultsBalanceTheCensus` | The wasm runtime bodies that take a result from the host free it, as a core module and as a component: the return area, and the list and strings the host writes through cabi_realloc (`read_dir`, `env`, `args`, `environ`, the clocks, an `@import` list or string result) | The `@import` record, tuple, variant and sum result wrappers, which free their return areas the same way but are not run here. `config_get`'s free of the host's string: only a wasi:http proxy component reaches it, `TestPlatformConfigFromWasiConfig` runs it under `wasmtime serve`, and a proxy component reports no census |
| `TestCorpusFreesWhatItAllocates` and `TestUtilitiesFreeWhatTheyAllocate` (`internal/testing/coreutils`) | That every utility in `coreutils/` frees every allocation it makes on every path that returns from `main`: the first runs the WHOLE parity corpus (the same case functions the GNU gate and the self-host leg run, through `corpusRegistry`) against a build of each utility with `FERN_LEAKCHECK`, and every run that returned must print a balanced census (allocs equal to frees, zero live bytes); the second is the directory case the first cannot build on its own, a name of every length from 1 to 33 (the runtime's `read_dir` freed a name into the wrong size class when its length was a multiple of 8). The parity suites compare output and cannot see a leak; this is the leak gate over the largest programs in the tree after the compiler (#11915). Sharded with the parity giant in `test-coreutils.yml`, by the same utility partition | A run the `exit()` builtin ended, which the census line marks ` from=exit`: the frames above the call are never unwound, so what they hold (the state `main` built, in a usage error, `--help`, `--version` or a diagnostic through `gnu.die`) is not something the program could have freed; those runs are counted, not checked. A run that exec'd another program (`env`, `nice`, `nohup`, `chroot`), which leaves no census at all. A run a SIGNAL ended: a `tail -f` the harness stops with SIGTERM, a writer killed by SIGPIPE, a case that overran its bound; those have no exit to report at. A utility EVERY one of whose cases left through `exit()` fails, so a success path that leaves that way is sent back to return from `main`. A path no case takes. The multicall binary, which the gate does not build with the census |
| `runAppProgram` (`internal/testing/e2e/android_paper_test.go`), which the `TestAndroid…` and `TestWalkie…` tests call for each suite and each host tool of an example app, directly or through `runAppSuite` and `runAppIconSuite` | That each `std/test` suite of an Android example app passes, and that each suite and host tool frees each block that it allocates. The helper builds the program for the host with `FERN_LEAKCHECK`, and the run must print a census with allocations equal to frees and zero live bytes. | A leak that only a phone shows: the suites run the logic of an app with a fake device, not the JNI code of `app.fern`. |
| `TestSelfHostX86WholeProgramMatchesGNUAs` | That `x86_native.fern` assembles a WHOLE PROGRAM — the x86 emitter's own output, runtime and all — into the same instruction stream GNU as does: same count, same mnemonics, same operands, and every direct branch landing on the same instruction. This is the x86 twin of `TestSelfHostArm64WholeProgramMatchesGas` and the gate the #6544 testl/testq bug needed; it found `movzbl` encoded as the 64-bit form on its first run | Encoding LENGTH, which it logs rather than asserts while #7949 (self-host rel8 relaxation) is open — the self-host emits every branch as rel32, so its `.text` runs ~9% longer than gas's on the same input. Operands of rip-relative forms, whose addresses the two lay out differently. And it is one program: what the emitter does not emit is not covered |
| `TestSelfHostRetainedNativeBodiesArm64Linux`, `…X86_64Linux` and `…Wasm32Wasi` (one test for each target, `compiler/drivers/ssaretained_run.fern`, and `ssaretainedmachines_run.fern` for the text machines, every self-host e2e shard; two processes because the sanitizer keeps every freed block, so a driver's peak memory is its total allocation) | That the x86-64 text of the retained runtime helpers — `__fern_arr_box`, `__fern_arr_push`, `__fn___fern_arr_dec`, `__fn___fern_str_free`, a record constructor and its inline release guards — still satisfies the text machines (`compiler/ssa*machine*.fern`, `ssa*isa*.fern`): symbolic executors over the emitted instructions that derive each helper's stated effect (the box's capacity, count and shape words written once, the stack and the other registers preserved, one allocator call) from its instruction stream, with mutation controls that must be refused. **Any change to a helper's emitted shape is red here until its machine is extended**: each machine follows the paths its domain decides (the array box's machine runs the class's slot both holding a recycled block and empty, so its inlined freelist pop is a verified body with one allocator call on the empty slot; the release machines walk all three entries of `__fn___fern_arr_dec` and `__fn___fern_str_free`, the stack entry, `.r` and the `.u` past the floor test), and a path it cannot decide, a reordered release guard or an entry label the selector does not know is a refused body, not a verified one (#12312 pulled four such slices to re-land them each with its proof) | arm64 and wasm helper text; what the helpers cost; any helper the machines do not model |
| Self-host unwind data (`internal/testing/e2ecompiler` `TestSelfHostUnwindData`, `TestSelfHostMachOPlacesEhFrame`; `internal/testing/e2e` `TestArm64DarwinEhFrame`) | That the unwind data reaches the image. `TestSelfHostUnwindData` builds a real program with the self-host CLI for both Linux targets and checks PT_GNU_EH_FRAME, the header's eh_frame_ptr, and one FDE per user function starting at its `-g` symbol. The Darwin tests check that `__eh_frame` is in `__TEXT` of the Mach-O image | Whether the rows are correct: the next row has that gate. No test compares the bytes with those of GNU as or llvm-mc |
| Self-host debugger tests (`internal/testing/e2ecompiler` `TestSelfHostUnwindsAtEachInstruction`, `TestSelfHostGDBShowsEachType`, `TestSelfHostDWARFVerifies`, `TestSelfHostDWARF*Vars`, `TestSelfHostDWARFFunctionEntry`; `internal/testing/e2e` `TestArm64DarwinLLDBBreakpointByLine`, `TestArm64DarwinLLDBShowsEachType`) | That a debugger can use a `-g` image. The first test steps gdb through each instruction of two programs, and compares the frames that gdb finds with the calls that are open. One of the programs aborts. The two tests of each type stop gdb and LLDB in one program, and compare the text of each value with the text that the program gives (`docs/DEBUGGING.md`). `TestSelfHostDWARFVerifies` gives an image of each conformance program to `llvm-dwarfdump --verify`, for one of three targets in turn, and a warning is a failure. The gdb tests use the instruction set of the host, so the x86-64 and the aarch64 lanes check one target each. `FERN_REQUIRE_DEBUGGERS=1` makes a missing gdb, lldb or llvm-dwarfdump a failure. Each CI lane that has these tests sets it | The instructions that the two programs do not reach. The frames of an arm64-darwin program: lldb sets a breakpoint there and does not step. Whether a value that gdb shows is correct outside the programs of the variable tests |
| Assembler vocabulary tables (`internal/tables/x86tbl`, `internal/tables/arm64tbl`; `cmd/x86tblgen` / `cmd/arm64tblgen` staleness + table-shape tests; `internal/testing/e2ecompiler` `TestSelfHostX86TableRowsMatchGas`, `TestSelfHostArm64TableRowsMatchGas`, `TestSelfHostArm64VecTableRowsMatchGas`) | That the self-host assembler reaches every mnemonic its vocabulary claims, encoding each to GNU as's bytes. One Go table per ISA is the vocabulary. The arm64 table also gives the operand shapes of each mnemonic (`internal/tables/arm64tbl/forms.go`), and the assembler refuses a line that no shape takes. The self-host's predicates, allow-list and base-word lookups are generated from it between marker comments in the `.fern` — the staleness test regenerates and diffs, and the markers test keeps that from passing vacuously. Every row's probe then goes through the self-host assembler and GNU as and the bytes must match: that is the gate on a mnemonic the allow-list or a lookup claims and the dispatch does not reach (the #6060 shape). The scrape it replaced read `mnem == "…"` literals out of the Fern source and could not see a family dispatched by pattern; its `^b\.?[a-z]{2}$` condition-alias exclusion also matched `brk`, which sat unported inside it | Encoder LOGIC: the tables carry vocabulary, operand shape and, for the FP / carry / widening-multiply / negated-logical / conditional-select families, the base word — how a family turns operands into the rest of the word is hand-written, and the form differentials (`TestSelfHost{X86,Arm64}*FormsMatchGas`, `TestSelfHostArm64MemOffsetsMatchGas`) are what compare that. One probe per row: a second operand shape of the same mnemonic is the form differentials' business |
| Operand differentials (`internal/testing/e2ecompiler` `TestSelfHostX86OperandsMatchAssemblers`, `TestSelfHostArm64OperandsMatchAssemblers`, `TestAsmJudgeFindsPlantedFaults`) | That each operand shape that `x86_native.fern` or `arm64_native.fern` accepts gives the bytes of GNU as or of llvm-mc, and that it refuses each line that the two assemblers refuse. The test starts from the probes of the vocabulary table and the form differential. It changes one operand at a time, through each register class, each scale, and the limits of each displacement and immediate. It also decodes the bytes with llvm-mc and compares the text with the input. On arm64 it also changes all operands of one class together, because the three registers of an addition have one width. The x86-64 set is approximately 755,000 lines in 40 seconds. The arm64 set is approximately 811,000 lines in 115 seconds. Each PR runs all of the two sets. `TestAsmJudgeFindsPlantedFaults` puts an error in each part of an encoding, and each error must give a finding. The test needs `llvm-mc`, and `FERN_REQUIRE_LLVM_MC=1` makes its absence a failure | A shape that only the self-host refuses: the test writes the number of these to its log, and a program that needs one fails with a message at compile time. The distance in an operand that names a label, because the case has no text to compare after the decode |
| `RUN_SECCOMP_CORPUS=1` (`TestSeccompFixtureCorpus`) | The seccomp filter is not too TIGHT: every runnable fixture behaves identically sandboxed and not | Whether the filter DENIES anything — that is `TestSeccompFilterDenies`. A permit-all filter passes this gate trivially |
| `RUN_SHRINK_PROPERTY=1` (`TestGenBytesShrinkIsMonotonicAndValid`) | fernsmith's minimisation contract: chopping a byte off a corpus yields a program that still type-checks and is never LARGER, so a failing fuzz input reduces to a small repro. Runs over all three byte-driven entry points — `GenBytes`, `GenMainBytes`, `GenPrintableMainBytes` — at 2 seeds each unguarded; the env var widens it to 24. Checking only `GenBytes` left the two corpora the differential oracles actually shrink unproven, and adding the other two immediately found two fall-throughs that were not the smallest branch | Whether the generated programs are interesting. A generator that emitted `function main(): i32 { return 0i32; }` for every input satisfies it perfectly |
| `scripts/fernsmith-mutant` (`TestFernsmithShrinksAPlantedMiscompile`, `FERN_FERNSMITH_MUTANT`) | That the exit-byte generator CATCHES a closure miscompile: the script plants a parameter/capture swap on both closure paths `compiler/lift.fern` builds, sweeps `GenMainBytes` corpora against the interpreter, shrinks the first divergence with `fernsmith.ShrinkMainBytes` (truncation, deleting helpers and statements, hoisting a smaller expression of the same type) to at most 1,024 bytes past the preamble, and checks the repro against the unplanted compiler. Runs nightly (`nightly-fuzz.yml`, `fernsmith-mutant`), and by hand after a generator change that could thin the closure shapes. The plants and their anchors are in `scripts/fernsmith-mutant-plants.json`. On each pull request, `TestFernsmithMutantAnchorsExist` checks each anchor in `compiler/lift.fern` | That the repro is MINIMAL: the plant shrinks from 541 bytes to 270. Nor that the generator catches anything else: one plant measures one bug shape (the mutation score below measures many), and this one is caught at corpus 18 since fernsmith's closure cluster writes a parameter and a capture of one type on purpose; at random it took 418 |
| Self-host checker CODE differential (`internal/testing/e2ecompiler/self_host_checker_codes_test.go`) | That the two checkers ACCEPT AND REJECT the same programs: `TestSelfHostCheckerCodesX86_64` pins a hardcoded code set per row AND compares against the Go checker, `TestSelfHostChecker{,Bundle}DifferentialX86_64` use the Go checker as sole oracle. Both halves compare only the codes that both checkers report: E049, E050, E051, E053, E063, E065, E067 and E082 belong to the self-host checker alone (#16331), and `e2eharness.SharedCodes` removes them from the Go comparison. The hardcoded half is not redundancy — a pure differential cannot tell "both emit E072" from "neither emits anything" | What the two checkers SAY. It scrapes `E\d{3}` and discards the rest, so the two can word the same code arbitrarily differently, or identically wrongly. #6990 shipped four hints naming a spelling that does not compile, in both checkers, under a green run of this gate (#7018). **And every row is a stdlib-free single-file program**, so a self-host checker change that false-positives on real library code passes it green: #7500's E063 mirror did exactly that, then failed 154 tests across a dozen lanes the moment a program importing `std/bigint` was compiled. On a self-host CHECKER change this gate is necessary and not sufficient — pair it with `TestSelfHostStdTestE2E`, which compiles the stdlib |
| Self-host front end and interpreter against the corpus (`internal/testing/e2e` `TestFernFixturesSelfHostCheck`, `TestFernFixturesSelfHostInterp`, `TestGrammarDerivesSelfHostParsedSources`; the `fixtures-selfhost-front-end` lane, `FERN_SELFHOST_FIXTURES=1`) | What ships, held to the corpus the Go front end and interpreter are held to. The check leg runs every `expected.error` case through `fern -check` and applies `TestFernFixtures`' contract: every sidecar line reported, and no code the sidecar does not name. The interp leg runs every interp-selected case through `fern -interp`. Each pins its divergences in `testdata/selfhost-{check,interp}-known-divergences.txt`, exact in both directions. The grammar leg requires `spec/grammar.ebnf` to derive every repository source the self-host parser accepts (`fern -fmt` is the probe) | The REPL and the playground, which share the interpreter but are driven differently. Diagnostic positions and carets, which the check leg does not compare. The grammar's converse: a source the grammar derives and the self-host parser refuses |
| Self-host interpreter against the stdlib suites (`internal/testing/e2ecompiler` `TestSelfHostStdTestInterp`; the `selfhost-stdtest-interp` job) | That `fern -interp` prints the same TAP stream and exits with the same code as the Go oracle's interpreter, for each `tests/stdlib` suite that `TestSelfHostStdTestE2E` compiles. These suites import the real stdlib, so this leg reaches the trait dispatch and the raw-storage paths that the single-file corpus cases do not | The TLS suites, and the suites that `interpSlowStdTests` names because each takes more than a minute under the interpreter |
| The interpreter slot check (`FERN_DEBUG_INTERP_SLOTS=1`; `internal/testing/e2ecompiler` `TestSelfHostInterpSlots`) | That the slot in each identifier names the binding that the scan by name finds. `compiler/interpslots.fern` gives each read of a local a scope and an index. With the flag, `fern -interp` makes the scan too, and it stops the program when the two results are different. Each interpreter test of `internal/testing/e2ecompiler` and the interp leg of the fixture corpus run with the flag. `TestSelfHostInterpSlots` also pins that each local of one source gets a slot | A program shape that no suite runs. A slot that does not hold the name is not an error: the interpreter then makes the scan, so a pass that gives no slots is slow and passes the check. Only the count in `TestSelfHostInterpSlots` holds that |
| Self-host checker HINT-TEXT differential (`internal/testing/e2ecompiler/self_host_checker_hint_text_test.go`) | That the two checkers give the same ADVICE where a diagnostic tells the reader what to write. Deliberately narrow: the corpus holds only messages naming a spelling, since that is the text where a difference is a bug rather than a style — forcing all prose into lockstep would fight the partial self-host checker. `hintTextDivergences` records the rows meant to differ, and is exact in both directions: a listed row that CONVERGES fails too. "Self-host says nothing" is listed as a divergence rather than skipped, so the port's remaining hint gaps are enumerable. Runs the driver built for the host through the shared driver cache | Every message outside the corpus, and whether the advice is CORRECT — two checkers can agree on a hint that does not compile. That half is `internal/check/checker/derive_hint_test.go` (compile the suggestion) and `internal/testing/sourcelint/diag_suggestion_spelling_test.go` (no bare trait name in either checker) |
| Self-host checker code SEQUENCE (`internal/testing/e2ecompiler/self_host_checker_code_sequence_test.go`) | The ORDER the self-host emits diagnostics in and HOW MANY TIMES it emits each code (a row sets `withMsg` to compare `CODE(message)` instead, which is what gates order in a single-code pass like E053) — the one thing every other checker gate reduces away before comparing. Row-based: each pins one program's codes joined in emission order, duplicates kept. Pins CURRENT behaviour, not a claim it is right; the codes differential remains the gate for WHICH codes are correct. Earned its place on its first run by exposing a nested-lambda E049 gap (#7363), and has since caught three more in the E060/E062 pair — two downcasts silently accepted and a struct literal's `...base` visited after its fields | Every program outside its rows. Note a plain row compares CODES only, so two diagnostics with the same code swapping places is invisible to it — set `withMsg` on any row whose codes do not discriminate its diagnostics, or the row silently gates nothing about order |
| `bind_stmt` / `check_stmt` scope parity (`internal/testing/e2ecompiler/self_host_bind_stmt_parity_test.go` + `internal/testing/sourcelint/bind_stmt_arms_test.go`) | That the checker's two statement steppers bind the same names to the same types. Twelve diagnostic walkers thread their scope through `bind_stmt`, which skips the inference `check_stmt` does for a type they all discard (#8181), so a disagreement resolves a name in the type-check pass and loses it in every diagnostic pass — surfacing as a spurious or missing diagnostic far from the statement that caused it. The e2e half runs `bind_stmt_parity_run.fern` built for the host over a corpus held to covering every `ast.Stmt` form, comparing the bindings statement by statement; the sourcelint half reads the two functions' match arms out of checker.fern and pins the set that may rebind at all | Neither half covers the other, on purpose. The corpus catches a wrong binding RULE and only for shapes it contains; a NEW binding form is by definition not in it, which is what the arm lint is for. And the lint reads arms, so a rule changed INSIDE the StmtVar arm is invisible to it. Anything `check_expr` types the same either way is invisible to both — the recursive-local self-binding is the live example, since a lambda types from its declared signature |
| IEEE 754 reference (`TestSelfHostFloatIEEE754`, `TestSelfHostInterpFloatIEEE754`, `docs/FLOAT-SEMANTICS.md`) | Each basic `f32` and `f64` operation and conversion gives the bits that exact rational arithmetic gives, on x86-64, arm64, WebAssembly and in the two interpreters. It runs each operation as code, as a constant, in an expression that an optimizer can rewrite, and in a loop over an array | The inputs are boundaries and a fixed set of random values, not all inputs. It does not check the bits of a NaN, or `sin` and the other functions |
| Each `f32` input (`TestSelfHostFloatUnary`) | That each `f32` operation with one operand gives the bits of a reference that uses integer arithmetic only: square root, absolute value, negation, `floor`, `ceil`, `trunc`, `round`, the conversions to and from `f64`, `f16` and the integer types, and the `f32x4` operations. It runs on x86-64, arm64 and WebAssembly. A pull request tests 69,632 inputs for each operation. `FERN_FLOAT_ALL=1` tests all 2^32, and the `float-unary` job of `nightly-fuzz.yml` does so each night | An operation with two operands. The bits of a NaN. The interpreters and the constant folder |
| Translation validation (`TestDifferential_TranslationValidationStrength`, `internal/testing/tv`, `docs/TRANSLATION-VALIDATION.md`) | Every strength reduction the compiler makes on fernsmith programs and the stdlib they reach computes what the replaced code did FOR ALL INPUTS, proved by Z3 over the integer fragment of `docs/INTEGER-SEMANTICS.md`, not sampled. A planted signed `x / 2^n -> x >> n` is refuted with a model. 256 seeds per PR, the 2048-seed window nightly | Every other pass of the op list: only `reduce_strength_ex` has this dump. Ops outside the model (floats, pointer-width, memory, calls, control flow) are barriers the pass must leave unchanged, not proved. A rewrite that never fires on the corpus is never checked; the `tv` unit tests cover the strength table directly |
| Removed bounds checks (`internal/testing/e2ecompiler` `TestSelfHostRemovedBoundsChecksProved`, `TestSelfHostKeptBoundsChecksNotProved`, `TestSelfHostRemovedBoundsChecksOfPrograms`, `docs/TRANSLATION-VALIDATION.md`) | That Z3 proves each bounds check that `compiler/ssabounds.fern` and `compiler/semversion.fern` remove from the programs of the range proof differential, for all inputs. The prover reads the graph after the pass and not the reason of the pass. It must refuse a claim on a check that can fail. In pigz and rg no removed check has a path to a failure in the model | The facts that a pass takes from other functions: the prover takes them as true. The code after the pass: register allocation and the emitters. A claim of pigz or rg that Z3 does not decide in one second is in the log and is not a failure |
| Passes of the machine SSA (`TestSelfHostSSAPassesProved`, `TestDifferential_TranslationValidationSSA`, `TestSSAPassTable`, `docs/TRANSLATION-VALIDATION.md`) | That Z3 proves, for all inputs, each change that a validated pass makes to the programs of the test. The prover compares the graph before the pass with the graph after it. It must refuse faults that the test plants. Each pass has a row in the table of the document, with its state | The passes that the table gives as not validated, which include each pass that changes a call or a store. That a moved load reads a valid address. Register allocation and the emitters. A rewrite that no program of the tests uses |
| Passes of the semantic graph (`TestSelfHostSemPassesProved`, `TestDifferential_TranslationValidationSem`, `TestProveSem`, `docs/TRANSLATION-VALIDATION.md`) | That Z3 proves, for all inputs, each change that a validated semantic pass makes to the programs of the test. A pass must not use an array read again after a builtin that can write into the array. It must refuse faults that the test plants | The passes that the table of the document gives as not validated, which include each pass of the whole module. The ownership of a value: the certifier examines it |
| Litmus tests (`TestSelfHostLitmus`, `tests/litmus`, `scripts/litmus`) | The code that the compiler emits for the atomics on arm64 and x86-64 keeps the memory-ordering contract of `docs/BARE-METAL-PLAN.md` ("5. Atomics"), by the models of herd7. The test compares the emitted code with the code that herd7 examined, and the results with the contract. herd7 runs in `litmus.yml` each week, not in the test | Programs other than the threads in `tests/litmus/threads.fern`, and the locks that the runtime writes in assembly |
| Self-host differential (`internal/testing/e2e/diff_oracle_selfhost_test.go`, `TestDifferential_SelfHostX86_64`, `FERN_SELFHOST_DIFF=1`) | The SELF-HOST compiler agrees with interp on exit codes, over its own 512-seed corpus, compiled through the real CLI and linked with gcc. This is the path the closure-dispatch cluster (#5001/#5007/#5009/#5026) lived on, and the only sweep that reaches it. The compile takes the semantic lowering (`semsource` / `ssaunits` / `ssarc`, `docs/SELFHOST-SEMANTIC-SOURCE.md`), and a seed the compiler refuses FAILS (`compilerRefused`) rather than skipping as a coverage gap: the typed lowering declining part of it, the rc certifier finding unbalanced counts, or the IR verifier (on as `FERN_IR_VERIFY=quiet` in every leg compile) finding malformed IR. The arm64 and wasm legs hold the same. Per PR as `diff-selfhost-x86_64` and nightly in four shards over the moving window | Seeds the compiler declines as a coverage gap: they skip (none did at the last measurement, 2026-08-20; an 0.85 floor on the run ratio stops the leg quietly hollowing out). Memory correctness with a right answer — that is the sanitize leg below. The other two self-host targets: this leg is x86-64 only, and `-target arm64-linux` is the path where the compiler emits, assembles AND links by itself. And whatever sits in its known-divergences file |
| Text check (`internal/testing/ssatext`) | The text of the two SSA emitters agrees with the SSA that it comes from. Each instruction reads the value that it must read. Each phi is in its home at the start of its block. Each call keeps the values that are live across it. `TestSelfHostSSAText*` in `internal/testing/e2ecompiler` does this check on `sort` and on the compiler, for x86-64 and arm64. `TestFernFixturesSelfHostSSAText` (`FERN_SELFHOST_FIXTURES=1`) does it on each fixture. `TestDifferential_SelfHostX86_64` and `TestDifferential_SelfHostArm64` do it on each seed. The design is in "The text check" of `docs/SELFHOST-SSA-BACKEND.md` | The operation that an instruction does. The order of two operands of one instruction. The text of `-sanitize` and `-harden` |
| Self-host sanitize differential (`TestDifferential_SelfHostSanitizeX86_64`, `FERN_SELFHOST_DIFF=1`) | The same corpus built under `-sanitize`: each seed agrees with interp AND the binary reports no rc over-release, no use of a freed block and no leak (`docs/SANITIZER.md`). fernsmith's ownership cluster and nested aggregates are the shapes it judges. Per PR as a step of `diff-selfhost-sanitize-arm64-wasm`, nightly in four shards over the moving window. `TestDifferential_SelfHostSanitizeArm64` and `TestDifferential_SelfHostSanitizeWasm` are its siblings on the other two backends, nightly only | The unsanitized code path — `-sanitize` changes the emitted code, so a codegen bug only the plain build has is the plain leg's to catch |
| `FERN_MUTATION_SCORE=N` (`TestFernsmithMutationScore`) | The fuzzer's MUTATION SCORE: N faults planted one at a time in the lowering, rc and x86-64 emission sources (operator swaps, a deleted assignment), each built and judged under `-sanitize` on `FERN_MUTATION_SEEDS` fernsmith programs, half from `GenMain` and half from `GenPrintableMain`, by exit code and stdout. Prints the score and every survivor — the generator's blind spots. `docs/FUZZING.md` | Not a gate yet: no floor until enough mutants are measured for the number to be stable. Some survivors are equivalent mutants nothing can kill |
| Self-host SSA backend (`internal/testing/e2ecompiler/self_host_ssa_backend_test.go`, `TestSelfHostSSABackend*`) | That the self-host register path (`docs/SELFHOST-SSA-BACKEND.md`), the only emitter on the native ISAs, agrees with the `fern` launcher's build: each program is compiled by the self-host CLI built for this host and by the `fern` launcher it was built with, for every target the host can run output for (its own ISA natively, the other under qemu when present), run, and compared on stdout AND exit status. The programs are the shapes the register path once got wrong or emits specially (loop-carried phis, immediates, the box layouts, the OS floor through the flat-op arm, dyn dispatch). Also that `-backend ssa` is byte-identical to the default, that `-backend flat` is refused on the native ISAs and names wasm's one emitter, and the emitted-shape pins (frame sized by spills, the five-instruction loop, inline rc primitives). Builds the CLI for the host (arm64-darwin Mach-O on Apple Silicon, arm64-linux ELF on arm64 Linux, x86-64 ELF on x86-64 Linux) | Every program outside its list — the corpus is the fixture legs below, where a function the lift cannot take is a compile FAILURE naming the op (there is no stack machine to decline onto, so coverage needs no tally). And the emitted code's size or speed, which the ssa-log entries carry |
| Self-host SSA lift admission census (`internal/testing/e2ecompiler/self_host_ssa_lift_admits_test.go`, `TestSelfHostSSALiftAdmitsEveryOp`) | WHICH IR op kinds the register path declines, over every registered kind: the production lift admits an op as an instruction of its own or through an arm of its own (`emit_flat_op`), and the golden pins the three it cannot, the kinds nothing produces. A new op kind whose pop count `ir.op_pops` does not model is a new line here, not a silent decline on every program that uses it | Whether the arm is CORRECT. That is the SSA backend row above, per program |
| Self-host async export (`internal/testing/e2ecompiler/self_host_wasm_async_export_test.go`, `TestSelfHostWasmAsyncExport{,Refusals}`) | That `-target wasm32-wasi` lifts each `async function` as a top-level `async func` of the component, beside the run entry, and that under wasmtime's async features each scalar type crosses intact, as does a void result. Also that a signature the lift cannot take, a name with no kebab-case form, and any async export on `wasm32-wasi-http` are refused | A host other than wasmtime; a callback (stackless) lift, which the self-host does not emit |
| Self-host async import (`internal/testing/e2ecompiler/self_host_wasm_async_import_test.go`, `TestSelfHostWasmAsyncImport{,Memory,Refusals}`) | That `-target wasm32-wasi` turns each `@import(iface, name) async function` of an interface the `fern` world does not declare into an import of that interface, lowered with the async option, and that a call waits for the result. That includes a call still pending when the lower returns, since the WAT provider yields before task.return. The consumer is linked with the provider by `wasm-tools compose` and run under wasmtime's async features, for each scalar type and a void result. `…Memory` does the same for string, list and tuple parameters and string and list results. Also that a struct parameter, parameters flattening past four core values and an interface the world declares are refused | A provider that is not a sibling component |
| Self-host `Stream[T]` (`internal/testing/e2ecompiler/self_host_wasm_async_stream_test.go`, `TestSelfHostWasmAsyncStream`) | That an async import's `Stream[T]` result is read to EOF into the `T[]` its call returns (u8, s32 and f64; forty s32s, so the buffer grows), that `for x in` iterates it, and that a `T[]` argument to a `Stream[T]` parameter is written out and dropped so the provider reads it to EOF. The provider moves two elements at a time, so both directions wait on a blocked op | Lazy iteration: the self-host collects a stream before the loop runs; a `Stream[T]` anywhere but an async import's signature, which the checker refuses as an unknown type |
| Self-host wasi:http target (`internal/testing/e2ecompiler/self_host_wasi_http_target_test.go`, `TestSelfHostWasiHttpTarget*`; the composer's `TestSelfHostComposeHttpFromProxyWorld`; the extern bridge's `TestSelfHostExternHeapResultCustomProvider`) | That `fern.fern -target wasm32-wasi-http` builds a wasi:http/incoming-handler component that validates under wasm-tools and, under `wasmtime serve`, routes on path and method, echoes a body, reads a request header and sets response headers — and that the component the `fern` launcher builds answers the same requests the same (`…MatchesNative`, the #6636 differential). Under it: the composer gate composes a hand-written handler core against the embedded proxy world (the `[resource-drop]` lowering and the incoming-handler lift), and the bridge gate drives every `@import` result shape the entry reads through — `Option[string]`, `Result[u8[], i32]`, a string-arm variant, `(string, string)[]`, a `Result` beside string params — against a hand-written provider component. `…CoreModule` pins the `-emit core-module` form the playground's browser host instantiates (the export names, and imports from the two interfaces `web/wasi-http-shim.js` implements only); `…NeedsHandle` the refusal of a handler-less program. `TestSelfHostWasiHttpStreamsBodies` (`self_host_wasi_http_streaming_test.go`) proves that the handler reads the request body lazily while the response streams chunk by chunk, with its trailers. It also proves a 500 for a file body and a 413 for a chunked body past the limit | Everything the handler does with the request between reading and answering, which is the program's own; the browser host itself (the Playwright lane); and a proxy host other than wasmtime |
| Self-host arm64 differential (`internal/testing/e2e/diff_oracle_selfhost_arm64_leg_test.go`, `TestDifferential_SelfHostArm64`, `FERN_SELFHOST_DIFF=1`) | The same corpus through the self-host ARM64 emitter. This is the only differential where the self-host assembles AND links the artifact itself (`arm64_native` + `elf.fern`), so an assembler gap arrives as a compile failure naming the mnemonic rather than a link error. It fails a seed the typed lowering refuses, as its x86-64 sibling does | Wasm, which is the row below. Whatever sits in its known-divergence file, which is exact in both directions |
| Self-host wasm differential (`internal/testing/e2e/diff_oracle_selfhost_wasm_leg_test.go`, `TestDifferential_SelfHostWasm`, `FERN_SELFHOST_DIFF=1`) | The same corpus through the self-host WASM emitter — a different emitter over a different string and map layout (inline string blocks with no data pointer, a hash map rather than parallel arrays), and the one where the semantic lowering reaches a map column's release through a funcref table slot instead of a code address. It fails a seed the typed lowering refuses, as its x86-64 and arm64 siblings do. Found two real bugs on its first run: the map runtime bundle gated on the ops that BUILD a map, so a module that only READ one emitted calls into a runtime it never carried (fixed), and #9468 | **The VALUE of any seed whose oracle byte is >= 126.** WASI refuses an exit status outside `[0..126)`, so such a module exits 1 and its answer is unreadable; those seeds are still asserted to neither trap nor be rejected, but the number is not compared, and they are counted out of `selfHostWasmDiffMinRunRatio` so the floor measures what was actually compared. Measured 2026-09-16 over seeds 0..63: 34 compared, 27 uncomparable |
| `scripts/selfhost-emit-hashes` (manual, before/after) | A refactor of the self-host compiler was PURE: the bytes it emits for the whole fixture corpus, on all three backends, are unchanged | Anything the corpus does not exercise. It says the output did not move, never that the output is right |
| `scripts/perf-bench` + `scripts/ci-check-perf` (perf.yml) | That the emitted and the retired instruction counts of the `bench` corpus have not moved. Both metrics are deterministic per commit — a static count is a property of the emitted text, a retired count on a static binary repeats to the digit — so the 1% default tolerance is a significance threshold, not a noise floor, and a 1% regression is real. Baseline: `.github/perf-baseline.txt` | Everything the corpus does not contain, which today is most of the language. Wall time, which it deliberately does not measure. The cost of a compile, which `scripts/phase-bench --cost` gates. It is STRICT (`FERN_CI_PERF_GATE_STRICT=1`, #9647): a finding in either direction fails the job, so a PR that moves a row re-banks it |
| `scripts/perf-bench-selfhost` + `scripts/ci-check-perf` (perf.yml) | That what the SELF-HOST compiler EMITS for the `bench` corpus has not moved, on all THREE targets from one build — the static count needs no execution, so one binary cross-emits x86-64, arm64 and wasm. Deterministic per commit (verified over three consecutive runs), so the 1% default is a significance threshold. Its real subject is the RATIO between targets on one program: one backend drifting from the others is what an unconditionally-emitted runtime bundle looks like, which is how arm64 carried ~400 instructions of f64 transcendental runtime in every program until #2649 gated it. It also builds four real programs (jq, Markdown, ULC and `sort`) for each target and compares the size of each image. A move of more than 1% fails the lane. Baseline: `.github/perf-baseline-selfhost.txt`. To find the function that moved a row, use `fern -size-report` (`docs/SIZE-REPORT.md`) | Correctness — it says the output did not change size, never that it is right, so pair it with the fixpoint and `internal/testing/e2ecompiler`. Everything the corpus does not contain. The cost of a compile, which `scripts/phase-bench --cost` gates. Per-module builds, which over-approximate needs and so hold runtime a single-unit compile drops. |
| `scripts/phase-bench --cost` + `scripts/ci-check-perf` (perf.yml, x86-64) | That the instructions of each phase of a compile and the peak of the heap have not moved, for an empty program, a generated program and the front end of the compiler (`docs/COMPILER-PERFORMANCE.md`). The limit is 1% for the instructions of a compile, 2% for one phase and 3% for the heap, and the lane is strict. Baseline: `.github/compile-cost-baseline.txt` | The self-compile, which is too slow under valgrind. The time of a phase and the peak RSS, which the lane records and does not gate. Compiles to arm64 and wasm, and compiles with more than one job |
| `scripts/debug-census` + `scripts/ci-check-perf` (perf.yml, x86-64) | That the share of the source lines and of the variables that a debugger cannot reach has not moved, for `jq`, `pigz` and `rg` built with `-g` for the two Linux targets. The lane is strict. Baseline: `.github/debug-census-baseline.txt`. `go run ./cmd/debugcensus -list` names each missing line and variable | Whether a location holds the correct value. The sources of the compiler, which are not in the census because each change to them moves the counts |
| `scripts/scale-bench` (perf.yml, x86-64) | That two times the source takes at most 2.5 times the instructions, for 40 dimensions of a program on x86-64, arm64 and wasm, and that the larger program compiles in 30 s and 2 GB (`docs/COMPILER-PERFORMANCE.md`) | Growth in a dimension that no generator has, and growth that two dimensions make together. A constant factor: `scripts/ci-check-perf` owns that |
| `scripts/selfhost-alloc-bench` + `scripts/ci-check-perf` (perf.yml) | That the self-host compiler's ALLOCATION compiling `compiler/drivers/checker_check_run.fern` has not moved — `allocs` and `frees` from a `FERN_LEAKCHECK`-instrumented build, baselined separately so a change that stops freeing shows as one row moving rather than being netted away. `docs/IR-SELFCOMPILE-OOM-FINDINGS.md` pins the self-compile's binding constraint on allocation PERFORMED, and no other lane can see it: `cliff` counts only what the append cliff copies, so a quadratic `.with` or a per-occurrence substring moves neither of its metrics, and the two size lanes never run a compile at all. Exact per commit AND per checkout PATH — they repeat to the digit on one path, but the compiler is handed absolute paths and allocates a handful FEWER for a longer one, a spread of 5 counts end to end that reproduces on unrelated compiler binaries, so a local run legitimately differs from CI by a count or two. Four orders of magnitude inside the 1% default, which stays a significance threshold: #8224's in-place-field-append leak fix moved the pair by −226 / −186, #8186's superseded-field own move by +93856 / +75061, and #8274's use-after-free fix for the first of those by +4887 / +4137 — correctness buying back allocation, since its loop refusal falls back to the clone form. The baseline is re-banked onto the merged head each time rather than left carrying the drift. CEILINGED since #9963, alone among the perf lanes: the baseline sat 82% behind main for six days while the comparator warned correctly on every run, so a 1% tolerance was being measured against a figure 82% away and could report nothing smaller. `FERN_CI_PERF_GATE_MAX_DRIFT=10` fails past 10% absolute drift in either direction while the 1% tolerance stays a warning — deliberately NOT plain `FERN_CI_PERF_GATE_STRICT`, which makes the tolerance itself fatal: this pair moved +0.32% in two hours of unrelated merges, so a fatal 1% would red-light roughly every sixth PR and hand its author a re-bank for drift they did not cause. Affordable because the Perf jobs are leaves — nothing `needs:` them, so a red gate blocks the merge and holds no shard (the shape `ci-check-driver-sizes` uses, #7519) — and every step is `!cancelled()` with `always()` on the upload, so a finding still records and uploads the report it is complaining about. Both escalations, and their independence from the tolerance, are pinned by `scripts/perf-gate-selftest.mjs`, which runs the comparator as a subprocess; before it, nothing tested that script at all. Baseline: `.github/alloc-baseline.txt` | Where the allocation went — it is a total, so a new hot site is only visible once it moves the total, and `docs/SELFHOST-SYMBOL-INTERNING.md` is the worked example of chasing one. Peak RSS, which the script can read from a scratch cgroup but the LANE does not measure: it is not comparable across hosts (transparent_hugepage alone spreads the same allocation 12x), so it cannot be baselined against whatever runner CI hands you. One module, not the whole self-compile. And drift under the ceiling, which is a warning only — the tolerance carries the signal, not the verdict |
| `scripts/certify-census` + `scripts/ci-check-perf` (perf.yml) | That what the emitted-RC certifier cannot decide has not grown: the values it leaves unproved over `compiler/fern_main.fern` on x86-64 and over `compiler/drivers/checker_check_run.fern` on wasm32, and the outcomes of the mutants of `checker.fern` (`FERN_RC_CERTIFY=mutate`: refuted, weakened, missed). None of these fails a compile, so before this lane each could grow and nothing reported it. The counts come from a static analysis of a deterministic compile and repeat to the digit, so the unproved and missed rows are strict with no tolerance: a move in either direction fails until the PR re-banks it. The refuted and weakened rows follow the size of `checker.fern`. A move of at most 5% on them does not fail, and `rebank-main` sets them after the merge. They are strict on a pull request that changes the certifier (`rccertify.fern`, `rcccompact.fern`, `rcsigs.fern`, `scripts/certify-census`). Baseline: `.github/certify-baseline.txt` | Whether an unproved value is balanced: the lane counts them and proves nothing about each. Programs outside the compiler. A change to the subjects moves the counts as much as a change to the certifier, so read a move as a question |
| `scripts/ai-checkpoints check` (ai-checkpoints.yml, one time each week and on demand, not on a pull request) | That the real checkpoints of `std/ai` load and agree with the reference library: SmolLM2-360M and Qwen3-0.6B each give the tokens of greedy generation of `transformers` for a chat question and for a text, their scores for three prompts are within 0.001, Moonshine gives the tokens of the reference for one LibriSpeech recording, and TinyCLIP gives two scores that are within 0.005 of the reference. A file whose SHA-256 is not the one of `examples/ai/checkpoints/manifest.tsv` fails the lane. | A change between two runs: a pull request runs only the small random checkpoints (`TestAIAsk`, `TestAIFind`, `TestAILogits`, `TestAISession`, the `ai_*` suites). It runs on x86-64 Linux only. A reference value is a file in the repository, so a new version of the reference library does not move it. |
| `scripts/ai-checkpoints record` (the job `record` of ai-checkpoints.yml, on an x86-64 and an arm64 computer) | Nothing. It prints one record of `docs/AI-BENCHMARKS.md` for each model, and the summary of the job has them. It fails only when a tool fails. | A time: no record has a limit. |
| `rebank-main` (perf.yml, `scripts/rebank-main`, on main only) | Nothing. It is not a gate. After the Perf lane of main, it sets each baseline row that main moved off its pin and pushes one commit, so that a pull request does not re-bank rows of main. `perf-main.yml` runs the Perf lane for the newest main in about 15 minutes, outside the suite of main, so that the rows do not wait for a complete suite. | A row that rose more than 5%: it stays red for a person. A row that fell moves by any amount. A baseline that changed after the measurement. The driver sizes, whose tolerance is already 5%. A push that branch protection refuses is only a warning. |
| `scripts/net-bench` (net-nightly.yml) | Nothing — it RECORDS. Once a night on main, oha loads the Fern hello server (`scripts/net-bench.d/hello.fern`, a worker per core), Go's net/http hello, hyper 1's (`scripts/net-bench.d/hyperhello`, pinned by its Cargo.lock and the Rust toolchain `mise.net-nightly.toml` names), h2o's (the runner image's package, an mruby handler, with `max-connections` lifted from its default of 1,024 to the 16,384 the Fern hello sets), http.zig's and zap's (`scripts/net-bench.d/httpzhello` and `zaphello`, each pinned to a commit by its build.zig.zon and built ReleaseFast by the Zig toolchain `mise.net-nightly.toml` names; http.zig with an I/O worker and a handler thread per core, zap with a facil.io worker process per core), then the two servers whose handler fetches the Go hello twice per request — `scripts/net-bench.d/twofetch.fern`, one loop built by the self-host compiler so its handlers park (P3's exit case, `docs/NET-P3-SUSPENSION-PLAN.md` §1), and the hyper crate's `twofetch` binary — at 64 and 4,096 connections for 10 s each; then HTTP/3 (#12507): the Fern hello with `H3` set and h2o's QUIC listener (built from its main branch with quicly, answering from a file), both under h2load built with HTTP/3, one connection with 1, 32 and 256 streams in flight and 64 connections with 1 and 32, the two tools built from source by `scripts/net-bench.d/h3tools` at the pins it holds and cached on its hash. The report (throughput, p50 and p99 per server and load, each server's user and system CPU per request it handled, and the bump bytes one held connection and one suspended handler cost the loop) is appended to the commit's note under `refs/notes/perf`; `scripts/perf-history show net/fern/c64.rps` is the trend, `docs/benchmarks/net-hello-2026-09-29.md` the first hello reading and `docs/benchmarks/net-twofetch-2026-10-04.md` the first two-fetch one. Wall-clock throughput on a shared runner moves by tens of percent between runs, which is why no baseline compares it and why the instruction-count lanes above exist | A regression: nothing fails, someone has to read the trend. h2o's HTTP/3 rows at one stream per connection, and any with a p50 near 25 ms, which measure h2load waiting out h2o's delayed acknowledgement rather than h2o. The hello path's per-request instruction count, which is perf.yml's to take. Anything but the hello path: a body, a header set, keep-alive turnover, pipelining and the parser's cost on real requests are all outside a five-byte static answer |
| `scripts/net-soak` (net-nightly.yml, `net-soak-x86_64`) | That a long-running `std/serve` program holds flat memory, once a night on main, and it FAILS; it also RECORDS. Three programs under `scripts/net-soak.d`, each one loop built by `bin/fern` with `FERN_LEAKCHECK`: `static.fern` answers a five-byte body, `echo.fern` parses each request's JSON body and encodes it back, `recent.fern` keeps a bounded map of the paths it has seen under a random path per request, so its state is rewritten every request and evicted past the bound. oha holds 256 connections for a 20 s warm-up and then five minutes, the server's VmRSS is read every two seconds, and the run fails when the resident size at the end is more than 512 kB past its size after the warm-up, when a response was not a 200, or when the census the server prints on SIGTERM counts a free short of an alloc or a live byte: the census sees a leak too small to move VmRSS, VmRSS sees growth in what the census does not count. The rows (`soak/<server>.requests`, `.failed`, `.rss_warm_kb`, `.rss_end_kb`, `.rss_growth_kb`, `.allocs`, `.live_bytes`) go to the commit's note as lane `net-soak`, so `scripts/perf-history show soak/echo.rss_end_kb` is the trend (#11915) | Any PR: it runs on main after the merge, so a break is a red nightly, not a red PR. A leak the five minutes do not reach: a per-connection or per-hour cost, a path the three handlers do not take (TLS, a streamed body, a fetch from the handler). The supervisor and its workers, which the three programs do not run. arm64, whose runner the lane does not use |
| `scripts/net-interop` (net-nightly.yml, `net-interop-x86_64`) | That Fern's HTTP/1.1 client and server talk to other implementations, once a night on main, and it FAILS. The client (`scripts/net-interop.d/client.fern`) reads a 200, follows a 302, decodes a gzip body sent chunked and reuses one kept connection across two requests on a held `fetch.Sockets`, against Go's net/http (`scripts/net-bench.d/gohello`), nginx and h2o, each checked with curl to really send `/gzip` coded and chunked. The server (`scripts/net-bench.d/hello.fern`) answers curl's two requests on one connection, an upload behind `Expect: 100-continue` with `100 Continue` first, and a chunked upload whole, and h2load's 2,000 requests over 16 kept connections without one failure. A missing server or tool fails the run rather than skipping a case | Any PR: it runs on main after the merge, so a break is a red nightly, not a red PR. TLS, HTTP/2 and pipelining, which no case sends. arm64, whose runner the lane does not use. Performance, which is `scripts/net-bench`'s row above |
| `scripts/net-tcp` (`TestTCPAgainstLinux`, `test-e2e-other.yml`) | That the TCP stack of `std/tcp/conn` and the packets of `std/ip/packet` work with the TCP of Linux, over a TUN device. Linux connects to the Fern host, and the host connects to Linux. Each transfer compares its bytes. The link loses 0%, 1%, 5% and 20% of the packets in each direction | Speed, which the script prints and does not gate. IPv6, UDP and fragments, which `tests/stdlib/ip_packet_test.fern` has. A path with a long round trip |
| `scripts/net-tls-interop` (net-nightly.yml, `net-tls-interop-x86_64`) | That Fern's TLS 1.3 client and server talk to other implementations, once a night on main, and it FAILS; it also RECORDS. The client (`scripts/net-tls-interop.d/client.fern`) runs against OpenSSL's `s_server`, Go's crypto/tls (`scripts/net-tls-interop.d/gotls`), rustls' `tlsserver-mio` example at the tag the script pins and BoringSSL's `bssl server` at the commit it pins, each on a plain port and one requiring a client certificate: a GET over `std/fetch`, a `std/tls/client` session with ALPN, a session resumed from its ticket, the client certificate shown and withheld, twenty handshakes timed, and against OpenSSL and Go a 16 MiB body timed. Against OpenSSL 3.0, which does not know X25519MLKEM768, every handshake goes through HelloRetryRequest; the other three take the hybrid share directly. The server (`scripts/net-bench.d/hello.fern` with `TLS_CERT`, `TLS_KEY` and, on a second port, `TLS_CLIENT_CA`) answers Go's client (a kept connection, a resumed session, the bulk body, the client certificate shown and withheld), curl (keep-alive, `Expect: 100-continue`, the bulk download), `openssl s_client` (a ticket issued, a session resumed, the client certificate shown, and alert 116 without one), `tlsclient-mio` (a GET closed with close_notify, the client certificate shown, and CertificateRequired without one) and `bssl client` (a session resumed on its second connection, the client certificate shown, and CERTIFICATE_REQUIRED without one). The certificates are made by openssl at run time; rustls' examples and bssl are built from source into `~/.cache/fern-tls-interop`, which the job caches on the script's hash. The report (`tls/client/<server>.handshakes_per_s`, `tls/client/<server>.bulk_mbytes_per_s`, `tls/server/handshakes_per_s` and `tls/server/resumed_handshakes_per_s` from `openssl s_time`, `tls/server/go.bulk_mbytes_per_s`, `tls/server/curl.bulk_mbytes_per_s`) goes to the commit's note under `refs/notes/perf` as lane `net-tls-interop`; nothing compares it to a baseline | Any PR: it runs on main after the merge, so a break is a red nightly, not a red PR. A resumption from rustls' client, whose example makes one connection. arm64, whose runner the lane does not use. A throughput regression: the numbers are recorded, and someone has to read the trend |
| `scripts/net-tls-fuzz` (net-nightly.yml, `net-tls-fuzz-x86_64`) | That the Fern TLS 1.3 server holds up under tlsfuzzer's TLS 1.3 scripts, once a night on main, and it FAILS. tlsfuzzer at the commit the script pins, with tlslite-ng at the version `scripts/net-tls-fuzz.d/requirements.txt` pins, drives `scripts/net-tls-fuzz.d/server.fern` in four instances (a P-256 leaf, the same requiring a client certificate, an Ed25519 leaf, and one echoing what it reads) with certificates openssl makes at run time. `scripts/net-tls-fuzz.d/cases` is the set: fifteen scripts (the conversation, connection aborts, record lengths, zero content types, unencrypted alerts, compatibility CCS records, unknown and obsolete groups, ML-KEM hybrids, ECDHE curves, ECDSA and EdDSA schemes, and client CertificateVerify under ECDSA and Ed25519 keys), each with the probes it excludes and why: a probe that presupposes something the stack does not have (secp384r1, secp521r1, x448, Ed448, ML-KEM-1024, brainpool, a second server key, a server that requests rather than requires a client certificate) is excluded, and one where the stack's behaviour is the right one (dropping repeated compatibility CCS records, unexpected_message for a plaintext record, answering a request before the record after it) is expected to fail, so a probe that starts passing fails the script too | Any PR: it runs on main after the merge, so a break is a red nightly, not a red PR. The 38 scripts whose handshakes offer only RSA signature schemes, since std/tls has no RSA identity to sign with, and the two certificate-compression scripts (RFC 8879); the cases file lists them. The client side, which tlsfuzzer does not drive. arm64, whose runner the lane does not use |
| `scripts/net-autobahn` (net-nightly.yml, `net-autobahn-x86_64`) | That the Fern WebSocket server (`std/http/websocket` under std/serve) passes the whole Autobahn test suite, once a night on main, and it FAILS: framing, fragmentation, pings, reserved bits, opcodes, close handshakes, UTF-8 (fail-fast, the suite's NON-STRICT verdict counts as a pass), and auto-fragmentation (sections 1-8 and 10), large and finely fragmented messages (9), and permessage-deflate under every offer the suite makes (12 and 13, the only sections whose client offers it), against `scripts/net-autobahn.d/server.fern`, an echo with compression on. The suite runs from its Docker image, pinned by digest in the script, on the host's network, each group of sections in a client process of its own, since the PyPy client keeps every zlib object's native memory until it exits; a missing docker fails the run. Any case whose behaviour the report calls anything but OK, INFORMATIONAL or NON-STRICT, or whose close handling it calls anything but OK or INFORMATIONAL, fails the script, which prints the summary and leaves the suite's reports under `FERN_AUTOBAHN_OUT` | Any PR: it runs on main after the merge, so a break is a red nightly, not a red PR. The client side of the protocol, which std/http/websocket does not have. Context takeover on the server's side and a downward-negotiated client window, which the server declines by the mode it negotiates. arm64, whose runner the lane does not use |
| `examples/load` at a fixed rate (`internal/testing/e2e/load_example_test.go`, `TestLoadExampleX86_64`, `TestLoadExampleInterp`) | That the load generator works end to end with `-q`: built by the self-host compiler for x86-64 (and run under `-interp`), it sends on the timetable of `-q` over kept connections to a `std/serve` hello. Every response is a 200, the count is not more than the timetable gives and not less than half of it, and the percentiles of the JSON summary are in order. The interpreter leg also pins that a started connect (`net.connect_start`) gives a non-blocking socket there as it does natively: with a blocking one the tool reads past the first response and sends nothing more | Latency numbers: two seconds at 200 requests per second on a loopback hello says nothing about a server's performance. The correction for coordinated omission is not tested here: `TestSelfHostExampleLoadHTTP` (`internal/testing/e2ecompiler/self_host_example_load_test.go`) tests it, and runs the tool on x86-64 and arm64 against a Go server. Darwin, where the tool builds but no gate runs it |
| `tools/jnibind` (`internal/testing/e2e/jnibind_test.go`, `TestJnibindX86_64`, `TestJnibindInterp`) | That the tool that writes typed JNI bindings works end to end: built by the self-host compiler for x86-64 (and run under `-interp`), it reads the classes of `tools/jnibind/testdata/sample.jar` with `std/zip` and `std/classfile`, and it writes exactly `tests/stdlib/jni_bind_sample.fern`. It also gives exit 1 for a bad request and exit 2 for bad usage. | Nothing about a call: `tests/android/jnibind` in the Android lane calls the wrappers on an emulator, and that lane also writes its `bindings.fern` again from the `android.jar` of the SDK. The stdlib test `jni_bind` proves only that the checker accepts each wrapper. |
| `TestSelfHostServeAllocsPerRequestH2` (`internal/testing/e2ecompiler/self_host_serve_allocs_test.go`) | That the serve loop's allocations per hello request over one prior-knowledge HTTP/2 connection stay under the ceiling the test pins (21; the mean reads 20.0 over 100,000 requests through the self-host x86-64 build, down from 99.0 to 100.0 on the first readings, 72 before the loop closed an incomplete preface at EOF, 60 before the planner re-read a stream where its connection dies, 55 before the HPACK, frame, request-target and serve-loop copies `docs/NET-P6-HTTP2-PLAN.md` slice 4 lists went, 41 before the header block was read one field at a time, the response written in one buffer and the request's HEADERS frame read without its record, and 21 before the block was read where it lies in the inbox), the count's variation between requests and between runs being why it is a ceiling on the mean where the HTTP/1.1 gate pins an exact zero; a mean eight or more under the ceiling fails too, to lower it (the mean moves with how the client's frames coalesce into reads, and so with the machine: the CI runner reads about three under this one) | A regression inside the ceiling; arm64 and wasm, which the HTTP/1.1 gate covers and this one does not yet; bytes rather than blocks, which the held-connection and per-stream budgets measure |
| `TestSelfHostServeAllocsPerRequestTLS` (`internal/testing/e2ecompiler/self_host_serve_allocs_test.go`) | That the serve loop and the TLS 1.3 record layer together allocate per hello request on one keep-alive TLS connection (`Config.with_tls`) no more than the ceiling the test pins (`ServeAllocsTLSCeiling`), the same ratchet shape as the HTTP/2 row: a Go `crypto/tls` client trusting a self-signed test leaf makes 100,000 HTTP/1.1 GETs on one TLS 1.3 connection to a `with_tls(...)` hello built by the self-host x86-64 compiler and reads `__heap_alloc_count()` before and after, the connection's handshake sitting in the bracketing's intercept so the mean is what one record pair (a request record opened in, a response record sealed out) costs; a mean `serveAllocsH2Drift` or more under it fails, to lower it. The first reading was 56.0 (`docs/benchmarks/net-h2-tls-2026-10-18.md`), the per-site attribution there | A regression inside the ceiling; the result records of three or more fields and the byte buffers each record pair still allocates (#13170), which are most of the count; arm64 and wasm; the handshake's own cost, which the intercept drops; bytes rather than blocks |
| `TestSelfHostServeAllocsPerRequestH3` (`internal/testing/e2ecompiler/self_host_serve_allocs_test.go`) | That the serve loop's allocations per hello request over one HTTP/3 connection stay under the ceiling the test pins (`ServeAllocsH3Ceiling`), the same ratchet shape as the HTTP/2 row: a `std/http/h3q` client built by the self-host compiler sends 100,000 GETs one at a time to a `with_tls(...).with_h3()` server built the same way, both x86-64, and reads the server's `__heap_alloc_count()` before and after; a mean eight or more under the ceiling fails too, to lower it. `TestSelfHostServeAllocsPerRequestH3Mux` is the same with 64 requests in flight (`ServeAllocsH3MuxCeiling`), and fails when the client held fewer than 48 at once. The readings (192.92 on 2026-10-24, 69.88 a request and 35.65 multiplexed on 2026-10-25), each change between them and the sites behind what remains are in `docs/benchmarks/net-h3-2026-10-16.md` | A regression inside the ceiling; arm64 and wasm; the client's own allocations, which the same client could count but nothing pins; bytes rather than blocks |
| HTTP/2 serving (`internal/testing/e2e/serve_h2_test.go`, `TestServeH2Interp`, `TestServeH2X86_64`) | That `std/serve` under `Config.with_h2()` serves HTTP/2 end to end, through the interpreter and the self-host x86-64 build: curl with `--http2-prior-knowledge` makes two GETs on one h2c connection and a POST echoed back, each answered over HTTP/2, and Go's net/http client negotiates `h2` by ALPN under TLS, runs eight requests at once on the one connection and uploads 50 KB echoed back with its content-length, and parks four handlers on an upstream over one connection, has a fifth request on it answered meanwhile, and reads the four answers back once the upstream releases them; streams a request body in three parts over one stream under `stream_bodies` and reads each part echoed back before sending the next, the response ending with a trailer; and `run_with`'s stateful loop answers three h2c requests on one connection with the count it threads; and six handlers each fetching an HTTP/2 upstream (Go's, standing for a global address through a CONNECT tunnel) hold their requests on ONE upstream connection, each on a stream of its own (`fetch.Shared`, the loop driving the connection and waking each handler as its stream is answered), every one answered once the upstream releases, and a request after them riding the same connection; and a strict prefix of the connection preface followed by EOF closes the connection under both loops (the client reads EOF within its deadline) and the request after it is answered. The connection's own behaviour (streams, windows, the attack classes) is `tests/stdlib/http_h2_test.fern`'s, through the interpreter and the self-host compiler | arm64 and wasm serving, and gRPC interop, a later slice's nightly lane. Conformance is `scripts/net-h2spec`'s row below |
| HTTP/3 serving (`internal/testing/e2e/serve_h3_test.go`, `TestServeH3Interp`, `TestServeH3X86_64`) | That `std/serve` under `with_tls(...).with_h3()` serves HTTP/3 on a UDP socket beside its listener, through the interpreter and the self-host x86-64 build, and names it in Alt-Svc on TCP. A client built on `std/http/h3q` sends ten requests at once on one connection: one answered at once, a 300 KB upload, one whose handler parks, a chunked body with trailers, an 800 KB chunked body (past the 256 KB a producer may leave unacknowledged, so producers resume on acknowledgements), and HEAD requests for whole and chunked bodies, with no body sent or chunk producer started, plus 204/304 responses whose chunk producers must not run. Go's net/http checks the Alt-Svc header. Only the positive interpreter fixture gives its pure TLS crypto a 60 s receive budget; the native fixture and receive-deadline/slow-client gates retain the defaults | File bodies have their own row below. Loss on a real path: loopback drops nothing. Another HTTP/3 client: `scripts/net-quic-interop` runs aioquic against `std/http/h3q` nightly, not against `std/serve` |
| `std/fetch` over HTTP/3 (`tests/stdlib/sim_fetch_h3_test.fern` through `internal/testing/e2e/sim_fetch_h3_test.go` on the interpreter, x86-64, arm64 and wasm, and the self-host stdlib suite; `internal/testing/e2e/fetch_h3_test.go`, `TestFetchH3X86_64`, `TestFetchH3Interp`) | That the client reads an Alt-Svc field value (`fetch.alt_svc`: the first `h3` alternative on the origin's own host, its `ma`, `clear`), ages it in the pool, and sends the next request to that origin over QUIC: on the simulated network, against an HTTP/3 endpoint `sim_fetch.serve_h3` hosts in memory, a GET, a 70 KB POST answered with trailers, two GETs on one kept QUIC connection, a GET under one lost datagram in five, an origin whose first address has no server, where the handshake moves on to the next address and the next connection starts there, and an alternative that never answers, which is forgotten while the request goes on over TCP; and against `std/serve` with HTTP/3 on, the first request over TCP reading the Alt-Svc field the server sends, the second and a 100 KB POST over QUIC, an HTTP/3 connection left in the pool | HTTP/3 through a proxy, or from an `http` origin: neither is offered. A loop-driven (`fetch.Shared`) QUIC connection: a handler's HTTP/3 request drives its own connection. Migration and a second alternative host. 0-RTT, which the QUIC session resumption row covers. arm64 and wasm for the served origin, which only the simulated suite reaches |
| HTTP/3 file bodies (`internal/testing/e2e/serve_h3_file_test.go`, `TestServeH3FileInterp`, `TestServeH3FileX86_64`, `TestServeH3FileArm64`) | Whole binary files and multipart ranges with seams, SHA-256 over every returned byte, HEAD lengths with no body, missing files (404), invalid ranges (500), ranges past EOF (404), empty files, 204/304 without DATA, and response trailers on ten concurrent streams. The x86-64 file is 786,555 bytes, exceeding three times the unchanged 256 KiB unacknowledged producer cap. The loop reuses the HTTP/2 file producer's 64 KiB reads and file-identity checks instead of materializing the file. Native fixtures keep the default receive deadline; only the positive interpreted-TLS fixture has the existing bounded 60 s budget | Native ARM64 performance when QEMU is the runner; WASI and Darwin file serving; allocation or peak-memory measurements; mutation during transfer and a slow/disconnecting file recipient on this transport. File-identity checks are shared with the existing file producer, not independently proved by this matrix |
| HTTP/3 socket sharing (`TestServeH3SocketX86_64`, `internal/testing/e2e/serve_h3_socket_test.go`) and admission (`TestServeH3PeerLimitX86_64`, `serve_h3_peer_limit_test.go`) | Actual HTTP/3 requests over IPv4 and IPv6, two requests staying on one worker per QUIC connection, and independent connections reaching both supervised workers over the inherited TCP listener's UDP port. A per-IP limit of one rejects a second connection from the same IP on another port; a limit of two, a disabled limit, and a different source IP all admit it | Native ARM and Darwin serving, WASI serving, and a combined TCP-plus-QUIC per-IP budget. Socket backend semantics are pinned separately by the UDP socket control and IPv6 gates |
| Batched UDP sends (`TestSelfHostUDPSendmmsg`, `internal/testing/e2ecompiler/self_host_udp_sendmmsg_test.go`; `TestNetSendManyX86_64`, `internal/testing/e2e/net_send_many_test.go`) | That `udp_sendmmsg` delivers every message to its address, over IPv4 and IPv6, through the x86-64 and arm64 bodies and the Go interpreter: a plain datagram, a message with a segment size that arrives as four datagrams, an empty datagram, a message on a connected socket with no address, an empty call, and a byte count past the data refused with `-EINVAL`. Each message carries its TOS byte, on the segmented train and on the connected socket, and the receiver reads it back. And that `net.send_many` groups a flight as documented: 70 datagrams of 1,200 bytes and a 300-byte tail take two messages, the sizes 10, 20, 20, 5, 5 take three, and the receiver sees every datagram whole and in order | The system call count itself, which nothing but strace sees. Darwin and WASI, where the builtin is E066 and `send_many` sends each datagram on its own. A socket buffer that fills mid-batch, which returns the messages taken |
| Batched UDP receives (`TestSelfHostUDPRecvmmsg`, `internal/testing/e2ecompiler/self_host_udp_recvmmsg_test.go`; `TestNetInboxX86_64`, `internal/testing/e2e/net_inbox_test.go`) | That `udp_recvmmsg` brings every datagram a peer sent, over IPv4 and IPv6, through the x86-64 and arm64 bodies and the Go interpreter, with each message's sender, byte count, `UDP_GRO` segment size and TOS byte: a plain datagram, a `UDP_SEGMENT` train of four datagrams that arrives as one message of segment size 100 once socket op 10 turned `UDP_GRO` on, an empty datagram, and a closing datagram, each marked TOS 2 and read through socket op 11 or 12; an empty slot list answers 0 and a buffer too small for one slot answers `-EINVAL`. And that `net.Inbox` walks a coalesced message into its datagrams and reports a lone datagram with segment size 0 | The system call count itself, which nothing but strace sees. Darwin and WASI, where the builtin is E066 and an inbox brings one message per call. A datagram longer than a slot, which the kernel truncates |
| Pseudo-terminals (`TestSelfHostStdPty`, `internal/testing/e2ecompiler/self_host_std_pty_test.go`; `TestX86_64Pty`, `internal/testing/e2e/pty_test.go`) | That `std/pty` runs a real program on a pseudo-terminal on x86-64 and arm64 Linux, with a balanced leak census. The child sees a terminal, the terminal echoes a line, the child reads the size the parent set, a resize gives `SIGWINCH`, the interrupt key gives `SIGINT`, and the exit status and the signal are correct. The e2e tests open the pair through `pty_open` and `proc_new_session` on both targets and in the Go interpreter, and check the E066 refusal on WASI and on the freestanding targets | The Darwin kernels, which only the macOS lane runs (`TestArm64DarwinPty`). An Android device: the Android targets only build the program. qemu-aarch64 runs the shell of the host, so the arm64 child is an x86-64 program |
| QUIC ECN (`tests/stdlib/quic_conn_test.fern`, `tests/stdlib/quic_recovery_test.fern`; `TestServeH3EcnX86_64`, `internal/testing/e2e/serve_h3_ecn_test.go`) | That a connection configured `with_ecn` marks its packets ECT(0), counts the marks of the packets it receives, and reports them in ACK_ECN frames. Over a path that carries the marks both ends keep marking through the handshake. Over a path that clears them both ends stop, because the peer's ACKs acknowledge marked packets without counts. Over a path that turns ECT(0) into ECN-CE, validation holds and the window shrinks. Recovery halves the window on a rising ECN-CE count once per recovery period, and not on an ACK with the same count. And that `std/serve` marks its HTTP/3 packets ECT(0) on a real socket: a client that reads the TOS byte of each datagram keeps marking through 20 requests and counts ECT(0) on the server's packets | IPv6, where the mark rides `IPV6_TCLASS`, through `std/serve`. arm64 and the interpreter for the served path. A count that rises by less than the marked packets an ACK acknowledges, outside the cleared path. Validation again after a path change |
| QUIC session resumption and 0-RTT (`tests/stdlib/quic_conn_test.fern`, `resuming a session with a ticket` and `0-RTT taken and refused`; `tests/stdlib/tls_handshake_test.fern`, `early data under QUIC`; `tests/stdlib/tls_keyschedule_test.fern`) | That a server configured `with_tickets` issues a session ticket once the handshake is done, and that a client which offers it a minute later resumes: both ends report `resumed`. A server with another secret, and a ticket past its lifetime, each give a full handshake. With `with_early_data` on both ends, the ticket allows early data (`max_early` 0xffffffff), the client writes a stream before any packet moves, and the server reads it in 0-RTT while its own handshake is still open and echoes it. A server without 0-RTT drops the 0-RTT packets, and the client sends the stream again in 1-RTT. At the TLS level, the client's early write secret equals the server's early read secret when the server takes the early data, and a server without early data, a ticket that does not allow it, and another ALPN each reject it. The early traffic secret matches an independent HKDF over the RFC 8448 early secret. Over HTTP/3 (`tests/stdlib/http_h3q_test.fern`, `0-RTT takes a GET and answers a POST 425 Too Early`), a resumed client sends a GET and a POST in 0-RTT: the server gives the GET to the handler with `Early-Data: 1`, answers the POST 425, and takes a POST sent after the handshake. The same first flight replayed to a fresh server gives the handler the GET again and not the POST. Through `std/fetch` (`tests/stdlib/sim_fetch_h3_test.fern`, two cases; `TestFetchH3ZeroRttX86_64` against `std/serve`), a pool that keeps no connection keeps the ticket: the next GET goes in 0-RTT, a POST waits for the handshake, and a GET a stricter server refuses with 425 goes again after the handshake | A TCP ticket offered to a QUIC server. A replayed GET: the server takes it again, because nothing records a ticket as used. A server whose transport parameters or SETTINGS shrink between the ticket and the 0-RTT connection. h3spec's 0-RTT case |
| HTTP/3 Retry (`TestServeH3RetryX86_64`, `internal/testing/e2e/serve_h3_retry_test.go`) | That `std/serve` under `h3_retry_above: 0` validates every client's address before it keeps state. A bare Initial from a socket that never answers gets one Retry and nothing else. An Initial that carries a token the client forged gets a CONNECTION_CLOSE with INVALID_TOKEN, which the client reports as a remote close. A client that echoes the token is served and reports `retried`. The token's own rules are `tests/stdlib/quic_conn_test.fern`'s: it is bound to the address, the Retry's connection ID and the issue time, and refused when tampered, shortened, from another address, for another ID, under another key, or older than ten seconds. That file also drives a handshake through a Retry in memory, and a client that ignores a Retry naming its own connection ID | The threshold itself: nothing opens 32 half-open connections to see the 33rd retried. Tokens across workers, which share one key but are not tested apart. NEW_TOKEN, which the server never sends |
| HTTP/3 rebinding (`TestServeH3RebindX86_64`, `internal/testing/e2e/serve_h3_rebind_test.go`) | That `std/serve` follows a client whose address changes mid-connection: the client's first GET goes from one UDP socket, its second from another socket on a new port, and both are answered on the socket that asked, the second on a connection ID the server issued after the handshake, so the server validated the new path and rotated the client's ID. The connection's own rules (IDs issued to the limit, RETIRE and NEW_CONNECTION_ID checks, the path probe, its budget and its timeout, a client ignoring an unknown server address) are `tests/stdlib/quic_conn_test.fern`'s, in memory | A migration across workers: the second socket reaches the same worker over loopback. Loss on the probed path. A client that migrates on purpose: `std/fetch` keeps one socket per connection |
| `scripts/net-grpc-interop` (net-nightly.yml, `net-grpc-interop-x86_64`) | That a gRPC server on `std/serve` interoperates with grpc-go, once a night on main, and it FAILS; it also RECORDS. grpc-go's interop client, built at the release the script pins into `~/.cache/fern-grpc-interop`, runs `empty_unary`, `large_unary`, `client_streaming`, `server_streaming`, `ping_pong`, `timeout_on_sleeping_server`, `status_code_and_message`, `special_status_message`, `custom_metadata`, `unimplemented_method` and `unimplemented_service` over TLS (a certificate made by openssl at run time) against `scripts/net-grpc-interop.d/server.fern`, grpc.testing.TestService on `std/serve` with `with_h2()` and `stream_bodies`, its messages read and written with `std/protobuf` and framed with `std/http/grpc`. One failed case fails the run; `grpc/<case>`, `grpc/passed` and `grpc/failed` go to the commit's note under `refs/notes/perf` as lane `net-grpc-interop` (#9860) | Any PR: it runs on main after the merge, so a break is a red nightly, not a red PR. Compression, which no case here uses and the server refuses; the cases that need a client-side proxy or Google credentials. The Fern client, which has no HTTP/2 yet. arm64, whose runner the lane does not use |
| `scripts/net-httplint` (net-nightly.yml, `net-httplint-x86_64`) | That the responses `std/http` and its middleware produce pass httplint's checks (REDbot's checks as a library, 326 of them over status semantics, framing, caching and the header fields it knows), once a night on main, and it FAILS; it also RECORDS. `scripts/net-httplint.d/server.fern`, a `std/http/router` program built by `bin/fern`, answers fourteen fetches by curl: a text and a JSON route, HEAD, a 405 with its `Allow`, a 302, a problem+json 404, the router's own 404, an upload echoed, an essay with and without `Accept-Encoding: gzip` through `std/http/compress`, a static file through `std/http/static`, the same with `If-None-Match` (a 304), a byte range (a 206) and a response with `Cache-Control`. httplint is pinned by `scripts/net-httplint.d/requirements.txt` in a venv the job caches on the pins' hash. A note it rates BAD fails the run; every note is in the log, and `httplint/<case>.bad` and `.warn` go to the commit's note as lane `net-httplint` (#9859) | Any PR: it runs on main after the merge, so a break is a red nightly, not a red PR. Request checking, which httplint also does and the script does not drive. A shape the fourteen fetches do not take: streamed and chunked bodies, cookies, SSE, WebSocket. The WARN notes: the heuristic-freshness warning on every 200 without `Cache-Control` is a response's to answer, not the loop's, and the count is recorded rather than failed. arm64, whose runner the lane does not use |
| `scripts/net-quic-interop` (net-nightly.yml, `net-quic-interop-x86_64`) | That `std/quic/conn` and `std/quic/streams` interoperate with aioquic, an independent implementation, each way, once a night on main, and it FAILS. The client of `scripts/net-quic-interop.d/client.fern` handshakes with aioquic's server plainly, through a Retry, and on ChaCha20-Poly1305 alone; aioquic's client handshakes with the server of `scripts/net-quic-interop.d/server.fern` plainly and on ChaCha20-Poly1305 alone, and has a PING acknowledged. In each case the client sends 300 KB on a stream, more than any starting window, and the server echoes it as it arrives, so both sides' flow control opens windows many times; the client checks the bytes and the stream's end. Each side must report the other's application close. Then HTTP/3 each way against aioquic's own (`aioquic.h3`): the client of `h3_client.fern` and aioquic's client each send a GET and a 300 KB POST on one connection to the other's server, which answers each with a body naming the request and a trailer the client checks; aioquic's client moves to a connection ID the Fern server issued between its two requests, plainly and again against the Fern server in retry mode, where it answers the server's Retry with its token. Then `std/fetch` (`fetch_h3.fern`) against aioquic's HTTP/3 server and against h2o's, which runs quicly, built by `scripts/net-bench.d/h3tools`: the pool told the origin offers HTTP/3 on the port, two GETs ride one QUIC connection the pool keeps, the POST dials a connection of its own, as a POST does over TCP, and a last GET dials a new connection once the pool closes its kept ones. Against h2o the POST of 300 KB gets 405 from its file handler, and h2o's access log shows that the last GET resumed the session with a ticket and that its connection carried 0-RTT. Then ngtcp2's example client (`ngtcp2-client`, built by h3tools) against `std/serve` with HTTP/3 on: a GET keeps the session ticket, and on resumed connections a GET in 0-RTT is answered with no 1-RTT copy, a POST in 0-RTT gets 425, and a POST after the handshake is answered. Certificates are P-256, made by openssl for the run. aioquic is pinned by `scripts/net-quic-interop.d/requirements.txt` in a venv the job caches on the pins' hash | Any PR: it runs on main after the merge. HTTP/3 through `std/serve`, which does not serve it yet. Loss, reordering and migration on a real path: loopback drops nothing, so recovery and migration are gated by `tests/stdlib/quic_conn_test.fern` in memory and `TestServeH3RebindX86_64` on loopback instead. Version negotiation and key update against a peer. 0-RTT from a client other than ngtcp2, and h2o as a client of the Fern server. arm64, whose runner the lane does not use |
| `scripts/net-h2spec` (net-nightly.yml, `net-h2spec-x86_64`) | That the HTTP/2 connection `std/serve` runs under `with_h2()` passes h2spec's strict cases, once a night on main, and it FAILS; it also RECORDS. h2spec 2.6.0, pinned by its SHA-256 and cached under `~/.cache/fern-h2spec`, runs its generic cases, HPACK, the valid connection preface and RFC 9113 §4 to §8 (146 cases) over prior-knowledge h2c against `scripts/net-h2spec.d/server.fern` built by `bin/fern`. One failed case fails the run; `h2spec/passed`, `h2spec/failed` and `h2spec/skipped` go to the commit's note under `refs/notes/perf` as lane `net-h2spec` (#9860) | Any PR: it runs on main after the merge, so a break is a red nightly, not a red PR. §3.5's invalid connection preface, which h2spec expects answered with GOAWAY where a port serving HTTP/1.1 and h2c together answers it as HTTP/1.1 (under TLS the ALPN choice decides, which `tests/stdlib/http_h2_test.fern` does not reach and `TestServeH2X86_64` only touches). TLS, since h2spec's client offers no TLS 1.3. arm64, whose runner the lane does not use. Load, which is no conformance case's |
| `scripts/net-h3spec` (net-nightly.yml, `net-h3spec-x86_64`) | That the HTTP/3 connection `std/serve` runs under `with_tls(...).with_h3()` passes h3spec's cases, once a night on main, and it FAILS; it also RECORDS. h3spec 0.1.15, pinned by its SHA-256 and cached under `~/.cache/fern-h3spec`, runs its QUIC transport and TLS cases and its HTTP/3 and QPACK cases (86 cases) against `scripts/net-h3spec.d/server.fern` built by `bin/fern`, with a P-256 certificate openssl makes for the run that h3spec does not validate. One failed case fails the run; `h3spec/passed`, `h3spec/failed` and `h3spec/pending` go to the commit's note under `refs/notes/perf` as lane `net-h3spec` (#12511) | Any PR: it runs on main after the merge, so a break is a red nightly, not a red PR.  Certificate validation, since the run passes `-n`. arm64, for which h3spec publishes no binary. Load, which is no conformance case's |
| `internal/testing/sourcelint` ambient-env gate (`TestSourcelintChildEnvIsFiltered`) | That no test in that package splices the inherited environment straight into a child process. Its tests drive CI scripts whose behaviour the environment decides, so an ambient `FERN_CI_*` value would otherwise choose what the test asserts — and a vacuous test and a passing test are byte-identical in the log. The sibling of `TestNoSilentlyCIDarkEnvGates`: that one catches a test that never RUNS, this one a test that runs and cannot FAIL | Every other tree. The e2e packages inherit at ~23 sites; most set the one variable they depend on and are fine, and sorting the rest needs reading rather than a rule — #6833 |
| Fern complexity ratchet (`TestSelfHostRepoComplexityDelta`, run by `scripts/check-ratchets` in the Lint lane and the pre-push hook, measured by `compiler/lint.fern` through `drivers/lint_ratchet_run.fern`) | That a change does not make the cyclomatic complexity of the self-host compiler or the stdlib materially WORSE than its base commit: per tree, the highest score any function reaches and the TOTAL DISTANCE over the limit summed across the functions above it. One change can add 1% to the total and 5% to the highest score. No number is pinned, so two pull requests cannot pass alone and fail together. Summed distance rather than a COUNT of functions over the limit, deliberately: splitting one 472-fork function into ten 40-fork helpers takes the count 1 → 10, so a count-based gate would report the most valuable refactor available as a regression. A per-function exception is an `allow` comment on the function. See `docs/LINT.md` | Whether any of it is actually readable — complexity is a count of forks, and a 40-branch flat dispatch table scores worse than a 12-branch tangle. Every tree but those two: `examples/`, `conformance/` and the fixture corpora are unlinted, and nothing gates the Go side (`gocyclo` is not wired up). Any function the linter cannot see, which today means every `.fern.md` |
| AST traversal exhaustiveness (`internal/syntax/ast/walk_exhaustive_test.go`) | That no pass with a hand-written switch over `ast.Expr` / `ast.Stmt` has fallen behind the unions. `ast.NodeKinds` is the one list of node kinds, checked against the set derived from the ast package's own source (every Node has a `Pos` method), and every kind is driven through `Walk`, the `RewriteProgramExprs` traversal and both cloners — each of which panics on a kind it does not name. It also pins the FIELDS: every Expr-, Stmt- and *Block-typed field must be reached by `Walk` or listed in `walkSkips` with a reason, exact in both directions, and a clone must freshly allocate everything `Walk` reaches. A new node kind fails here rather than being silently ignored by one pass — the shape of #7042, #7149 and the lambda-shadow miscompile | Passes that keep their own switch and do not test against `ast.NodeKinds`: the parser's and the checker's for-in desugars each carry one. Whether a case is CORRECT — it proves the arm exists and descends, never that it does the right thing there |
| Netlify deploy (`scripts/netlify-build`) | The playground wasm bundle, stdlib reference, and docs site build | Unit tests, conformance, self-host compilation, fixpoints, and differentials. The separate smoke script is not invoked by the deploy |
| Standalone smoke script (`scripts/netlify-smoke-test`, explicit invocation only) | Only stages marked PASS in its summary: build/vet, unit packages, conformance on interp/x86-64/Wasm, and one self-host driver | ARM64, fixpoints, differentials, and any skipped stage. This is not an automated Netlify gate |
| Showcase lane (`examples/showcase/tests/ci-browser.sh`, full suite and `ci-full` PRs) | The showcase and the fractal explorer build from the checkout and run in Chromium. Every page passes a WCAG text-contrast audit in the light and the dark theme at three widths, with no horizontal overflow. The theme control keeps its choice. The multiplayer, canvas, audio, labs, and Blockyard suites pass against the live server | Rendering in other browsers. Contrast of text drawn into a canvas, and of text over an image with no background color. Production hosting: the lane serves the bundle from one local process |

**Reach for `scripts/selfhost-emit-hashes` on any mechanical refactor of the
self-host compiler.** It is the gate that fits the failure mode: whole families
of values there share one type — the per-module cache key rows are all `string[]`,
the IR ops all `ir.Op` — so a crossed wire or a dropped argument type-checks
cleanly and surfaces only as a miscompile. The fixpoint will not catch it
(self-referential, see above) and the type checker cannot. Comparing emitted
bytes over every (fixture, target) pair will — three per fixture, 1,644 of them
at the 548 fixtures of 2026-09-05. **~4 minutes per side** (measured 2026-09-05
over those 1,644 rows, with both sides running concurrently on a 4-core
container; the compiler got several times faster over 2026-09, so re-time it
rather than budgeting an hour for a before/after pair).

**What it does NOT catch: a change that is byte-identical on the corpus and
expensive on the compiler.** The fixtures are small programs; the compiler is
not, so a change whose cost scales with a pattern only the self-host carries
passes this gate clean. `perf(#6911)` (`a94c97ae5`)
added **1.11 MB, +10.3%,** to `irlower_run.fern` while leaving `ackermann`,
`map_string_key` and a bare `main` byte-for-byte unchanged — this gate would
call it PURE. It is a MISCOMPILE gate, not a cost gate: green here means the
output is the same, never that the change was free. For anything touching
a hot path in the self-host, link a driver before and after and
compare sizes as well (#7519). Link the SMALLEST driver that imports the module
you changed — `checker_modload_run` for `checker.fern`, `ssa_run` for the front
end — because a driver that does not link
it reports your change as 0 bytes, and `fern.fern` divides it by 36 MB.
`.github/selfhost-driver-sizes.txt` lists what each driver does and does not
see; CI's `driver-sizes` job now fails on 5% drift rather than warning.

**Any change to `compiler/*.fern` must run
`TestSelfHostFeatureCensus`, whatever the change is about.** Every other gate
here is chosen by what the code TOUCHES; the census triggers on what the code is
WRITTEN IN. It pins how much of Fern the self-host uses — generic
functions, `Map` spellings, `for..in` loops — so introducing a
construct moves a count UP and removing one moves it DOWN, and a refactor does
both at once. The SH-022 walker migration moved it three times in one session:
+4 nested fns and −1 `for..in` from one slice, +3 and −4 from the next, +2 from
a bug fix. Each looked unrelated to the census right up to the moment CI failed
on it. It runs in under a second — there is no reason to select around it.

**A field added to a struct the embedded fixtures name must run
`TestSelfHostFixtureSourcesCheck`.** It triggers on the same kind of thing the
census does -- not on what the change is about, but on what it is written
against. The fixtures build `ssasem.Func` and friends field by field rather than
spreading a constructor, precisely so they can make graphs no source program
produces, and Fern requires every field of a literal. Adding the gate's 9 s to a
self-host struct change buys back the CI round that finding it the other way
costs.

**A new `conformance/cases/` fixture must run
`TestConformanceCensusHasARowPerFixture`.** Same shape again: it triggers on
adding a fixture, not on what the fixture is about. Every runnable fixture
needs a pinned verdict in `internal/testing/e2e/testdata/conformance-leak-census.txt`,
and a fixture with no row fails the census gate above for being unpinned
rather than for leaking — so a clean fixture that tests something unrelated to
rc still turns CI red. Regenerate with `FERN_LEAK_CENSUS_DUMP=1 go test
./internal/testing/e2e/ -run TestConformanceLeakCensusX86_64`, which prints the rows
instead of comparing, and check the diff adds only your fixture: a row that
moved is a leak that changed and wants its own look. The `sourcelint` guard is
the cheap half at 0.01 s against the census gate's 90 s, and it is the one to
put in a targeted set.

**Delete `bin/fern-oracle` before building the after side.** `make selfhost-cli` is
timestamp-driven and will happily reuse a `bin/fern-oracle` built from an older commit,
while a fresh baseline worktree always builds a current one — so once `main` has
moved under you, the two sides of the gate are built by TWO DIFFERENT Go
compilers and the diff reports the intervening commits as your impurity. It
looks like a real finding: 473 of 1491 rows, spread evenly across all three
targets. The tell is scope — a change confined to one backend cannot move the
other two — and the check is one fixture re-emitted after `rm bin/fern-oracle
bin/fern-selfhost && make selfhost-cli`. Do not compare the two `bin/fern-oracle`
binaries to test this: Go embeds build paths, so a worktree copy differs from an
identical-source repo copy anyway.

**The sweep sees every emitter there is.** The native ISAs have one, the
register path. Every corpus program that uses a kernel or an OS-floor op
reaches the arm of that op (`emit_flat_op`), so a change to an arm moves the
sweep like any other codegen change.

## What nothing gates

Worth knowing so you do not assume coverage you do not have:

- **Any arm of a runtime helper family that no corpus program reaches.** A
  gate that runs a program and checks what it does only covers the arms that
  program takes, so it is not a gate on the family — it is a gate on the
  sample. #8843 is the worked example: nine payloadless result-box arms on
  wasm each left their box's payload words holding recycled bytes, and the
  branchless enum drop released them without testing the tag. The behavioural
  gate reaches `env`, so `env`'s arm was caught. Nothing in the corpus reaches
  `Writer.write`'s success arm, so that one merged (#8850) and needed a second
  PR (#8859). The Go x86-64 and arm64 backends got a STRUCTURAL gate in the
  first PR precisely
  because their version of the corruption is silent — the reasoning was right
  and was applied to two backends out of three, on the grounds that wasm traps.
  A trap is only a gate for the arms something actually executes.

  What closes a family is a test that walks the emitters and asserts the
  property per arm, plus an explicit absent-list so a new helper cannot join
  the exemption by saying nothing, as the deleted Go backends'
  `payloadless_result_box_test.go` did. Prefer that shape whenever "every
  member of this family must do X" is the actual claim.

- **Which source lines any suite actually reaches.** Nothing asserts this, and
  nothing ever will — but as of #5548 it is now MEASURABLE rather than
  guessed: `fern -cover` instruments every executable line and every
  conditional the source wrote, the binary dumps the whole table at exit, and
  `fern -cover-report` folds it into per-file line AND branch totals, the
  uncovered lists, or lcov. Branch coverage is the half that catches a suite
  running a line without ever taking one of its edges. Reach for it before arguing from a
  suite's name about what it proves. It is also what the two
  coverage-guided loops steer by, because Go's instrumentation cannot see into
  a Fern binary. The nightly self-host fuzzer observes the paths that a
  generated program reaches in the compiler. The reader loop observes the
  paths that a hostile input reaches in the stdlib and in the compiler's
  fuzz drivers. It runs in `fuzz-diff.yml` and in the nightly reader rows. x86-64 Linux and arm64 Linux; `docs/COVERAGE.md`.

- **Anything outside the FIXED corpus bounds, on a pull request.** Every
  fernsmith sweep that runs per-PR is a fixed prefix — 512 self-host exit-byte
  seeds per target, 1024 printable — and both per-PR coverage-guided lanes get
  60 seconds from a COLD corpus (the fernsmith targets have nothing under
  `testdata/fuzz/`, so each run rediscovers the same shallow inputs and
  discards what it learned).
  `nightly-fuzz.yml` is what moves past that: a fresh deterministic seed
  window per run (`DIFF_ORACLE_SEED_BASE`, derived from the run number — no
  committed cursor, and any past window is recomputable) plus long
  coverage-guided runs against a cached, compounding corpus.

  Its two halves are not equal. The seed window is cheap breadth and nothing
  more: `GenMain` draws from a fixed distribution, so a high seed is just
  another sample of the same shape space, and seed → program is only stable
  for one generator revision — a window that came back green proves nothing
  after the next edit to a production table. The coverage-guided half is where
  the yield is, and its minimised failing input is the only durable output of
  either half. **A nightly failure is not resolved by noting the seed** —
  commit the minimised entry under the target's `testdata/fuzz/`, which is
  what keeps the case covered once the generator moves.

- **The float TRANSCENDENTALS** — `pow`, `log`, `exp`, `sin` and `cos`. The
  exactly-specified half of the float math surface is gated by
  `TestNumericProperty_FloatMathExact` (`sqrt` / `floor` / `ceil` / `trunc` /
  `round` / `abs` over a stress grid on all three backends) and `genFloatMath`
  in the random sweep. The transcendentals stay outside the equality sweep —
  they are approximations by construction (#5541) — but they now have their
  ULP-shaped gate: `internal/testing/e2e/f64_ulp_test.go` measures the one
  `std/f64` kernel on every lane (interp, x86-64, arm64, wasm, self-host
  x86-64) against a 1400-bit reference, at 2 ulp (1 for sin, cos, log and
  pow), over a corpus spanning the full finite range, plus a 1158-argument
  magnitude sweep over the Payne-Hanek reduction path (#7878) with an
  oracle-free `|sin| <= 1` invariant, and pow at 0 ulp on every integral power
  that is exactly a double (`TestF64PowExactIntegralPowers`). Two
  standing cautions: Go's `math.Sin`/`math.Cos` are NOT a usable oracle (their
  reduction error is unbounded in ulp terms near a zero), and
  `TestF64TranscendentalLanesAgree` compares the lanes' raw bits.

- **The ORDER of the self-host checker's diagnostics, and how many times it
  reports the same code.** Every gate over checker output reduces to a set
  before comparing: the codes differential
  (`self_host_checker_codes_test.go`) takes "the sorted, de-duplicated set of
  diagnostic codes", the hint-text differential groups into "code → sorted
  unique messages", and the driver test asserts only that a `wantDiag`
  substring APPEARS on stderr. So a change that reorders diagnostics, or
  reports one twice, is invisible to all three while being plainly visible to
  a user.

  The code SEQUENCE gate (row above) closes this for the programs it lists, and
  nothing else does — so the residual gap is everything outside its rows.

  Two diagnostics with the SAME code swapping places used to be outside it too:
  the sequence is unchanged and only the messages move, which no other gate
  compares. A row now opts into `withMsg`, comparing `CODE(message)` per
  diagnostic, which is the only way to gate order in a pass that emits one code
  — E053 is the whole of `fip`/`fbip` allocation-freedom, so its rows carry
  messages. Reach for it whenever a collector's codes do not discriminate its
  diagnostics; the alternative, arranging two DIFFERENT codes in the two slots,
  works (the struct-literal row pins an E062 in the base and an E060 in a field)
  but only where the program can be bent into producing them.

  This bites the SH-022 walker migration specifically. Folding a diagnostic
  collector onto `astwalk` replaces its traversal with the shared one, and the
  two need not visit siblings in the same order; pruning it wrongly duplicates
  a report rather than losing one. `e049_expr_lambdas` (#7359) hands each
  lambda body to `e049_check_assigns` and must therefore PRUNE at
  `ExprLambda` — with the plain fold it would report every nested lambda once
  per enclosing one, and every set-based gate would still be green. So:
  **extend the sequence gate to a collector's codes and capture from the
  UNMODIFIED code before converting it.** Captured after the fact, the rows
  pin whatever the conversion did.

- **A checker driver that DIED, versus one that found nothing — now
  distinguished, by `checkerDriverFault`** (`internal/testing/e2ecompiler`). The checker
  differentials turn the driver's stdout into a code SET, and empty is a
  legitimate answer there meaning "no diagnostics". So a driver that bailed
  (`checker_modload_run.fern` returns 2 and 3 on its own failure paths) or died
  on a signal read as a *clean check*, and the differential reported a code
  disagreement naming the checker — pointing at the wrong subsystem entirely.
  The runner now fails on any exit status other than 0 or 1 and surfaces the
  driver's stderr. Only the code-set call sites need it; a site that asserts the
  exit code itself already had the signal.

- **Allocation ASYMPTOTICS — now gated, by `TestX86_64AllocScaling`**
  (`internal/testing/e2e/alloc_scaling_test.go`). The volume gate below holds
  each shape to a recorded per-churn figure, which says nothing about how the
  shape scales. This gate asks the other question: does a shape still
  allocate in the complexity class it is supposed to?

  It measures `__heap_bump_bytes()` for one churn at `n` and at `2n` in
  separate cold processes and bounds the RATIO, not the bytes. A recorded
  byte budget rots — every legitimate change to a header size, a growth
  schedule or the SSO threshold moves every number at once, so budgets get
  re-recorded in bulk without being read and a real regression rides in with
  the batch. Constant factors cancel out of a ratio entirely. Measured on the
  current corpus: linear shapes sit at **2.00–2.06x** per doubling and the
  quadratic calibration case at **3.78x**, so the 2.20x bound has no tuning
  problem.

  The corpus carries a deliberate `wantQuadratic` **calibration case** (naive
  `s = s + x` left-fold) asserted to stay ABOVE the bound. If it ever drops
  below, either `+` grew a builder representation or the gate stopped
  discriminating — and in the second case every other row would be passing
  vacuously, which is the failure mode a green suite cannot otherwise report.
  Both failure directions are mutation-checked.

  This is the gate for the asymptotic class of bug that leaves answers
  correct: the naive substring search that went quadratic on repetitive input
  (2.655s → 0.014s) and the merge sort that copied the whole array every pass
  were both invisible to every correctness suite. ~1 s for the whole corpus.

  It is **x86-64 only**, and that is a real blind spot rather than a
  detail: a backend that allocates differently from the others cannot
  fail it. `docs/ALLOCATION-OBSERVABLE.md` states the same observable as
  a cross-backend conformance contract (`AL-01` / `AL-02` in
  `spec/semantics.md`), and the first run of its cases found the wasm
  backend never reclaiming a short-lived string — 32 fresh bytes per
  loop iteration, unbounded, where x86-64 and arm64 are flat (#6423).

- **Allocation COUNT — gated by `TestSelfHostAllocCountMatrixX86_64`**
  (`internal/testing/e2ecompiler/testdata/selfhost-alloc-count-matrix.txt`). The leak
  matrix measures a clean/leak verdict and cannot see a program spending more
  BLOCKS than its values need, which is how #7351 — every self-host heap string
  costing a box block and a data block — survived every reclaim fix in flight.
  This gate compiles one corpus under `FERN_LEAKCHECK=1` and pins blocks per
  round, with the interpreter's exit code as the wrong-answer oracle. Counts,
  not bytes, on purpose: one block per array, one per struct box, one per heap
  string is a property of the value graph, so it survives the header and
  capacity changes that make a byte budget rot. `TestX86_64AllocScaling` bounds
  a ratio inside one compiler and is blind to a constant factor; this pins the
  factor.

- **Allocation volume — gated by `TestSelfHostAllocDifferentialX86_64`.**
  Nothing used to measure how much a compiler allocates, which is how the two
  compilers developed *opposite* cliffs undetected: this entry recorded
  `.with` through a borrowed param at 4688 MB native / 0 MB self-host and
  `.append` through a call at 4 MB native / 7006 MB self-host. Re-measured
  2026-08-04 by the gate itself: `.with` was 31 KB native / 1 KB self-host at
  n=80, and `.append` through a call 3 KB native / 0 KB self-host at n=400 —
  the **opposite** of the figure above, i.e. the self-host side of that one
  was fixed at some point and nobody noticed, which is the argument for the
  gate rather than against it. Since 2026-09-29 the gate has one compiler to
  measure and holds it to its own recorded figures (each case carries the
  per-churn KB and whether the shape crosses the cliff, measured by the gate
  when the row was written); a row that leaks records the leak, and fails
  once the leak grows past the row's ratio or shrinks below half of its
  figure (`leakShrinkFactor`). Treat unmeasured allocation figures in these
  docs as expired.

  Quote figures the gate produced, not ones from a hand-run `fern` CLI — but
  not for the reason this note used to give. It claimed the two "compile
  through different pipelines"; they do not. Measured 2026-08-05 (#6034), the
  harness path, the harness path plus `treeshake`, and the real CLI report the
  SAME `__heap_bump_bytes()` for identical source, on both the `.append` and
  `.with` shapes.

  The numbers differ because they measure different QUANTITIES. The gate's
  figure is a per-churn DELTA — `bumpSrc` runs the churn twice and subtracts,
  so it reports only what the first churn failed to give back. A hand CLI run
  of `__heap_bump_bytes()` reports the absolute high-water mark, which includes
  startup and everything the first churn allocated fresh. Comparing the two is
  a units error, not evidence of a pipeline difference.

  The gate reads two probes and asserts what survives a layout change:
  `__arr_push_shared_count()` staying ZERO or NON-ZERO as recorded (it counts
  events, not bytes), and per-churn `__heap_bump_bytes()` growth within a
  ratio of the recorded figure. A recorded leak also fails once it shrinks
  below half of its figure (`leakShrinkFactor`), until the row is re-recorded
  — the way the old divergence allowlist failed when an entry came back
  within bound, though a shrink that stays above half is silent.

  Use `__heap_bump_bytes()` and never peak RSS, which varies 12x with
  transparent hugepages (measured: 43 MB local, 552 MB on a CI runner, same
  binary and input). It returns i64 — bind it to an `i64` and narrow with an
  explicit `as i32` only where the value has to become an exit code.
- ~~**The self-host's own x86-64 assembler, on any real program.**~~ Gated
  since #7898 by `TestSelfHostX86WholeProgramMatchesGNUAs` — see the table
  above. The history is worth keeping, because it says what the gate is for:
  every `internal/testing/e2ecompiler` program test asks the driver for `-emit asm`
  and hands the text to gcc, and so does the x86-64 fixtures leg, so what
  reached `x86_native.fern` was `TestSelfHostX86{Encode,Gas,Capstone}`
  (byte-level, one instruction at a time) plus a few small `-o` CLI tests. No
  rc-shaped or allocation-shaped program ran through it at all.

  An encoding bug there was therefore invisible to the whole corpus, and one
  was: `testl %ecx, %ecx` was assembled as `testq %rcx, %rcx` on the argument
  that the operands are zero-extended and ZF agrees. SF does not — a 32-bit -1
  read by `movl` is a large positive at 64 bits — so the `js` on every
  "negative rc = immortal, skip" arm of the rc runtime fell through to the
  decrement path, and a program that handed any immortal block to
  `__fern_str_free` tripped the over-release detector (#6544). The Go and
  self-host compilers of the day agreed through gcc. The new gate found the same CLASS on its first run:
  `movzbl` was routed to the 64-bit encoder because the zero-extended VALUE is
  identical, which put a REX.W on every byte load a program does.

  **When a change touches asm the runtime emits, run the program BOTH ways** —
  `bin/fern-selfhost -o prog` and `-emit asm` into gcc — and treat a
  disagreement as the assembler until proven otherwise. Adding the shape to
  `TestSelfHostX86GasGroundTruth` (bytes from `as` + objdump, never from a
  reading of the manual) is what keeps it fixed.
- **Over-retains.** The rc detector counts over-*releases* only. A leak reads
  as a clean 0. `FERN_LEAKCHECK=1` sees that a leak happened and
  `FERN_DEBUG_RC_TRACE=1` names the alloc site it came from (both below). The rc
  corpus runs a leakcheck leg on x86-64 and arm64 (above), so a leak appearing in one of
  its clean cases fails; `FERN_DEBUG_RC_TRACE` is still the tool you reach for by
  hand once it does, and everything outside that corpus is still unwatched. Partial exception:
  `TestSelfHostLeakMatrixX86_64` runs the leakcheck differential over a
  GENERATED kind × scope × consumption × origin grid and pins each cell's
  verdict pair in `internal/testing/e2ecompiler/testdata/selfhost-leak-matrix.txt` —
  that file is the live gap list for the shapes the generator covers, and a
  shape outside the grid is still ungated. Two narrower grids pin the struct
  release protocol the same way, and their `testdata` files are read as gap
  lists too: `TestSelfHostConstructionRetainMatrixX86_64` (struct-literal FIELD
  kind × value shape) and `TestSelfHostContainerSinkMatrixX86_64` (which
  CONTAINER a whole struct box is stored into × what the source local does
  after the store). Each compiling cell also re-runs
  under `FERN_SANITIZE` (the quarantine + trap), where any exit movement or
  `fern-sanitizer:` finding is a hard failure — the latent class (a stray
  dec, a premature free whose block is then read) that the census reads as
  the same-or-better.
- **A syntactic form the oracle accepts and the compiler does not.** Nothing
  enumerates the language's surface, so parity is only ever tested at the
  shapes some case happens to use. `conformance/cases/` is the one corpus that
  reaches the self-host on all three targets — and whether a form appears
  there is up to whoever added it. A Go-inline e2e test does not count: its
  sources are Go string literals, which none of the corpus-reading gates
  (the checker agreement, the leak census, the rejection gate) can see.

  The failure this hides is not a spurious rejection, which someone would
  notice. It is a self-host parser that reads the form as something ELSE and
  compiles a different program: a literal in a variant payload (`Some(0)`) was discarded
  outright, leaving a bare `Some` arm that matched everything — the Go
  compiler said 2, the self-host binary said 1, and the corpus was green
  because no case wrote the form. Three pattern loops in the same file spun
  forever on input the Go parser rejects cleanly, for the same reason.

  A MISSING rejection is the direction nobody noticed, for the same reason: it
  is silent by construction. The self-host checker says nothing on ten
  `expected.error` cases, and the fixture legs skipped exactly those — see the
  rejection-coverage row in the table above, and its gap list.

  So when you add a syntactic form, **write a `conformance/cases/` entry for
  it** and check the self-host actually agrees; a green fixture leg is a claim
  about the shapes in the corpus and nothing wider. `bin/fern-selfhost -fmt`
  is the cheap probe — ~3 ms, and it prints the AST the self-host really
  built, which separates "rejected" from "silently read as something else".

## Practical rules

1. **Match the gate to the layer you touched.** Parser-time desugar → parser
   test. Checker rule → checker test. RC/lowering → the rc corpus *and*
   `internal/testing/e2ecompiler`.
2. **A green fixpoint is not a substitute for `internal/testing/e2ecompiler`** on any
   self-host lowering change. It was three times in a row, and it was wrong
   three times in a row.
3. **Run flaky-looking things at least 10 times.** The #6021 segfault was
   ~50%. A single-shot check passes and tells you the bug is gone.
4. **Verify which binary you are testing.** Building `fern.fern` proves nothing
   about a test that builds `asm_ir_run.fern`. Check what the test's
   `copySelfHostDriver` / `buildSelfHostBin` call actually names. Same trap when
   quoting a SIZE: the three are tens of megabytes apart, and
   `.github/selfhost-driver-sizes.txt` names `fern.fern` as the one meant by
   "the self-host binary".
5. **Never pipe a test run through `tail` / `head`.** You get the pipeline's
   exit status — `tail`'s, always 0 — so a failing suite is reported as a pass
   and the detail is discarded. Redirect to a file and grep `--- FAIL`.
6. **`ok` in 0.3s is a SKIP, not a pass.** Usually a missing toolchain; fix the
   dependency rather than taking the green.
7. **`ok … (cached)` is not a run, and after a Fern-only edit it is a lie.**
   `go test` invalidates a cached result when a file the TEST PROCESS opened
   changes; it cannot see what a compiler the test `exec`s opened. A suite that
   hands `coreutils/head.fern` to the `fern` binary therefore keeps reporting
   its previous result after that source changes — 443 subtests PASS, nothing
   executed, on a tree where the bug had been put back (#9087). The harness now
   reads the entry's local import closure (`e2eharness.TrackFernSources`) so
   those files reach the testlog, and `make fern-test-cache` perturbs a source
   and fails if the cached result survives. `std/…` and `core/…` are already
   covered, reaching the Go oracle through `internal/stdlib`'s `go:embed`;
   the self-host compiler that builds the driver binaries reads them from disk
   instead, so the harness hashes the whole stdlib tree into its build key
   (`e2eharness.stdlibHash`), which is also the read that reaches the testlog.
   Use `-count=1` for anything this does not cover, above all a mutation run: a
   cached PASS on a mutant is indistinguishable from a test that cannot catch
   it. TWO surfaces are compiled through a child process and both needed it:
   the utility's own source in `fernBin`, and **the compiler itself** in
   `selfHostCompiler` — a stale hit on the latter means
   `TestSelfHostCoreutilsParity`, the gate `sleep_ns` slipped past, exercises a
   stale COMPILER. `make fern-test-cache` probes both. `internal/testing/e2ecompiler`
   is covered only INCIDENTALLY — `CachedDriverBin` reads
   `compiler`'s closure to build its own key, and that read is what
   reaches the testlog — so a build-cache change could take the test-cache
   protection with it without anything saying so.
8. **A `-run` name that matches nothing is exit 0.** Deleting a test does not
   remove it from the workflow that names it, so the lane keeps listing
   coverage it stopped having. `test-e2e-arm64`'s cross-host job ran 15 of the
   17 tests in its regex for months, including the arm64 stage-2 fixpoint its
   55-minute budget was sized for — deleted with the AST emitters in #5972,
   still named in the regex, still weighted at 900s in
   `.github/selfhost-test-weights.txt` (#6310). `make testnames` now fails on
   a name in `.github/` that resolves to no test; when you retire a test, run
   it before assuming the workflows followed. It does NOT guard a name you type
   at the command line, and a long runtime does not rule one out: `-run 'A|B|C'`
   where `C` does not exist runs two suites, takes as long as two suites take,
   and prints one `ok` line naming neither, so `C` reads as green. Before
   quoting a suite as green, run it with `-v` and read its `--- PASS` line, or
   grep the package for the name.
9. **A wrong shard WEIGHT fails the shard, and only by timeout.** An entry that
   badly understates a test pushes its bucket past the shard `-test.timeout`
   (28 minutes, tracking the 30-minute job budget), so an unrelated PR goes red
   for a scheduling error — twice so far (#5914, #6823), both at the earlier
   18-minute figure. The `verify` job now audits the declared weights
   against the durations the shards report and prints a corrected-weights block
   in its job summary (`scripts/ci-test-weights`); it is advisory, so read the
   summary rather than waiting for a red. Weight pessimistically — the same test
   has measured 482 s and 738 s on consecutive runs.
10. **A parent reports PASS when every one of its subtests SKIPs.** So rule 6
   does not save you: there is nothing in the log to read. `TestStdArrayEqual`
   asserted nothing for its whole existence that way — the interp oracle
   skipped, which took the x86-64 and wasm legs with it (#6840). Two habits
   close it: an oracle helper for hand-written cases FAILS on a gap rather than
   skipping (`runInterpByte` / `interpStdout`; only generator-fed corpora get
   `runInterpByteOrSkip` / `interpStdoutOrSkip`), and each toolchain-gated
   backend leg goes in its own sub-test so a missing tool cannot abort the legs
   after it.

   That second habit buys leg independence at the cost of making the parent's
   PASS meaningless when EVERY leg skips, which is #7310: the diff oracle
   reported 256 seeds green having executed 0 of 768 backend legs, and exited
   0. So a multi-leg oracle needs rule 11's ratio floor as well as the split:
   the sweeps assert each available leg actually ran (`legTally`). A leg that
   is INSTALLED and silently not running is the same hollow lane as a missing
   one, and only that check sees it.
11. **A corpus walk that selects nothing PASSes with no sub-tests at all**, which
   reads exactly like a clean run. Every fixture-driven walk needs a floor:
   `runSelfHostFixtureLeg`, `forEachRunnableFixture`, `TestSeccompFixtureCorpus`,
   `TestFernFixtures` and the diff-oracle legs all fail on zero now. The selector
   is a token in each case's `backends` file, not a target name, so a rename
   quietly empties the set (#6849). The generator-fed sweeps carry the same floor
   as a RATIO — `TestNumericProperty_Differential` fails when under 80% of its
   seeds reach the oracle, because a wall of skips nobody totals is the same
   vacuum in slower motion.

   **That ratio covers the INTERPRETER side only.** It counts seeds that reached
   the oracle, and a backend leg skipping for a missing toolchain is its own
   sub-test that counted against nothing — so on a host with no toolchain the
   sweep reported "60 of 60 generated programs reached the oracle" with 180 legs
   skipped and 0 executed, and passed. `TestDifferential_PrintableStdout` had no
   floor at all (128 seeds, 384 legs skipped, 0 executed, PASS). Both now carry a
   per-leg execution tally as well (#7400), the same instrument #7310 put on the
   diff oracle. A sweep needs both numbers: seeds that reached the legs, and what
   each leg then ran.
12. **Most lanes cannot tell you whether a given test RAN.** They use gotestsum's
   `pkgname-and-test-fails` formatter, which prints one line per package plus
   failures — so a PASS, a SKIP and a cached replay are indistinguishable in the
   log, and "did test X actually run?" has no answer from that lane at all. The
   whole point of rule 6 is defeated when even the elapsed time is per-package.
   Where a lane exists SPECIFICALLY to establish that something runs, give it
   `--format standard-verbose` and `-count=1` (the latter defeats a cached PASS
   being replayed without executing the binary) and have the test log what it
   covered. `test-e2e-arm64.yml`'s backend-agreement step does exactly that: it
   reported `ok internal/testing/e2e (64ms)` for a two-backend compile-link-run, which
   was unreadable either way, and now prints the case count it compared. This is
   NOT fixed lane-wide — the other lanes still hide passes — so on any question
   of the form "is this test running in CI" read the test's own output, not the
   lane's colour, and add the output if it is not there.
13. **A test that needs TWO backends on one host needs a job that REQUIRES
   both.** `TestF64TranscendentalBackendsAgree` compared nothing from the day it
   was written: the catch-all `test-e2e-other` lane owned its name, and each of
   that lane's arches had one of the two toolchains. It runs on
   `test-e2e-arm64.yml`'s `cross-host` job (x86 host + aarch64 cross toolchain +
   qemu-user), which sets `FERN_REQUIRE_CROSS_BACKENDS=1` so a lane that loses a
   toolchain goes RED instead of quietly back to skipping. The catch-all x86
   shards now install both toolchains and run the test too. They do not require
   the pair, so `cross-host` stays the job that goes red.

14. **Pick the gate by the fixture's SHAPE, not by the test's NAME.**
   `internal/testing/e2ecompiler` holds ~1980 test functions, and the ones pinning a
   given rc shape are not named after it. Two stale pins reached CI on #7553 for
   exactly this reason: a change to the aliased-param verdict was gated on
   `TestSelfHostContainerAliasBind` and a `Str|String|Struct|Alias` name sweep,
   while the rows that actually moved lived in `TestSelfHostLeakMatrix*` (both
   arches) and in `TestSelfHostStrAliasReassign`'s
   `borrowed_param_reassign_still_refused` — none of which the name pattern
   reaches, and all of which pinned the shape being changed.

   Grep for the shape instead. For a string-field reclaim change that is the
   files declaring a struct with a `string` field AND pinning `frees` counts:

   ```
   for f in internal/testing/e2ecompiler/*_test.go; do
     grep -qE 'struct [A-Z][A-Za-z0-9_]* \{[^}]*: string' "$f" \
       && grep -q 'frees' "$f" && echo "$f"
   done
   ```

   48 files, 94 tests, ~4 minutes — and it catches both misses on the first run.
   The generated matrices deserve their own mention: they ARE the goal-2 gap
   list, so any change that closes a gap moves a row in
   `selfhost-leak-matrix.txt` and `selfhost-leak-matrix-arm64.txt`. Run both.
   A leak→clean move is progress and belongs to the change that earns it, but
   the gate reports it as a failure either way, so it is never "someone else's
   row".

15. **A buffered `go test` log is EMPTY until the package finishes, so
   grepping a running one for `--- FAIL` always answers zero.** Without
   `-v`, nothing is written until the package completes; a periodic
   `grep -c '^--- FAIL'` on that file reports 0 whether the run is healthy,
   wedged, or already killed — the same false comfort as rule 5, from the
   other end. Watch the process, not the log, or pass `-v` so there is
   something to read. A long run that has written nothing and has no
   surviving process did not pass; it died.

## The IR path-probe tells you WHERE, never whether it is RIGHT

Route a probe program through the single-program path-probe driver
(`asm_pathprobe_run.fern`) and it prints `ir` or `refused`. Two ways that misleads.

**A bare `refused` verdict is not proof of a gap.** The driver refuses *invalid*
programs too. Always confirm the probe is **valid under the oracle first**
(`go build -o /tmp/fern-oracle ./cmd/fern && /tmp/fern-oracle -interp prog.fern`) before
treating a bail as a real gap. Three filed issues were wrong for exactly this
reason. The single-program drivers now WARN on stderr when a program has imports
they cannot resolve (#6004); that warning means the verdict describes a broken
program and says nothing about the language.

Most apparent "gaps" are invalid programs:

- **Wrong keyword** — match guards are `when`, not `if`.
- **Checker-rejected** — a bare-ident arm on a SCALAR match is E035; i32 matches
  accept only literals or `_`.
- **Parse errors** — **every arrow-lambda parameter must be type-annotated**:
  `(x: i32) => x+1`, never `(x) => x+1` (P001). The annotation is what tells the
  parser it is looking at a lambda rather than a parenthesized expression or a
  tuple literal, decided before the matching `)` is reached. (`spec/grammar.ebnf`
  claimed the annotation was optional until the grammar was corrected to match.)
  The body is an EXPRESSION, but a `{ … }` block IS one — a value block
  (`(x: i32) => { x + 1 }`, and `(x: i32): i32 => { return x; }` since #6858) —
  so a block body is not itself the parse error this note used to call it.
- **Missing imports** — the path-probe driver resolves no stdlib, so anything
  needing `std/iter` / `std/map` / … falsely reads `refused`.

**And a green `ir` verdict says nothing about runtime correctness.** Differential
probing (the oracle's `-interp` exit code vs the self-host-IR-compiled binary's) found
a whole closure-dispatch bug cluster this methodology misses — escaping-closure /
closure-array shapes that lowered on the IR path but SIGSEGV'd or silently
miscompiled at runtime (#5001 / #5007 / #5009 / #5026, plus the param / branch /
transitive / direct-index fixes). Probe for the path, then probe differentially
for the answer.

### The emit drivers do not type-check, so a bad probe looks like a bad compiler

`asm_ir_run.fern` is a raw emit harness: it compiles whatever it is handed. It
accepts `let x: i32 = "hello";` and emits assembly for it. So an ill-typed probe
driven through it produces a binary that segfaults, which is indistinguishable
from a codegen bug until you check.

Run a KNOWN-BAD program through the same path before believing any probe
failure. If the control compiles too, the driver is not checking and the
failure is your program. The front end (`fern.fern`) is what type-checks, and
it rejects both with the same E003 the Go checker gives.

This cost two wrong diagnoses in one session — a reported SIGSEGV in
`Map.without` that was an ill-typed test (`m.without(k)` is
`(Map[K, V], bool)`, not a `Map`), and a reported checker divergence that
was the same thing one layer up. Both would have been caught by one control
run.

### …and they do not FLATTEN, so a whole pipeline stage goes ungated

The same fact costs coverage as well as diagnoses. `asm_ir_run.fern` parses one
source: no imports, no module mangling, no `flatten.fern`. A corpus driven only
through it never exercises the rewrite every real program goes through, and a
defect there is invisible to it however many cases the corpus holds.

#7959 is what that cost. `tupleFnZeroArgCases` had covered
`Option[() => i32] = Some(a1)` since #5834 and passed on both its legs, while
the flattener re-spelled that annotation as `Option[[i32]]` — the fn type's
arrow gone, the lift's evidence with it, and the compiled program a SIGSEGV.
The corpus was right and neither leg could see it.

So when a corpus asserts something the FRONT END decides — an annotation, a
declared type, a name resolution — give it a `fern.fern` leg too
(`TestSelfHostFnTypeFlatten*` is the pattern: same table, full CLI, temp project
on disk). Expect that leg to reach checker refusals the emit driver skips
straight past; those are findings, not noise (#7961 is one).

Reclaim is one of those front-end decisions. Several rc credits rest on the
checker's type annotations, which the emit drivers never produce, so a shape
can balance through `fern.fern` and leak through `asm_ir_run.fern` (#8734,
#8756). A census that is meant to describe production gets a `fern.fern` leg;
`buildSelfHostCLI` in `self_host_cli_harness_test.go` builds it.

### A structural IR test cannot see a well-formed op stream naming the wrong slot

A pass that rewrites `Func.Ops` is tempting to gate by reading the result back:
count the calls that disappeared, check the loop nests balance, assert the
stage list. That catches a malformed stream and nothing else. An op stream can
be perfectly well formed, balance its blocks, and carry the right opcodes in
the right order while pointing one of them at the wrong local — and the
register backends will run it, because they do not type-check their locals.

Wasm does. `wasmtime` refuses the module with a type mismatch and an offset,
which turns a silent wrong answer into a build failure.

#9731 paid for this three times in one session. All three defects produced
well-formed IR that the pass's own structural tests passed:

- a scratch slot declared as the zero `NumberType`, which reads as i32, holding
  an i64 element;
- `collectArrayCalls` taking a chain's receiver to be the first local load in a
  window, which inside a `while` is the loop counter, so the fused loop indexed
  an i32 cursor as an array;
- a bare `local.load` of the accumulator emitted where the next chain's matcher
  looks for a receiver, so the second fusion in a function traversed the first
  one's accumulator.

arm64 ran all three. So when a pass emits or rewrites IR, the gate is an e2e
case on a backend that type-checks — and the case has to compute something and
compare it, since a refused rewrite also returns the right answer. Pair it with
an off switch (`FERN_NO_ARRAY_FUSION=1` is the pattern) so "did the pass do
this?" is one run rather than a rebuild, and so a suite failure can be
attributed without bisecting.

The compiler's fusion pass (`compiler/semfuse.fern`, #11072) is
gated the same way, on all three targets:
`TestSelfHostArrayFusionMatchesHandWrittenLoops` compares every chain shape
against a loop inside the program, `TestSelfHostArrayFusionStopsAllocatingIntermediates`
bounds `__heap_alloc_count()` per chain and requires a shared intermediate and
an unresolved element function to keep allocating, and
`TestSelfHostArrayFusionKeepsEffectOrder` reads the order of prints from
element functions. The `Test*ArrayFusion*` legs in `internal/testing/e2e` build
with the same compiler, so they are a second gate on this pass.

## Diagnostic modes

When a gate fails and the failure is a heap corruption rather than a wrong
answer, these are the tools, in the order they are usually reached for:

- **`-sanitize` / `FERN_SANITIZE=1`** — start here. One compile-time flag over
  all three heap detectors below (over-release, use-after-free, leak census),
  for when you do not yet know which one will fire. A clean run prints no
  `fern-sanitizer:` line at all and leaves exit code and stdout untouched, so
  it drops into an existing harness; a finding is a named message plus a
  backtrace, and the two fatal checks exit 124. Both natives carry all three,
  with identical message text and status, so a finding does not depend on which
  backend built it. The **self-host x86-64 compiler reads `FERN_SANITIZE=1`
  too** (emit-time, like its `FERN_LEAKCHECK` / `FERN_DEBUG_RC_TRACE` ports), giving
  all three as well — which is what puts the mode on the long-running
  allocation-heavy program it was argued for. **wasm carries the leak census
  only** (#7912): the same line, the same verdict text, at the synthesised
  entry wrapper and `__fern_exit`, and no over-release or use-after-free
  detector — so a silent wasm run means "did not leak", not "clean". Full
  contract, costs, and what it does *not* catch: `docs/SANITIZER.md`. The individual flags below remain the right tool once
  you know what you are chasing.
- **`FERN_IR_VERIFY=1`** — reach for this one FIRST when the self-host compiles
  a program that then segfaults, or emits a wasm module wasmtime will not
  validate. Every self-host backend runs the two IR verifiers over each
  function before emitting it, so a local index outside the frame, an unclosed
  scope, a branch with no target, or an operand-stack imbalance exits 70 naming
  the function and the op index — at the point the lowering produced it, rather
  than wherever the machine code happens to fall over. It checks call ARITY
  too, against an index of the emitted unit's declared functions; a callee it
  does not carry — a runtime helper, another unit's function — is skipped, as
  is a function holding an op the stack pass cannot model. Callee RESOLUTION
  is not in the gate: it needs the whole import closure, so it runs from
  `asm_modload_run -verifyprovided`.

  The same flag turns on the self-host compiler's other re-checks of its own
  passes: the ownership planner's verification (`ssaunits.verify_planned`),
  the SSA graph's well-formedness (`ssadeps.verify`) and the record and enum
  schemas (`semrecords.verify`). All of them catch compiler bugs, not errors
  in the program. Together they cost nothing measurable: the compiler's own
  9905-function self-compile took 91 s with them and 93 s without, with
  byte-identical output. The emitted-RC certifier (`rccertify.fern`, exit
  5, its own row above) is NOT this flag's: it runs in every compile through
  its memo, `FERN_RC_CERTIFY=0` leaves it out, `FERN_RC_CERTIFY=report`
  turns its refusals into a census, and `FERN_RC_CERTIFY=mutate` adds the
  outcomes of three planted imbalances per function. The capacity refusals
  (`ssadeps.limits_error`) and the refusals of unsupported shapes always run.

  ON unless set to an off value (`FERN_IR_VERIFY=0` leaves every check out).
  Observation only, so the emitted code is byte-identical either way and a
  diagnosis made under it is about the same compiler that failed without it.
  `FERN_IR_VERIFY=1` adds the coverage line; `FERN_IR_VERIFY=quiet` is the
  default's spelling, which the test harness sets for every self-host compile
  (`e2eharness.SelfHostVerify`).

Set `FERN_DEBUG_OPT_TRACE=1` to print optimization decisions and `FERN_DEBUG_ENTRY_CHECK_TRACE=1` to trace entry checks. The RC trace switches are `FERN_DEBUG_RC_TRACE` and `FERN_DEBUG_RC_TRACE_DEEP`. Use `FERN_DEBUG_SEM_IR_REPORT=1` for the semantic lowering tally and `FERN_DEBUG_SSA_REPORT=1` for the native SSA backend report. All six switches accept their older names without `DEBUG_`. An explicit value for the new name takes precedence, including an empty value.

Set `FERN_DEBUG_CHECK_PASSES=1` to check the graph after each pass of the compiler. It covers the semantic passes in `semsource.fern` and the machine passes in `ssaform.fern`, `ssaprepare.fern` and the two native emitters. The check is in `ssacheck.fern`. It needs one definition for each value, a definition before each use, phis that agree with the predecessors, and no join of a vector with a word. The first fault stops the compile with exit code 5. The report names the pass, the function and the instruction. Use it when `FERN_IR_VERIFY` or the certifier refuses a body and does not say which pass broke it. The self-compile takes about 1.6 times as long. The switch is off by default, and the nightly differential legs set it. `FERN_DEBUG_BREAK_PASS=cse` plants a fault in the graphs of that pass, for the test of the check.

Use `-remarks all` for the decisions of each pass ([REMARKS.md](REMARKS.md)), `FERN_DEBUG_ARRAY_REPORT=1` for array decisions alone and `FERN_DEBUG_CLIFF_REPORT=1` for shared-append counters. Both accept the older spelling without `DEBUG_`. An explicit value for the new name takes precedence, including an empty value.

The compiler dump variables `FERN_DEBUG_SEM_DUMP`, `FERN_DEBUG_RC_CERTIFY_DUMP`, `FERN_DEBUG_SUSPEND_DUMP` and `FERN_DEBUG_TV_DUMP` also accept their older spellings without `DEBUG_`. The new spelling takes precedence when both are set.

- **`FERN_DEBUG_SEM_DUMP=<function>`** — prints the semantic graph of that
  function as the planner reads it, after the rewrites and with the parameter
  modes, on stderr. `FERN_DEBUG_RC_CERTIFY_DUMP` prints the lowered graph instead.
  A `*` at the end of the name selects every function with that prefix. Use
  it to see which read the plan refuses to take or hold, before the lowering
  adds a count to it.
- **`__rc_underflow_count()`** — the counter. Exact yes/no signal for "did this
  compile over-release anything", readable from Fern. The self-host drivers
  call it themselves on every run (`util.rc_underflow_guard`).
- **`FERN_RC_UNDERFLOW_TRAP=1`** — makes each counter bump fatal *at the
  offending dec*: `fern-sanitizer: rc over-release (double free)` on stderr,
  the #5538 frame-pointer backtrace under it, exit 124. This is the one that
  locates a bug; the counter only detects it. (It used to be a bare `ud2` and
  a SIGILL you had to be under gdb to interpret — `break __fern_report` gets
  you that stop back if you want the live registers.)
- **`FERN_DEBUG_RC_FREE=1`** — quarantines freed array/map/box blocks and
  reports `fern-sanitizer: use-after-free` on a later touch. Complementary,
  not redundant: it sees an over-release that went through a free, and is
  blind to a plain dec taking a count 1 → 0 (which frees nothing) followed by
  another. Use `FERN_RC_UNDERFLOW_TRAP` for that case — and note the
  over-release guard sits ahead of the free, so a drifting count usually
  reports as a double free before it can dangle. Nothing is recycled in this
  mode (a reused block would overwrite its own poison), so the heap only
  grows; the release is still *counted*, so `FERN_LEAKCHECK` stays accurate
  with both on.
- **`FERN_INTERP_ARRAY_COW=copy|verify`** — the ORACLE's own version of the
  question, for `fern -interp` rather than a compiled binary. `arr.with(i, v)`
  writes into the receiver's buffer when the interpreter's owner count says
  nothing else covers it; an under-count there is silent corruption in the
  thing every differential lane is graded against. `copy` disables the write
  (any answer that moves between it and the default is a miscount), `verify`
  takes the write but first scans every live scope for a value over the same
  buffer and errors instead. `TestFeatureDifferentialInterpArrayCOW` runs the
  whole differential corpus through all three.
  `docs/INTERP-ARRAY-INPLACE-WRITE.md`.
- **`__arr_push_shared_count()`** — the rc==1 cliff counter, for the other
  failure mode: a compile that is CORRECT but quadratic. `__fern_arr_push_grow`
  mutates in place only at rc == 1; one stray retain upstream makes every
  append in a threaded accumulator copy the whole buffer, and nothing about the
  program's output changes. This counts the appends that copied a buffer which
  still had spare capacity — so the copy was bought by an extra reference, not
  by a full buffer. 0 on a healthy run, which makes it an assertion rather than
  a profiling curiosity. Reach for it whenever memory grows faster than the
  data does; it names the cause where `__heap_bump_bytes()` only shows the
  symptom.
- **`__arr_push_shared_bytes()`** — the same crossings WEIGHTED by the bytes
  they copied, as an i64. Use the count to answer "did anything cross"; use
  this to answer "does it matter", and **never rank work by the count alone**.
  The two readings differ by three orders of magnitude on real runs: a
  whole-module compile of `checker.fern` by the self-host compiler crosses 188
  times and copies **812 bytes** doing it (they are 4-byte loop-depth stacks in
  `irlower`'s `enter_loop`, reachable only by attribution — see below), while
  one threaded accumulator over 20k appends crosses ~20k times and copies
  **2.3 GB**. Two rounds of accumulator work were scoped against the unweighted
  count and aimed at sites that could not have paid. The compiler's own readout
  (`FERN_DEBUG_CLIFF_REPORT=1`, `util.arr_push_cliff_report`) prints both.
- **Attributing a crossing to a function** needs no flag: build with `-g`, find
  the counter-bump instruction inside `__fern_arr_push_grow`
  (`objdump -d --disassemble=__fern_arr_push_grow`), break on it under gdb and
  report `info symbol *(unsigned long *)$rsp` — the return address names the
  function whose append copied. That is how the 188 crossings above were traced
  to two functions in one file; `printf "%d %d", $esi, $edx` at the same
  breakpoint gives each crossing's oldLen / stride if you want the distribution
  rather than the total.

- **`FERN_LEAKCHECK=1`** — alloc/free counts and live bytes at exit. The other
  direction: what the rc detector cannot see. Under `-sanitize` the same
  counters also produce a one-line verdict (`fern-sanitizer: leak <K> bytes in
  <N> blocks`) when the balance is positive, so a leak needs no number read.

  **A probe of a call-boundary shape needs `@noinline` on the callee AND on
  whatever produces the argument.** The inliner (`compiler/seminline.fern`)
  splices small callees into their callers, so the ordinary probe — one small
  callee, called in a loop — can be inlined away.
  An inlined callee has no argument temp to reclaim, so the shape reads clean
  whether or not the bug is present. `nm` on the binary is how you check: no
  `__fn_<callee>` symbol means you measured nothing. This cost four probes on
  #7867 before it was noticed.

  **A before/after comparison must build both binaries the same way.** The
  drivers are built by the pinned stage0 (`bootstrap/stage0.lock`), so a
  branch cut before a pin refresh builds them with a different compiler than
  `origin/main` does, which moves the driver's numbers on its own. A #7914
  map-column probe, from when the drivers were Go-built, read
  `frees 6530 → 6140`, `live_bytes +11 KB`, and traced it to one free-site
  class before finding that disabling every changed site still measured 6140:
  the whole difference was `go 1.24` against `go 1.26`. Rebase onto
  `origin/main` first; a leak comparison across two toolchains measures the
  toolchain.

  Two masks specific to STRINGS, both of which make a real leak read as zero:
  a literal or any string of 7 bytes or fewer is inline/static on single-word
  x86-64 and allocates no block at all, and a concat whose left operand is
  uniquely owned grows in place rather than allocating. A string probe must
  therefore build a >7-byte string by concatenation from a **shared** left
  operand that stays live across the loop.
- **`FERN_DEBUG_SEM_DUMP=<function>`** — the named function's semantic graph as
  `seminline` leaves it, one stderr line per instruction (value, kind,
  operands, immediate, name) and one per terminator: what the count planner
  is handed, after the splices, the pair returns and the split reads. The
  name is the mangled one the diagnostics use (`serve____serve_took`,
  `rounds`). Reach for it when a construction allocates where its donor
  should have served it: the graph says whether the two are still in one
  body and what lies between them, which the asm no longer does.
- **`FERN_DEBUG_RC_TRACE=1`** — one stderr line per heap event:
  `rctrace <a|f> <ptr> <size> <site> <caller>`, all four numbers fixed-width
  16-hex, `site` being the *caller's* return address and `caller` one frame
  above it. Without `caller` (#7954) a leak through a shared runtime helper
  cannot be attributed at all — every append in a program allocates at one
  address inside `__fern_arr_push`, so `site` is the same for all of them.
  The walk is tuned for the LEAKING path: a plain
  `__fern_arr_push` reports the Fern function that called append, while a
  sole-owner append reclaims through `__fern_arr_push_owned` and reports that
  wrapper, one frame short of user code. Stands to `FERN_LEAKCHECK` as
  `FERN_RC_UNDERFLOW_TRAP` stands to the underflow counter: leakcheck says a
  leak happened, this says which alloc site it came from. Pair the `a` lines
  against the `f` lines by pointer and what is left never came back; resolve
  those sites with `-g`. Run both flags together and the summary tells you how
  much to look for. Two caveats: it is per-event output, so reduce to a repro
  before reaching for it on the compiler itself, and **`f` sites are much
  less informative than `a` sites** — every release funnels through the shared
  drop helpers, so a free line usually names `__fern_arr_dec` rather than your
  code. The alloc site is the one that locates a leak. x86-64 only.

  **`caller` is one frame above `site`, and you usually want both.** `site`
  alone cannot tell a producer from a function code was INLINED INTO, and
  the inliner (`compiler/seminline.fern`) splices small callees into their
  callers. Measured on the self-host driver: `site` credited **133 allocations to `lexer__tokenize_impl`**, a
  1043-line function containing exactly **one** construction, and named the
  shared allocator `__fern_alloc_rc1` for **1689** blocks whose real producer
  is one frame further out. Rule of thumb: `site` is trustworthy for a small
  producer and close to meaningless for a large one; read `caller` whenever
  `site` names either a runtime helper or a function big enough to have been
  inlined into.

  It is read through the frame pointer, so it is **best-effort**: a caller
  that kept none yields an address that resolves to no symbol. Treat an
  unresolvable `caller` as absent rather than trusting it.

  The tracer is emitted by `asm_ir.fern`; the arm64 and wasm emitters do not
  have it. It is how a missed reuse is found: compile one program before and
  after a change under `FERN_DEBUG_RC_TRACE=1`, pair both traces, and an `a` line
  only one side emits is the reuse that side missed, attributed to the
  construction site that missed it. Three things to expect when reading it:
  - Sizes come from an **8-byte-granular** heap, and both hooks report the
    same rounded size for a block, so an alloc and its free cancel exactly.
  - Large-tier (>=512 KiB) blocks report their **logical** size, not the
    512-KiB-rounded capacity the arena actually bumped, so `live_bytes`
    measures demand rather than footprint.
  - Allocations grown by an **append** report `__fern_arr_push`, not the
    appending function — `__fern_arr_push` allocates only on its grow path, so
    it cannot claim a site up front without leaving a stale one behind. Use the
    `__fern_arr_push_grow` breakpoint recipe above for those; construction
    sites (array/string/struct literals) do report user code.

  The self-host driver has no `-g`, so resolve its sites against the linked
  binary's symtab (`nm -n`) rather than addr2line.
- **`-g`** — emits a `.symtab` and DWARF (`.debug_info` subprogram DIEs, a
  `.debug_line` table with per-statement rows carrying file, column and
  `prologue_end` across every module, and `.debug_frame`), without which a
  gdb backtrace through a Fern binary is addresses only. Unwind data itself
  (`.eh_frame` + `PT_GNU_EH_FRAME`) is in every native image, `-g` or not.
  A variable keeps its value alive, so the code of some native programs differs
  with `-g` (`docs/COMPILER-PERFORMANCE.md`). Positions travel beside executable values rather than occupying
  value IDs or acting as optimization barriers. Locals have location lists
  while their values have live homes. A local that is a constant in the whole
  function has its value as the location. Other eliminated values are optimized
  out.
  In a `-g` image for Linux or Android, each runtime helper has unwind data. The
  assembler writes it from the instructions of the helper
  (`compiler/framewalk.fern`). That data is in `.debug_frame` alone, so the
  program that the system loads does not change.
  `TestSelfHostDebugPreservesNativeCode` compares executable code with and
  without `-g` on both Linux targets and ARM64 Darwin.
  A WebAssembly module gets the `name` section and DWARF with positions and
  inlined calls, but no variables, so its code does not change.
  `TestSelfHostWasmDebugPreservesCode`, `TestSelfHostWasmDWARF` and
  `TestSelfHostWasmTrapNamesTheLines` check it.
  `-g` is also what resolves the abort backtrace the
  natives print under a fatal abort (#5538); `-backtrace=false` /
  `FERN_BACKTRACE=0` suppresses that walk at compile time, so leave it alone
  while debugging.

A worked example of the whole loop — counter to trap to backtrace to root
cause — is #6021.
