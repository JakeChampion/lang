EXAMPLES := $(basename $(notdir $(wildcard examples/*.fern examples/tests/*.fern)))
BINS     := $(addprefix build/,$(EXAMPLES))
# Every tracked .fern source but the conformance fixtures, whose expected
# diagnostics pin line and column, testdata inputs kept as written, and the
# recorded sources of docs/benchmarks, which a CI checkout does not have.
# The list goes to the formatter through xargs: one shell command that holds
# every name passes the limit of 128 KiB for one argument.
FERN_SRC_FILTER = grep -z -v -e '^conformance/' -e '^docs/benchmarks/' -e '/testdata/'
FERN_SRC_LIST = git ls-files -z '*.fern' '*.fern.md' | $(FERN_SRC_FILTER)

.PHONY: all build test vet deadcode actionlint hooks testnames freeze check-sources check-library-sources check-driver-sources selfhost-cli bootstrap distcheck clean examples run-% fmt fmt-check gofmt gofmt-check lint-all ci-selftest fern-test-cache digest-check log-table-check huffman-table-check ast-eq-check ast-eq-check net-bench-rows-check deflate-bench-rows-check perf-history-check walkie-emulator-check native-emulator-check fluid-emulator-check

all: build test

build: bin/fern

HOST_TARGET := $(shell uname -sm | sed -e 's/^Darwin.*/arm64-darwin/' -e 's/^Linux aarch64/arm64-linux/' -e 's/^Linux x86_64/x86-64-linux/')
STDLIB_SRCS := $(shell find internal/stdlib \( -name '*.fern' -o -name '*.fern.md' \))
RUNTIME_SRCS := $(wildcard compiler/runtime/*/*.fern)

# bin/fern is the shipped compiler: compiler/fern_main.fern, built by the
# self-host compiler with the stdlib and the diagnostic explanations embedded
# (scripts/fern-embed-stage), so it runs from anywhere with nothing beside it.
bin/fern: bin/fern-selfhost $(wildcard compiler/*.fern) $(RUNTIME_SRCS) $(STDLIB_SRCS) $(wildcard internal/syntax/diag/explanations/*.md)
	./scripts/fern-embed-stage build/embed
	./bin/fern-selfhost -target $(HOST_TARGET) -embed build/embed -o $@ compiler/fern_main.fern internal/stdlib
	@mkdir -p build/ci-compiler-cache
	cp bin/fern-selfhost bin/fern build/ci-compiler-cache/

# The self-host compiler bin/fern is built with, from the pinned stage0 and no
# Go toolchain (docs/BOOTSTRAP.md).
bin/fern-selfhost: $(wildcard compiler/*.fern) $(RUNTIME_SRCS) $(STDLIB_SRCS) bootstrap/stage0.lock
	./bootstrap/bootstrap.sh build

# bin/fern-oracle is the Go front end (cmd/fern): the parser, checker and
# interpreter the differential tests check the compiler against. It hands a
# -target compile to the self-host compiler beside it (internal/tools/launcher).
#
# The stdlib, the compiler's own sources and the stage0 pin are baked in with
# go:embed (internal/stdlib/stdlib.go, compiler/sources.go, bootstrap/lock.go),
# so they are inputs to the binary just as the .go files are.
#
# .claude/worktrees holds whole git worktrees of this repository, so a find over
# the tree makes every OTHER checkout's sources dependencies of this one's
# binary — and a scratch file deleted there between the find and the build stops
# make with "No rule to make target".
bin/fern-oracle: $(shell find . -name '*.go' -not -path './build/*' -not -path './.claude/*') $(STDLIB_SRCS) $(wildcard compiler/*.fern) bootstrap/stage0.lock
	@mkdir -p bin
	go build -o $@ ./cmd/fern

test:
	go test ./...

# Check the generated region without changing the source, and verify the gate
# rejects drift and malformed markers. Requires uv; missing tooling fails.
digest-check:
	uv run --no-project scripts/gen_digests.py --check
	uv run --no-project python -B -m unittest discover -s scripts -p test_gen_digests.py

# The same for the generated data of std/f64's log and pow, a region each.
log-table-check:
	uv run --no-project scripts/gen_log_table.py --check
	uv run --no-project scripts/gen_pow_table.py --check
	uv run --no-project python -B -m unittest discover -s scripts -p 'test_gen_*_table.py'

# The same for std/http/huffman's generated HUFF and HUFF_DEC tables, which
# the authored HUFF_CODE and HUFF_LEN generate.
huffman-table-check:
	uv run --no-project scripts/gen-huffman-table.py --check
	uv run --no-project python -B -m unittest discover -s scripts -p test_gen_huffman.py

# The same for compiler/asteq.fern, the comparison of two syntax nodes that
# the declarations in compiler/ast.fern and compiler/typeinfo.fern generate.
ast-eq-check:
	uv run --no-project scripts/gen_ast_eq.py --check
	uv run --no-project python -B -m unittest discover -s scripts -p test_gen_ast_eq.py

# scripts/net-bench's row builders: the metric rows it parses from oha's
# JSON and h2load's summary, the server-CPU-per-request denominator among them.
net-bench-rows-check:
	uv run --no-project python -B -m unittest discover -s scripts/net-bench.d -p test_net_bench_rows.py

# scripts/deflate-bench's summary: the nearest-level choice and the medians.
deflate-bench-rows-check:
	uv run --no-project python -B -m unittest discover -s scripts/deflate-bench.d -p test_deflate_bench_rows.py

# scripts/perf-history show: the trend reader must walk past commits that
# carry no note rather than stop at the first one.
perf-history-check:
	uv run --no-project python -B -m unittest discover -s scripts -p test_perf_history.py

walkie-emulator-check:
	uv run --no-project python -B -m unittest discover -s scripts -p test_walkie_emulator_check.py

native-emulator-check:
	uv run --no-project python -B -m unittest discover -s scripts -p test_native_emulator_check.py

fluid-emulator-check:
	uv run --no-project python -B -m unittest discover -s scripts -p test_fluid_emulator_check.py

vet:
	go vet ./...

# Fail on unreachable functions not listed in the allowlist. See
# scripts/deadcode_gate.sh and scripts/deadcode-allowlist.txt.
deadcode:
	./scripts/deadcode_gate.sh

# Lint every .github/workflows/*.yml + composite action. Nothing checked
# these files before, so a typo'd `runs-on`, an expression referencing a
# context that doesn't exist in that trigger, or a missing `permissions:`
# scope only surfaced as a red — or silently wrong — run. The binary is the
# one mise.toml pins, so local and CI lint identically. Picks up shellcheck
# for `run:` blocks when it's on PATH (it is on the GitHub ubuntu runners),
# which is why the checked-in workflows quote their shell expansions.
actionlint:
	@command -v actionlint >/dev/null 2>&1 || { \
		echo "actionlint is not on PATH: run 'mise install' and activate mise (docs/LOCAL-DEV-LOOP.md)" >&2; exit 1; }
	actionlint

# Route git hooks through the checked-in .githooks/ (pre-push runs the cheap
# lint gates). Per clone, since core.hooksPath is local config.
hooks:
	git config core.hooksPath .githooks
	# rerere replays a conflict resolution you have already made, so rebasing the
	# same branch onto a main that moved again does not re-ask. Set per-clone
	# because it is OFF by default: it was on for exactly one machine here, out
	# of a global ~/.gitconfig, which is no help to CI, a fresh clone, or an
	# agent session in a container. `rerere.autoUpdate` is deliberately left
	# alone — replaying a resolution is safe, staging it unread is a preference.
	#
	# This is the LOCAL loop only. auto-rebase-prs.yml replays every open PR on
	# a fresh runner clone, which has no cache to hit, so it gains nothing here.
	git config rerere.enabled true
	@echo "git hooks: .githooks/ (git push --no-verify skips them); rerere on"

# Fail when a workflow selects a Go test by a name nothing answers to.
# `go test -run` reports exit 0 for a name that matches nothing, so a lane
# keeps looking authoritative while covering less than it names. See
# scripts/testname_gate.sh.
testnames:
	./scripts/testname_gate.sh

# A `.fern` edit reaches the compiler through a child process, where the go
# command's test cache cannot see it. Without e2eharness.TrackFernSources the
# coreutils suites keep reporting their previous result after a source change
# (#9087), which reads exactly like a pass.
fern-test-cache:
	./scripts/check-fern-test-cache

# Run ci.yml's `changes` script against stubbed API responses: the JS copy of
# GitHub's filter grammar and the job's fail-open rules, pinned the way
# internal/testing/sourcelint pins the Go copy. See scripts/ci-changes-selftest.mjs.
ci-selftest:
	@command -v node >/dev/null 2>&1 || { \
		echo "node is not on PATH: the lint lane runs this on the runner image" >&2; exit 1; }
	node scripts/ci-changes-selftest.mjs
	node scripts/ci-run-affected-selftest.mjs
	node scripts/main-red-selftest.mjs
	node scripts/main-runs-selftest.mjs
	node scripts/perf-gate-selftest.mjs
	node scripts/ci-failure-report-selftest.mjs
	node scripts/nightly-findings-selftest.mjs
	node scripts/apps-page-selftest.mjs
	python3 scripts/gen-large-push-wide-decoder-reference.py --check
	python3 -m unittest discover -s scripts -p test_large_push_wide_decoder.py
	python3 scripts/gen-large-push-wide-machine-reference.py --check
	python3 scripts/gen-large-free-wide-classes.py --check
	python3 -m unittest discover -s scripts -p test_large_free_wide_classes.py
	python3 -B -m unittest discover -s scripts -p test_native_pair_bench.py
	python3 -m unittest discover -s scripts -p test_large_push_wide_machine.py
	python3 -m unittest discover -s scripts -p test_gen_mp3_tables.py
	python3 -m unittest discover -s scripts -p test_gen_silk_tables.py
	python3 -m unittest discover -s scripts -p test_rebank.py
	python3 -m unittest discover -s scripts -p test_rebank_main.py
	python3 -B -m unittest discover -s scripts -p test_compare_bench.py
	python3 -B -m unittest discover -s scripts -p test_compile_bench.py
	python3 -B -m unittest discover -s scripts -p test_scale_bench.py
	python3 -B -m unittest discover -s scripts -p test_phase_bench.py

# Report the live state of the native-convergence freeze preconditions,
# derived from the tree. Fails only on a
# REGRESSION (ground lost). See scripts/freeze_gate.sh.
freeze:
	./scripts/freeze_gate.sh

# Type-check the self-host sources and every stdlib module with `fern -check`
# — the direct form of the question every self-host lane
# otherwise asks only implicitly by building a driver, where a type error
# surfaces as a build-step failure in a job named for something else (#7317).
# Depends on bin/fern because the stdlib is embedded: a stale binary checks
# the previously embedded std/*.fern, not the tree.
#
# The feature census rides along because it asks the same question — is the
# self-host SOURCE in good shape — and answers it by reading the files as
# text: no compiler, no qemu, 2 s. It is filed in internal/testing/e2ecompiler, which
# scripts/unit-test-packages excludes for costing 90 minutes unsharded, so it
# ran only on pull requests and only against whatever base each branch was cut
# from. Its wildcard-arm ratchet drifted 2563 to 2807 that way and stood red on
# main with nothing to report it (#7570). Two lanes run this target — lint.yml
# on PRs, check-sources.yml on push to main — so putting it here rather than in
# either workflow is what keeps them from diverging.
#
# The fixture gate rides along for the same reason and answers the half the
# first line cannot: `-check compiler/fern.fern` reads the tree, and
# the Fern fixtures that only exist as Go string literals are not in it, so a
# field added to a struct they name is clean here and red on every self-host
# shard (#9805). It type-checks them in 9 s.
#
# The driver gate answers the other half the first line cannot, and it is the
# same shape a third time: the 46 test drivers (compiler/playground_run.fern and compiler/drivers/*_run.fern) import
# the compiler's modules but are not in fern.fern's tree, so a deleted function
# one of them still calls is clean here and red wherever its test builds it
# (#9969 deleted semsource.modes_differ with semsource_census_run still calling
# it, and four internal/testing/e2ecompiler tests went red for it in CI).
check-sources: check-library-sources check-driver-sources

check-library-sources: bin/fern runtime-check
	./bin/fern -check compiler/fern.fern
	./scripts/stdlib_check.sh

check-driver-sources: bin/fern
	./scripts/selfhost_driver_check.sh

.PHONY: runtime-bundle-check runtime-check
runtime-bundle-check:
	python3 scripts/gen-runtime-bundle.py --check

runtime-check: bin/fern runtime-bundle-check
	./bin/fern -target $(HOST_TARGET) -o build/runtime-check compiler/drivers/runtime_modules_run.fern
	./build/runtime-check
	go test ./internal/testing/e2ecompiler/ -run 'TestSelfHostFeatureCensus$$|TestSelfHostFixtureSourcesCheck$$' -count=1

# Build the SELF-HOST compiler to a native binary for THIS host, so self-host
# behaviour can be checked locally in seconds instead of only in CI.
#
# Why this is worth a target. The local loop for a self-host change was "push and
# wait": internal/testing/e2ecompiler unsharded exceeds 90 minutes, internal/testing/e2e will not
# fit in 45, and on Apple Silicon every x86 leg SKIPs for want of qemu-x86_64.
# Interpreting a driver works and is the documented fallback, but once the stdlib
# is loaded it is minutes per program — a #5311 repro timed out at 40.
#
# A native build is ~15 minutes ONCE and then ~1.3s per program, which is what
# made it practical to run the whole 335-fixture corpus through the self-host
# compiler and find twelve divergences (see internal/testing/e2e/testdata/
# selfhost-wasm-known-divergences.txt). On Apple Silicon it needs the
# dyld-loaded PIE Mach-O container (#6000); before that every binary this
# produced was SIGKILLed at exec, which is why the target did not exist.
#
#   make selfhost-cli
#   bin/fern-selfhost -target wasm32-wasi -emit asm -o p.wat /ABS/prog.fern $(PWD)/internal/stdlib
#   wasmtime run p.wat; echo $$?        # oracle: ./bin/fern-oracle -interp /ABS/prog.fern
#
# Use ABSOLUTE paths. A relative one was unopenable from an arm64-darwin binary
# until #6002 (AT_FDCWD is -2 on XNU, not -100), and absolute is what every
# harness uses anyway. Note the exit code cannot carry a value >= 126: WASI
# refuses anything outside [0..126), so wasmtime reports 1.
SELFHOST_TARGET ?= $(HOST_TARGET)
# The key marks the compiler bin/fern-oracle may run, so a cross build gets none.
selfhost-cli: bin/fern-oracle
	@mkdir -p bin
	./bin/fern-oracle -target $(SELFHOST_TARGET) -o bin/fern-selfhost compiler/fern.fern
	@chmod +x bin/fern-selfhost
	@if [ "$(SELFHOST_TARGET)" = "$(HOST_TARGET)" ]; then ./bin/fern-oracle -selfhost-key > bin/fern-selfhost.key; else rm -f bin/fern-selfhost.key; fi
	@echo "built bin/fern-selfhost ($(SELFHOST_TARGET)) — see the Makefile comment for the loop"

# Build the same bin/fern-selfhost with NO Go toolchain:
# a pinned earlier self-host compiler (bootstrap/stage0.lock, fetched once into
# build/bootstrap/) compiles the current source, and the result must compile
# and run a program before it is installed. This is the path a checkout has to
# a Fern compiler (docs/NATIVE-CONVERGENCE.md §3a), and the one bin/fern is
# built through. Deliberately not dependent on
# bin/fern-oracle. `STAGE0=bin/fern-selfhost make
# bootstrap` runs from a local candidate instead of the pin — how a refresh is
# checked before it is published. Runbook: docs/BOOTSTRAP.md.
bootstrap:
	./bootstrap/bootstrap.sh build

# The reproducibility half: the compiler `make bootstrap` built (stage1)
# compiles its own source again (stage2), the result does so once more
# (stage3), and stage2 and stage3 must be byte-identical. Whole-compiler, so it
# sees what the per-module fixpoints cannot. stage1 is left out of the
# comparison because its code was generated by the pin, which predates any
# code generator change since. Three whole-compiler compiles at up to ~6 GB;
# runs in CI on all three hosts (docs/BOOTSTRAP.md has the numbers).
distcheck:
	./bootstrap/bootstrap.sh distcheck

# Compile every example and example test for this host; fern assembles and
# links in-process.
examples: $(BINS)

build/%: examples/%.fern bin/fern
	@mkdir -p build
	./bin/fern -target $(HOST_TARGET) -o $@ $<

build/%: examples/tests/%.fern bin/fern
	@mkdir -p build
	./bin/fern -target $(HOST_TARGET) -o $@ $<

# `make run-factorial`, `make run-fizzbuzz`, etc.
run-%: build/%
	./$<

# Re-format each file that FERN_SRC_LIST names, in place. The formatter is idempotent,
# so running it on already-formatted files is a no-op.
fmt: bin/fern
	@$(FERN_SRC_LIST) | xargs -0 ./bin/fern -fmt -w

# Verify every .fern source is already formatted. Prints the
# unified-diff hunks for any file that would change and exits
# non-zero so CI fails on unformatted submissions.
# `make fmt-check SINCE=BASE` checks only the files that changed from BASE.
fmt-check: bin/fern
	@$(if $(SINCE),git diff --name-only -z --diff-filter=d $(SINCE) -- '*.fern' '*.fern.md' | $(FERN_SRC_FILTER),$(FERN_SRC_LIST)) | xargs -0 -r ./bin/fern -fmt -d

# The Go-side counterpart to fmt / fmt-check. Go formatting drifted while
# nothing gated it: gofmt's trailing-comment and map-literal alignment goes
# stale as soon as a longer entry lands beside an existing one.
gofmt:
	./scripts/gofmt_gate.sh --fix

gofmt-check:
	./scripts/gofmt_gate.sh

# Every cheap whole-repo gate, in the order the Lint workflow runs them.
# One target so a local run and CI cannot drift into checking different things,
# and so `scripts/signoff lint` and the workflow share one definition.
#
# Keeps going after a failure and reports the set at the end: ten gates run
# as one job must not hide the seventh failure behind the second.
# The cheap, read-only gates the Lint workflow runs as one step, in parallel
# (`make -j -k lint-fast`): each is seconds of work and independent of the
# others. check-sources and fern-test-cache stay apart: the cache probe appends
# to a source file while it runs, which a concurrent source check would read.
lint-fast: vet gofmt-check fmt-check deadcode actionlint testnames ci-selftest digest-check log-table-check huffman-table-check ast-eq-check net-bench-rows-check deflate-bench-rows-check perf-history-check walkie-emulator-check native-emulator-check fluid-emulator-check runtime-bundle-check

lint-all:
	@status=0; \
	for gate in "go build ./..." "go vet ./..." "$(MAKE) gofmt-check" "$(MAKE) fmt-check" \
	            "$(MAKE) check-sources" "$(MAKE) deadcode" "$(MAKE) actionlint" \
	            "$(MAKE) testnames" "$(MAKE) ci-selftest" "$(MAKE) digest-check" "$(MAKE) log-table-check" \
	            "$(MAKE) huffman-table-check" "$(MAKE) ast-eq-check" "$(MAKE) net-bench-rows-check" "$(MAKE) deflate-bench-rows-check" "$(MAKE) perf-history-check" "$(MAKE) freeze"; do \
		echo "==> $$gate"; \
		if ! sh -c "$$gate"; then echo "FAILED: $$gate"; status=1; fi; \
	done; \
	exit $$status

clean:
	rm -rf bin build
