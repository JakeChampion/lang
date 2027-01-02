package e2ecompiler

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/corpus"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func stripLinesWithPrefix(s, prefix string) string {
	lines := strings.Split(s, "\n")
	out := lines[:0]
	for _, ln := range lines {
		if strings.HasPrefix(ln, prefix) {
			continue
		}
		out = append(out, ln)
	}
	return strings.Join(out, "\n")
}

func TestSelfHostStdTestE2E(t *testing.T) { runSelfHostStdTestX86(t, false) }

func TestSelfHostStdTestE2ETLS(t *testing.T) { runSelfHostStdTestX86(t, true) }

func runSelfHostStdTestX86(t *testing.T, tls bool) {
	gcc, runner := x86_64Tooling(t)
	interpBin := buildLangBinForInterp(t)

	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "drivers/asm_load_run.fern")
	mmc := buildSelfHostBin(t, gcc, dir, "drivers/asm_load_run.fern", "mmc")

	stdlibRoot, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatalf("abs stdlib root: %v", err)
	}

	cases := selfHostStdTestShard(t, selfHostStdTestCases(t, tls))

	t.Run("cases", func(t *testing.T) {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				caseDir := t.TempDir()
				wantOut, wantExit := e2eharness.InterpVerdict(t, interpBin, tc.src)
				if wantFail := tc.name == "synthetic_fail"; (wantExit != 0) != wantFail {
					t.Fatalf("interp exit = %d for %s\n%s", wantExit, tc.name, wantOut)
				}

				asm, err := stdTestOutput(runX86_64Bin(runner, mmc, tc.src, stdlibRoot))
				if err != nil {
					var ee *exec.ExitError
					if errors.As(err, &ee) {
						t.Fatalf("self-host compile failed: %v\n%s", err, ee.Stderr)
					}
					t.Fatalf("self-host compile failed: %v", err)
				}
				if len(asm) == 0 {
					t.Fatal("self-host emitted 0 bytes")
				}
				bin := buildBin(t, gcc, caseDir, tc.name, string(asm))
				rc := runX86_64Bin(runner, bin)
				gotOut, _ := stdTestOutput(rc)
				gotExit := rc.ProcessState.ExitCode()

				if gotExit != wantExit {
					t.Errorf("exit code: self-host %d, interp %d", gotExit, wantExit)
				}
				gotStr := string(gotOut)
				wantStr := string(wantOut)
				if tc.stripPrefix != "" {
					gotStr = stripLinesWithPrefix(gotStr, tc.stripPrefix)
					wantStr = stripLinesWithPrefix(wantStr, tc.stripPrefix)
				}
				if gotStr != wantStr {
					t.Errorf("TAP output mismatch:\n--- self-host ---\n%s\n--- interp ---\n%s", gotStr, wantStr)
				}
			})
		}
	})
}

// Each std/test program, built with -harden, must give the verdict it gives
// in the release build: every test passes and the exit code is 0. Under
// -harden a released block is zero, so a read of released storage that the
// release build does not show gives a failed assertion or a hang here.
//
// The build also has FERN_LEAKCHECK, and each program must end with a
// balanced census: as many frees as allocations and no live bytes. A run that
// leaves through exit() is not checked, because its frames are not unwound.
func TestSelfHostStdTestHarden(t *testing.T) {
	stdTestVerdictUnder(t, "x86-64-linux", "under -harden", []string{"-harden"}, []string{"FERN_LEAKCHECK=1"})
}

// The same check for arm64-linux, where -harden also signs each return
// address and puts a landing pad on each indirect-call target. The programs
// run under qemu-aarch64 on an x86-64 host.
func TestSelfHostStdTestHardenArm64(t *testing.T) {
	stdTestVerdictUnder(t, "arm64-linux", "under -harden", []string{"-harden"}, []string{"FERN_LEAKCHECK=1"})
}

// Each std/test program must give the same verdict when the allocator has
// one integer register, rcx. Each other integer value is then in a frame
// slot, and each read of one goes through a scratch register. An emitter
// that reads an operand to a scratch register that holds a different
// operand gives a crash or a failed assertion here.
func TestSelfHostStdTestFewRegisters(t *testing.T) {
	stdTestVerdictUnder(t, "x86-64-linux", "with FERN_DEBUG_SSA_DENY=16319", nil, []string{"FERN_DEBUG_SSA_DENY=16319"})
}

func stdTestVerdictUnder(t *testing.T, target, what string, flags, env []string) {
	cli := buildSelfHostCLI(t)
	run := func(bin string) *exec.Cmd { return runX86_64Bin(cli.runner, bin) }
	if target == "arm64-linux" {
		_, qemu := arm64Tooling(t)
		run = func(bin string) *exec.Cmd { return runArm64Bin(qemu, bin) }
	}
	cases := selfHostStdTestShard(t, append(selfHostStdTestCases(t, false), selfHostStdTestCases(t, true)...))
	t.Run("cases", func(t *testing.T) {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				bin := filepath.Join(t.TempDir(), tc.name)
				args := append(append([]string{}, flags...), "-target", target, "-o", bin, tc.src, cli.stdlib)
				build := runX86_64Bin(cli.runner, cli.bin, args...)
				build.Env = append(childEnv(), env...)
				var log []byte
				if err := e2eharness.WithBuildMemoryMB(1024, func() (err error) { log, err = build.CombinedOutput(); return }); err != nil {
					t.Fatalf("self-host compile failed: %v\n%s", err, log)
				}
				prog := run(bin)
				var stderr bytes.Buffer
				prog.Stderr = &stderr
				out, _ := stdTestOutput(prog)
				exit := prog.ProcessState.ExitCode()
				if wantFail := tc.name == "synthetic_fail"; (exit != 0) != wantFail {
					t.Errorf("exit code %d %s\n%s", exit, what, out)
				}
				if slices.Contains(env, "FERN_LEAKCHECK=1") {
					checkStdTestCensus(t, stderr.String())
				}
			})
		}
	})
}

// checkStdTestCensus fails the test for a census with an allocation that
// was not freed. A program built with FERN_LEAKCHECK prints the census on
// stderr when it returns from main.
func checkStdTestCensus(t *testing.T, stderr string) {
	t.Helper()
	i := strings.LastIndex(stderr, "leakcheck: allocs=")
	if i < 0 {
		t.Errorf("no leakcheck census on stderr:\n%s", stderr)
		return
	}
	line, _, _ := strings.Cut(stderr[i:], "\n")
	if strings.HasSuffix(line, " from=exit") {
		return
	}
	var allocs, frees, live int64
	if _, err := fmt.Sscanf(line, "leakcheck: allocs=%d frees=%d live_bytes=%d", &allocs, &frees, &live); err != nil {
		t.Errorf("parse %q: %v", line, err)
		return
	}
	if allocs != frees || live != 0 {
		t.Errorf("the program does not free what it allocates: %s", line)
	}
}

// The suites that take more than a minute under the self-host interpreter. The
// interp leg leaves them out so that it fits one job.
var interpSlowStdTests = map[string]bool{
	// Codes longer than 16 bits need an image of thousands of blocks. The encoder smoke of jpeg stays here.
	"jpeg_huffman": true,
	// The suite encodes 160 symbols, one for each version at each level, and takes more than 9 minutes.
	"qr": true,
	// The suite reads a full symbol of each version, and takes more than 3 minutes.
	"qr_decode": true,
	// The suite draws each picture that it scans, and takes more than a minute.
	"qr_scan": true, "barcode_scan": true,
	// The suite draws each picture that it scans, and takes more than 5 minutes.
	"datamatrix_scan": true,
	// The suite draws each picture that it scans, and takes more than a minute.
	"aztec_scan": true, "pdf417_scan": true, "vision_page": true,
	// Layer II has 66 streams and a full mutation campaign. Protected-frame smoke stays here.
	"mp2": true, "mp2_shard1": true, "mp2_shard2": true, "mp2_shard3": true,
	// The full FLAC encoder bank includes 65,535-frame blocks. Small smoke stays here.
	"flac_encoder": true,
	// The full LPC bank searches all 32 orders. Small independent LPC controls stay here.
	"flac_lpc": true,
	// The full CAF corpus includes repeated seeks. Independent trim smoke stays here.
	"caf": true, "caf_shard1": true, "caf_shard2": true, "caf_shard3": true,
	"caf_file": true, "caf_file_shard1": true, "caf_file_shard2": true, "caf_file_shard3": true,
	// The full lossless reference corpus uses compiled gates. Exact ALAC smoke stays here.
	"alac": true,
	// The WavPack corpus completes four cases in 75 seconds. Small exact PCM controls stay here.
	"wavpack": true,
	// Source campaigns repeat the full corpus. The boundary suites stay here.
	"wavpack_input": true, "wavpack_file": true,
	// Full Vorbis PCM and transform corpora use compiled gates. Nonzero smoke stays here.
	"vorbis":      true,
	"vorbis_file": true, "vorbis_input": true, "vorbis_seek": true, "vorbis_seek_view": true, "vorbis_seek_reader": true,
	// Full MP4 corpora exceed a minute. Independent M4A smoke stays here.
	"mp4": true, "mp4_960": true, "mp4_sbr": true,
	// The full M4A ALAC bank uses compiled gates. Its exact integer smoke stays here.
	"mp4_alac": true, "mp4_alac_reader": true,
	// Full AAC corpora exceed a minute. Independent AAC PCM smoke stays here.
	"aac": true, "aac_boundary": true, "aac_crc": true, "aac_pce": true, "aac_960": true, "aac_cce": true, "aac_sbr": true, "aac_ps": true,
	"aac_cce_shard1": true, "aac_cce_shard2": true, "aac_cce_shard3": true,
	// The two conformance files of UAX #9 run each of their cases. The compiled gates run them.
	"bidi": true,
	// The HarfBuzz cases of the scripts shape each word with two fonts, for
	// more than a minute. The compiled gates run them.
	"shape_indic": true, "shape_script": true,
	"brotli": true, "deflate": true,
	"http_h3q": true,
	"hpke":     true, "jpeg2000": true, "jxl_decode": true, "mitigations": true, "noise": true, "wireguard": true, "mldsa": true, "mp3": true, "mp3_input": true, "mp3_file": true, "mp3_seek": true, "opus": true, "opus_band_analysis": true, "opus_encoder": true,
	// Full free-format PCM and seek controls use compiled gates. Independent smoke stays here.
	"mp3_freeformat": true,
	"opus_bands":     true, "opus_celt_encoder": true,
	"opus_celt_frame": true, "opus_celt_prefilter": true, "opus_energy": true,
	// Full PCM corpora use the compiled gates. Independent smoke suites stay here.
	"opus_playback": true, "opus_multistream": true, "opus_file": true, "opus_seek": true, "opus_input": true,
	"opus_packet": true, "opus_pitch_doubling": true,
	"opus_rate": true, "opus_vq": true, "parse_limits": true,
	"pmap": true, "publicsuffix": true, "quic_conn": true, "sim_fetch_h3": true,
	"tls_client": true, "tls_handshake": true, "tls_mozilla": true,
	"tls_server": true, "tls_verify": true, "wycheproof_ed25519": true,
	"wycheproof_x25519": true, "zstd": true,
}

// The self-host interpreter runs each std/test program and must print the same
// TAP stream and exit with the same code as the Go oracle's interpreter.
func TestSelfHostStdTestInterp(t *testing.T) {
	interpBin := buildLangBinForInterp(t)
	cli := e2eharness.SelfHostCLI(t)
	stdlibRoot, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatalf("abs stdlib root: %v", err)
	}
	known := map[string]bool{}
	for _, tc := range append(selfHostStdTestCases(t, false), selfHostStdTestCases(t, true)...) {
		known[tc.name] = true
	}
	for name := range interpSlowStdTests {
		if !known[name] {
			t.Errorf("interpSlowStdTests names %q, which is not a std/test case", name)
		}
	}
	for _, tc := range selfHostStdTestShard(t, selfHostStdTestCases(t, false)) {
		if interpSlowStdTests[tc.name] {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wantOut, wantExit := e2eharness.InterpVerdict(t, interpBin, tc.src)
			cmd := exec.Command(cli, "-stdlib", stdlibRoot, "-interp", tc.src)
			gotOut, runErr := stdTestOutput(cmd)
			if cmd.ProcessState == nil {
				t.Fatalf("the self-host interpreter did not start")
			}
			if gotExit := cmd.ProcessState.ExitCode(); gotExit != wantExit {
				var exitErr *exec.ExitError
				if errors.As(runErr, &exitErr) {
					t.Logf("self-host interpreter stderr:\n%s", exitErr.Stderr)
				}
				t.Errorf("exit code: self-host interp %d, oracle interp %d\n%s", gotExit, wantExit, gotOut)
			}
			gotStr, wantStr := string(gotOut), string(wantOut)
			if tc.stripPrefix != "" {
				gotStr = stripLinesWithPrefix(gotStr, tc.stripPrefix)
				wantStr = stripLinesWithPrefix(wantStr, tc.stripPrefix)
			}
			if gotStr != wantStr {
				if executable, err := os.ReadFile(cli); err != nil {
					t.Logf("read self-host interpreter %s: %v", cli, err)
				} else {
					t.Logf("self-host interpreter %s SHA256 %x", cli, sha256.Sum256(executable))
				}
				t.Errorf("TAP output mismatch:\n--- self-host interp ---\n%s\n--- oracle interp ---\n%s", gotStr, wantStr)
			}
		})
	}
}

// TestSelfHostStdTestOracleVerdicts runs the Go interpreter on each suite of
// the stdlib legs, so that its verdict is in the verdict cache. Each leg asks
// for the same verdict. A CI job runs this test one time, and the legs take
// its verdicts.
func TestSelfHostStdTestOracleVerdicts(t *testing.T) {
	interpBin := buildLangBinForInterp(t)
	cases := selfHostStdTestShard(t, append(selfHostStdTestCases(t, false), selfHostStdTestCases(t, true)...))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out, exit := e2eharness.InterpVerdict(t, interpBin, tc.src)
			if wantFail := tc.name == "synthetic_fail"; (exit != 0) != wantFail {
				t.Fatalf("interp exit = %d for %s\n%s", exit, tc.name, out)
			}
			if tc.name == "sim_fetch_h3" {
				e2eharness.CheckTAPSuite(t, string(out), "std/fetch over HTTP/3")
			}
		})
	}
}

func TestSelfHostStdTestE2EArm64(t *testing.T) { runSelfHostStdTestArm64(t, false) }

func TestSelfHostStdTestE2EArm64TLS(t *testing.T) { runSelfHostStdTestArm64(t, true) }

func runSelfHostStdTestArm64(t *testing.T, tls bool) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	interpBin := buildLangBinForInterp(t)

	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "drivers/asm_load_run.fern")
	mmc := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_load_run.fern", "mmc_arm64")

	stdlibRoot, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatalf("abs stdlib root: %v", err)
	}

	cases := selfHostStdTestShard(t, selfHostStdTestCases(t, tls))
	t.Run("cases", func(t *testing.T) {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				caseDir := t.TempDir()
				wantOut, wantExit := e2eharness.InterpVerdict(t, interpBin, tc.src)
				if wantFail := tc.name == "synthetic_fail"; (wantExit != 0) != wantFail {
					t.Fatalf("interp exit = %d for %s\n%s", wantExit, tc.name, wantOut)
				}

				asm, err := stdTestOutput(runX86_64Bin(x86runner, mmc, tc.src, stdlibRoot, "-target", "arm64-linux"))
				if err != nil {
					var ee *exec.ExitError
					if errors.As(err, &ee) {
						t.Fatalf("self-host compile failed: %v\n%s", err, ee.Stderr)
					}
					t.Fatalf("self-host compile failed: %v", err)
				}
				if len(asm) == 0 {
					t.Fatal("self-host emitted 0 bytes")
				}
				bin := buildBinArm64(t, arm64gcc, caseDir, tc.name, string(asm))
				rc := runArm64Bin(qemu, bin)
				gotOut, _ := stdTestOutput(rc)
				gotExit := rc.ProcessState.ExitCode()

				if gotExit != wantExit {
					t.Errorf("exit code: self-host %d, interp %d", gotExit, wantExit)
				}
				gotStr := string(gotOut)
				wantStr := string(wantOut)
				if tc.stripPrefix != "" {
					gotStr = stripLinesWithPrefix(gotStr, tc.stripPrefix)
					wantStr = stripLinesWithPrefix(wantStr, tc.stripPrefix)
				}
				if gotStr != wantStr {
					t.Errorf("TAP output mismatch:\n--- self-host ---\n%s\n--- interp ---\n%s", gotStr, wantStr)
				}
			})
		}
	})
}

// A case peaks under 430 MB in the interpreter and in the compiler
// (quic_conn, x86-64, 2026-11-04). The weight leaves room for twice that and
// lets a four-core runner hold four cases, which the 5 GB weight did not.
func stdTestOutput(cmd *exec.Cmd) ([]byte, error) {
	var out []byte
	err := e2eharness.WithBuildMemoryMB(1024, func() error {
		var err error
		out, err = cmd.Output()
		return err
	})
	return out, err
}

type selfHostStdTestCase struct {
	name        string
	src         string
	stripPrefix string
}

func selfHostStdTestShard(t *testing.T, cases []selfHostStdTestCase) []selfHostStdTestCase {
	t.Helper()
	weights, err := corpus.ReadWeights(langSrcAbs(t, ".github/stdtest-weights.txt"))
	if err != nil {
		t.Fatal(err)
	}
	selected, err := corpus.ShardByWeight(cases, os.Getenv("FERN_STDTEST_SHARD"), func(tc selfHostStdTestCase) string { return tc.name }, weights)
	if err != nil {
		t.Fatal(err)
	}
	return selected
}

func selfHostStdTestCases(t *testing.T, tls bool) []selfHostStdTestCase {
	t.Helper()
	failing := filepath.Join(t.TempDir(), "synthetic_fail_test.fern")
	failSrc := "import \"std/test\";\n" +
		"function bad(): test.TestOutcome { return test.assert_eq(1, 2); }\n" +
		"function main(): i32 {\n" +
		"    let r: test.TestRunner = test.new(\"synthetic\");\n" +
		"    r = r.it(\"one is two\", bad);\n" +
		"    return r.finish();\n" +
		"}\n"
	if err := os.WriteFile(failing, []byte(failSrc), 0o644); err != nil {
		t.Fatalf("write synthetic: %v", err)
	}

	all := []selfHostStdTestCase{
		{"arithmetic", langSrcAbs(t, "tests/stdlib/arithmetic_test.fern"), ""},
		{"strings", langSrcAbs(t, "tests/stdlib/strings_test.fern"), ""},
		{"string_short_needle", langSrcAbs(t, "tests/stdlib/string_short_needle_test.fern"), ""},
		{"linediff", langSrcAbs(t, "tests/stdlib/linediff_test.fern"), ""},
		{"dns", langSrcAbs(t, "tests/stdlib/dns_test.fern"), ""},
		{"dns_forward", langSrcAbs(t, "tests/stdlib/dns_forward_test.fern"), ""},
		{"fail_fast", langSrcAbs(t, "tests/stdlib/fail_fast_test.fern"), ""},
		{"quiet_mode", langSrcAbs(t, "tests/stdlib/quiet_mode_test.fern"), ""},
		{"skip_and_subsuites", langSrcAbs(t, "tests/stdlib/skip_and_subsuites_test.fern"), ""},
		{"runner_self", langSrcAbs(t, "tests/stdlib/runner_self_test.fern"), ""},
		{"u8", langSrcAbs(t, "tests/stdlib/u8_test.fern"), ""},
		{"u8_traits", langSrcAbs(t, "tests/stdlib/u8_traits_test.fern"), ""},
		{"cmp_helpers", langSrcAbs(t, "tests/stdlib/cmp_helpers_test.fern"), ""},
		{"option_and_set_ops", langSrcAbs(t, "tests/stdlib/option_and_set_ops_test.fern"), ""},
		{"result_assertions", langSrcAbs(t, "tests/stdlib/result_assertions_test.fern"), ""},
		{"fuzz_example", langSrcAbs(t, "tests/stdlib/fuzz_example_test.fern"), ""},
		{"fuzz_corpus", langSrcAbs(t, "tests/stdlib/fuzz_corpus_test.fern"), ""},
		{"fuzz_shrink", langSrcAbs(t, "tests/stdlib/fuzz_shrink_test.fern"), ""},
		{"filesystem_ops", langSrcAbs(t, "tests/stdlib/filesystem_ops_test.fern"), ""},
		{"enum_payload_sort_rc", langSrcAbs(t, "tests/stdlib/enum_payload_sort_rc_test.fern"), ""},
		{"ordmap", langSrcAbs(t, "tests/stdlib/ordmap_test.fern"), ""},
		{"ordset", langSrcAbs(t, "tests/stdlib/ordset_test.fern"), ""},
		{"pmap", langSrcAbs(t, "tests/stdlib/pmap_test.fern"), ""},
		{"pset", langSrcAbs(t, "tests/stdlib/pset_test.fern"), ""},
		{"pvec", langSrcAbs(t, "tests/stdlib/pvec_test.fern"), ""},
		{"cmp_traits", langSrcAbs(t, "tests/stdlib/cmp_traits_test.fern"), ""},
		{"collection_vocabulary", langSrcAbs(t, "tests/stdlib/collection_vocabulary_test.fern"), ""},
		{"publicsuffix", langSrcAbs(t, "tests/stdlib/publicsuffix_test.fern"), ""},
		{"float_math", langSrcAbs(t, "tests/stdlib/float_math_test.fern"), ""},
		{"float_convert", langSrcAbs(t, "tests/stdlib/float_convert_test.fern"), ""},
		{"float_hypot", langSrcAbs(t, "tests/stdlib/float_hypot_test.fern"), ""},
		{"float_round_to", langSrcAbs(t, "tests/stdlib/float_round_to_test.fern"), ""},
		{"float_log2_log10", langSrcAbs(t, "tests/stdlib/float_log2_log10_test.fern"), ""},
		{"float_exp2_exp10", langSrcAbs(t, "tests/stdlib/float_exp2_exp10_test.fern"), ""},
		{"float_recip_copysign_midpoint", langSrcAbs(t, "tests/stdlib/float_recip_copysign_midpoint_test.fern"), ""},
		{"i64_roots", langSrcAbs(t, "tests/stdlib/i64_roots_test.fern"), ""},
		{"i64_intdiv", langSrcAbs(t, "tests/stdlib/i64_intdiv_test.fern"), ""},
		{"int_width_parity", langSrcAbs(t, "tests/stdlib/int_width_parity_test.fern"), ""},
		{"i32_roots_prime", langSrcAbs(t, "tests/stdlib/i32_roots_prime_test.fern"), ""},
		{"u64_roots", langSrcAbs(t, "tests/stdlib/u64_roots_test.fern"), ""},
		{"float_clamp01_absdiff_muladd", langSrcAbs(t, "tests/stdlib/float_clamp01_absdiff_muladd_test.fern"), ""},
		{"float_cbrt_hypot3", langSrcAbs(t, "tests/stdlib/float_cbrt_hypot3_test.fern"), ""},
		{"float_hyperbolic", langSrcAbs(t, "tests/stdlib/float_hyperbolic_test.fern"), ""},
		{"array_stats", langSrcAbs(t, "tests/stdlib/array_stats_test.fern"), ""},
		{"sort_f64", langSrcAbs(t, "tests/stdlib/sort_f64_test.fern"), ""},
		{"array_median_range", langSrcAbs(t, "tests/stdlib/array_median_range_test.fern"), ""},
		{"array_vector", langSrcAbs(t, "tests/stdlib/array_vector_test.fern"), ""},
		{"array_distance_normalize", langSrcAbs(t, "tests/stdlib/array_distance_normalize_test.fern"), ""},
		{"array_product_cumsum", langSrcAbs(t, "tests/stdlib/array_product_cumsum_test.fern"), ""},
		{"array_scale_add", langSrcAbs(t, "tests/stdlib/array_scale_add_test.fern"), ""},
		{"array_cumprod_diff", langSrcAbs(t, "tests/stdlib/array_cumprod_diff_test.fern"), ""},
		{"int_midpoint", langSrcAbs(t, "tests/stdlib/int_midpoint_test.fern"), ""},
		{"uint_midpoint", langSrcAbs(t, "tests/stdlib/uint_midpoint_test.fern"), ""},
		{"u32_roots", langSrcAbs(t, "tests/stdlib/u32_roots_test.fern"), ""},
		{"float_array_strict_sort", langSrcAbs(t, "tests/stdlib/float_array_strict_sort_test.fern"), ""},
		{"lines_log", langSrcAbs(t, "tests/stdlib/lines_log_test.fern"), ""},
		{"assert_at_wider", langSrcAbs(t, "tests/stdlib/assert_at_wider_test.fern"), ""},
		{"array_at_and_f32_range", langSrcAbs(t, "tests/stdlib/array_at_and_f32_range_test.fern"), ""},
		{"f32_math", langSrcAbs(t, "tests/stdlib/f32_math_test.fern"), ""},
		{"map_eq_and_predicates", langSrcAbs(t, "tests/stdlib/map_eq_and_predicates_test.fern"), ""},
		{"derive", langSrcAbs(t, "tests/stdlib/derive_test.fern"), ""},
		{"json_field_eq", langSrcAbs(t, "tests/stdlib/json_field_eq_test.fern"), ""},
		{"header_map_migrated", langSrcAbs(t, "tests/stdlib/header_map_migrated_test.fern"), ""},
		{"http_request_headers_migrated", langSrcAbs(t, "tests/stdlib/http_request_headers_migrated_test.fern"), ""},
		{"http_request_bytes", langSrcAbs(t, "tests/stdlib/http_request_bytes_test.fern"), ""},
		{"http_response_bytes", langSrcAbs(t, "tests/stdlib/http_response_bytes_test.fern"), ""},
		{"http_request_builder", langSrcAbs(t, "tests/stdlib/http_request_builder_test.fern"), ""},
		{"http_respond", langSrcAbs(t, "tests/stdlib/http_respond_test.fern"), ""},
		{"http_router", langSrcAbs(t, "tests/stdlib/http_router_test.fern"), ""},
		{"try_inferred_generic", langSrcAbs(t, "tests/stdlib/try_inferred_generic_test.fern"), ""},
		{"http_json_of", langSrcAbs(t, "tests/stdlib/http_json_of_test.fern"), ""},
		{"http_cors", langSrcAbs(t, "tests/stdlib/http_cors_test.fern"), ""},
		{"http_auth", langSrcAbs(t, "tests/stdlib/http_auth_test.fern"), ""},
		{"http_requestid", langSrcAbs(t, "tests/stdlib/http_requestid_test.fern"), ""},
		{"http_hpack", langSrcAbs(t, "tests/stdlib/http_hpack_test.fern"), ""},
		{"http_qpack", langSrcAbs(t, "tests/stdlib/http_qpack_test.fern"), ""},
		{"http_h3", langSrcAbs(t, "tests/stdlib/http_h3_test.fern"), ""},
		{"http_h3q", langSrcAbs(t, "tests/stdlib/http_h3q_test.fern"), ""},
		{"http_h2_frame", langSrcAbs(t, "tests/stdlib/http_h2_frame_test.fern"), ""},
		{"http_h2", langSrcAbs(t, "tests/stdlib/http_h2_test.fern"), ""},
		{"quic_conn", langSrcAbs(t, "tests/stdlib/quic_conn_test.fern"), ""},
		{"quic_frames", langSrcAbs(t, "tests/stdlib/quic_frames_test.fern"), ""},
		{"ip_packet", langSrcAbs(t, "tests/stdlib/ip_packet_test.fern"), ""},
		{"tcp_conn", langSrcAbs(t, "tests/stdlib/tcp_conn_test.fern"), ""},
		{"quic_packet", langSrcAbs(t, "tests/stdlib/quic_packet_test.fern"), ""},
		{"quic_params", langSrcAbs(t, "tests/stdlib/quic_params_test.fern"), ""},
		{"quic_recovery", langSrcAbs(t, "tests/stdlib/quic_recovery_test.fern"), ""},
		{"quic_streams", langSrcAbs(t, "tests/stdlib/quic_streams_test.fern"), ""},
		{"http_grpc", langSrcAbs(t, "tests/stdlib/http_grpc_test.fern"), ""},
		{"protobuf", langSrcAbs(t, "tests/stdlib/protobuf_test.fern"), ""},
		{"http_cache", langSrcAbs(t, "tests/stdlib/http_cache_test.fern"), ""},
		{"http_static", langSrcAbs(t, "tests/stdlib/http_static_test.fern"), ""},
		{"http_compress", langSrcAbs(t, "tests/stdlib/http_compress_test.fern"), ""},
		{"zip", langSrcAbs(t, "tests/stdlib/zip_test.fern"), ""},
		{"epub", langSrcAbs(t, "tests/stdlib/epub_test.fern"), ""},
		{"zstd", langSrcAbs(t, "tests/stdlib/zstd_test.fern"), ""},
		{"brotli", langSrcAbs(t, "tests/stdlib/brotli_test.fern"), ""},
		{"linear_file", langSrcAbs(t, "tests/stdlib/linear_file_test.fern"), ""},
		{"linear_audio", langSrcAbs(t, "tests/stdlib/linear_audio_test.fern"), ""},
		{"linear_audio_boundary", langSrcAbs(t, "tests/stdlib/linear_audio_boundary_test.fern"), ""},
		{"caf_linear", langSrcAbs(t, "tests/stdlib/caf_linear_test.fern"), ""},
		{"caf_linear_boundary", langSrcAbs(t, "tests/stdlib/caf_linear_boundary_test.fern"), ""},
		{"flac_encoder", langSrcAbs(t, "tests/stdlib/flac_encoder_test.fern"), ""},
		{"flac_encoder_cost", langSrcAbs(t, "tests/stdlib/flac_encoder_cost_test.fern"), ""},
		{"flac_encoder_boundary", langSrcAbs(t, "tests/stdlib/flac_encoder_boundary_test.fern"), ""},
		{"flac_encoder_smoke", langSrcAbs(t, "tests/stdlib/flac_encoder_smoke_test.fern"), ""},
		{"flac_lpc", langSrcAbs(t, "tests/stdlib/flac_lpc_test.fern"), ""},
		{"flac_lpc_smoke", langSrcAbs(t, "tests/stdlib/flac_lpc_smoke_test.fern"), ""},
		{"wav_linear", langSrcAbs(t, "tests/stdlib/wav_linear_test.fern"), ""},
		{"wav_linear_boundary", langSrcAbs(t, "tests/stdlib/wav_linear_boundary_test.fern"), ""},
		{"caf", langSrcAbs(t, "tests/stdlib/caf_test.fern"), ""},
		{"caf_shard1", langSrcAbs(t, "tests/stdlib/caf_shard1_test.fern"), ""},
		{"caf_shard2", langSrcAbs(t, "tests/stdlib/caf_shard2_test.fern"), ""},
		{"caf_shard3", langSrcAbs(t, "tests/stdlib/caf_shard3_test.fern"), ""},
		{"caf_boundary", langSrcAbs(t, "tests/stdlib/caf_boundary_test.fern"), ""},
		{"caf_smoke", langSrcAbs(t, "tests/stdlib/caf_smoke_test.fern"), ""},
		{"caf_file", langSrcAbs(t, "tests/stdlib/caf_file_test.fern"), ""},
		{"caf_file_shard1", langSrcAbs(t, "tests/stdlib/caf_file_shard1_test.fern"), ""},
		{"caf_file_shard2", langSrcAbs(t, "tests/stdlib/caf_file_shard2_test.fern"), ""},
		{"caf_file_shard3", langSrcAbs(t, "tests/stdlib/caf_file_shard3_test.fern"), ""},
		{"caf_file_smoke", langSrcAbs(t, "tests/stdlib/caf_file_smoke_test.fern"), ""},
		{"caf_file_boundary", langSrcAbs(t, "tests/stdlib/caf_file_boundary_test.fern"), ""},
		{"wavpack", langSrcAbs(t, "tests/stdlib/wavpack_test.fern"), ""},
		{"wavpack_boundary", langSrcAbs(t, "tests/stdlib/wavpack_boundary_test.fern"), ""},
		{"wavpack_smoke", langSrcAbs(t, "tests/stdlib/wavpack_smoke_test.fern"), ""},
		{"wavpack_bits", langSrcAbs(t, "tests/stdlib/wavpack_bits_test.fern"), ""},
		{"wavpack_predict", langSrcAbs(t, "tests/stdlib/wavpack_predict_test.fern"), ""},
		{"wavpack_input", langSrcAbs(t, "tests/stdlib/wavpack_input_test.fern"), ""},
		{"wavpack_input_boundary", langSrcAbs(t, "tests/stdlib/wavpack_input_boundary_test.fern"), ""},
		{"wavpack_input_smoke", langSrcAbs(t, "tests/stdlib/wavpack_input_smoke_test.fern"), ""},
		{"wavpack_file", langSrcAbs(t, "tests/stdlib/wavpack_file_test.fern"), ""},
		{"wavpack_file_boundary", langSrcAbs(t, "tests/stdlib/wavpack_file_boundary_test.fern"), ""},
		{"wavpack_file_smoke", langSrcAbs(t, "tests/stdlib/wavpack_file_smoke_test.fern"), ""},
		{"alac", langSrcAbs(t, "tests/stdlib/alac_test.fern"), ""},
		{"alac_boundary", langSrcAbs(t, "tests/stdlib/alac_boundary_test.fern"), ""},
		{"alac_smoke", langSrcAbs(t, "tests/stdlib/alac_smoke_test.fern"), ""},
		{"vorbis_seek", langSrcAbs(t, "tests/stdlib/vorbis_seek_test.fern"), ""},
		{"vorbis_seek_reader", langSrcAbs(t, "tests/stdlib/vorbis_seek_reader_test.fern"), ""},
		{"vorbis_seek_view", langSrcAbs(t, "tests/stdlib/vorbis_seek_view_test.fern"), ""},
		{"vorbis_seek_boundary", langSrcAbs(t, "tests/stdlib/vorbis_seek_boundary_test.fern"), ""},
		{"vorbis_seek_smoke", langSrcAbs(t, "tests/stdlib/vorbis_seek_smoke_test.fern"), ""},
		{"vorbis_file", langSrcAbs(t, "tests/stdlib/vorbis_file_test.fern"), ""},
		{"vorbis_file_boundary", langSrcAbs(t, "tests/stdlib/vorbis_file_boundary_test.fern"), ""},
		{"vorbis_file_smoke", langSrcAbs(t, "tests/stdlib/vorbis_file_smoke_test.fern"), ""},
		{"vorbis_input", langSrcAbs(t, "tests/stdlib/vorbis_input_test.fern"), ""},
		{"vorbis_input_smoke", langSrcAbs(t, "tests/stdlib/vorbis_input_smoke_test.fern"), ""},
		{"vorbis", langSrcAbs(t, "tests/stdlib/vorbis_test.fern"), ""},
		{"vorbis_boundary", langSrcAbs(t, "tests/stdlib/vorbis_boundary_test.fern"), ""},
		{"vorbis_codebook", langSrcAbs(t, "tests/stdlib/vorbis_codebook_test.fern"), ""},
		{"vorbis_kernel", langSrcAbs(t, "tests/stdlib/vorbis_kernel_test.fern"), ""},
		{"vorbis_smoke", langSrcAbs(t, "tests/stdlib/vorbis_smoke_test.fern"), ""},
		{"mp4_alac", langSrcAbs(t, "tests/stdlib/mp4_alac_test.fern"), ""},
		{"mp4_alac_reader", langSrcAbs(t, "tests/stdlib/mp4_alac_reader_test.fern"), ""},
		{"mp4_alac_boundary", langSrcAbs(t, "tests/stdlib/mp4_alac_boundary_test.fern"), ""},
		{"mp4_alac_smoke", langSrcAbs(t, "tests/stdlib/mp4_alac_smoke_test.fern"), ""},
		{"mp4", langSrcAbs(t, "tests/stdlib/mp4_test.fern"), ""},
		{"mp4_960", langSrcAbs(t, "tests/stdlib/mp4_960_test.fern"), ""},
		{"mp4_sbr", langSrcAbs(t, "tests/stdlib/mp4_sbr_test.fern"), ""},
		{"mp4_file", langSrcAbs(t, "tests/stdlib/mp4_file_test.fern"), ""},
		{"mp4_file_boundary", langSrcAbs(t, "tests/stdlib/mp4_file_boundary_test.fern"), ""},
		{"mp4_cursor", langSrcAbs(t, "tests/stdlib/mp4_cursor_test.fern"), ""},
		{"mp4_cursor_boundary", langSrcAbs(t, "tests/stdlib/mp4_cursor_boundary_test.fern"), ""},
		{"mp4_boundary", langSrcAbs(t, "tests/stdlib/mp4_boundary_test.fern"), ""},
		{"mp4_smoke", langSrcAbs(t, "tests/stdlib/mp4_smoke_test.fern"), ""},
		{"aac", langSrcAbs(t, "tests/stdlib/aac_test.fern"), ""},
		{"aac_boundary", langSrcAbs(t, "tests/stdlib/aac_boundary_test.fern"), ""},
		{"aac_crc", langSrcAbs(t, "tests/stdlib/aac_crc_test.fern"), ""},
		{"aac_960", langSrcAbs(t, "tests/stdlib/aac_960_test.fern"), ""},
		{"aac_kernel", langSrcAbs(t, "tests/stdlib/aac_kernel_test.fern"), ""},
		{"aac_pce", langSrcAbs(t, "tests/stdlib/aac_pce_test.fern"), ""},
		{"aac_cce", langSrcAbs(t, "tests/stdlib/aac_cce_test.fern"), ""},
		{"aac_cce_shard1", langSrcAbs(t, "tests/stdlib/aac_cce_shard1_test.fern"), ""},
		{"aac_cce_shard2", langSrcAbs(t, "tests/stdlib/aac_cce_shard2_test.fern"), ""},
		{"aac_cce_shard3", langSrcAbs(t, "tests/stdlib/aac_cce_shard3_test.fern"), ""},
		{"aac_sbr", langSrcAbs(t, "tests/stdlib/aac_sbr_test.fern"), ""},
		{"aac_ps", langSrcAbs(t, "tests/stdlib/aac_ps_test.fern"), ""},
		{"aac_smoke", langSrcAbs(t, "tests/stdlib/aac_smoke_test.fern"), ""},
		{"audio", langSrcAbs(t, "tests/stdlib/audio_test.fern"), ""},
		{"qoa_mutation", langSrcAbs(t, "tests/stdlib/qoa_mutation_test.fern"), ""},
		{"audio_source", langSrcAbs(t, "tests/stdlib/audio_source_test.fern"), ""},
		{"audio_ogg", langSrcAbs(t, "tests/stdlib/audio_ogg_test.fern"), ""},
		{"video", langSrcAbs(t, "tests/stdlib/video_test.fern"), ""},
		{"video_avc", langSrcAbs(t, "tests/stdlib/video_avc_test.fern"), ""},
		{"video_avc_pps", langSrcAbs(t, "tests/stdlib/video_avc_pps_test.fern"), ""},
		{"video_vp9", langSrcAbs(t, "tests/stdlib/video_vp9_test.fern"), ""},
		{"video_av1", langSrcAbs(t, "tests/stdlib/video_av1_test.fern"), ""},
		{"video_av1_sequence", langSrcAbs(t, "tests/stdlib/video_av1_sequence_test.fern"), ""},
		{"video_hevc", langSrcAbs(t, "tests/stdlib/video_hevc_test.fern"), ""},
		{"video_hevc_pps", langSrcAbs(t, "tests/stdlib/video_hevc_pps_test.fern"), ""},
		{"video_vp9_packet", langSrcAbs(t, "tests/stdlib/video_vp9_packet_test.fern"), ""},
		{"video_qtrle_mov", langSrcAbs(t, "tests/stdlib/video_qtrle_mov_test.fern"), ""},
		{"video_annex_b", langSrcAbs(t, "tests/stdlib/video_annex_b_test.fern"), ""},
		{"video_annex_b_input", langSrcAbs(t, "tests/stdlib/video_annex_b_input_test.fern"), ""},
		{"video_annex_b_input_boundary", langSrcAbs(t, "tests/stdlib/video_annex_b_input_boundary_test.fern"), ""},
		{"video_mp4_av1", langSrcAbs(t, "tests/stdlib/video_mp4_av1_test.fern"), ""},
		{"video_mp4_vp9", langSrcAbs(t, "tests/stdlib/video_mp4_vp9_test.fern"), ""},
		{"video_mp4", langSrcAbs(t, "tests/stdlib/video_mp4_test.fern"), ""},
		{"video_mp4_boundary", langSrcAbs(t, "tests/stdlib/video_mp4_boundary_test.fern"), ""},
		{"video_mp4_file", langSrcAbs(t, "tests/stdlib/video_mp4_file_test.fern"), ""},
		{"video_mp4_file_boundary", langSrcAbs(t, "tests/stdlib/video_mp4_file_boundary_test.fern"), ""},
		{"video_ivf_input", langSrcAbs(t, "tests/stdlib/video_ivf_input_test.fern"), ""},
		{"video_ivf_input_boundary", langSrcAbs(t, "tests/stdlib/video_ivf_input_boundary_test.fern"), ""},
		{"android_player", langSrcAbs(t, "tests/stdlib/android_player_test.fern"), ""},
		{"android_exoplayer", langSrcAbs(t, "tests/stdlib/android_exoplayer_test.fern"), ""},
		{"android_noisy", langSrcAbs(t, "tests/stdlib/android_noisy_test.fern"), ""},
		{"android_wallpaper", langSrcAbs(t, "tests/stdlib/android_wallpaper_test.fern"), ""},
		{"android_p2p", langSrcAbs(t, "tests/stdlib/android_p2p_test.fern"), ""},
		{"android_icons", langSrcAbs(t, "tests/stdlib/android_icons_test.fern"), ""},
		{"android_ime", langSrcAbs(t, "tests/stdlib/android_ime_test.fern"), ""},
		{"android_tile", langSrcAbs(t, "tests/stdlib/android_tile_test.fern"), ""},
		{"android_hce", langSrcAbs(t, "tests/stdlib/android_hce_test.fern"), ""},
		{"android_intents", langSrcAbs(t, "tests/stdlib/android_intents_test.fern"), ""},
		{"android_video_policy", langSrcAbs(t, "tests/stdlib/android_video_policy_test.fern"), ""},
		{"video_audio_clock", langSrcAbs(t, "tests/stdlib/video_audio_clock_test.fern"), ""},
		{"android_video_source", langSrcAbs(t, "tests/stdlib/android_video_source_test.fern"), ""},
		{"android_content_read", langSrcAbs(t, "tests/android/video/content_read_test.fern"), ""},
		{"android_pcm_fit", langSrcAbs(t, "tests/android/video/pcm_fit_test.fern"), ""},
		{"mp3", langSrcAbs(t, "tests/stdlib/mp3_test.fern"), ""},
		{"mp3_bits", langSrcAbs(t, "tests/stdlib/mp3_bits_test.fern"), ""},
		{"mp3_encoder", langSrcAbs(t, "tests/stdlib/mp3_encoder_test.fern"), ""},
		{"mp2", langSrcAbs(t, "tests/stdlib/mp2_test.fern"), ""},
		{"mp2_shard1", langSrcAbs(t, "tests/stdlib/mp2_shard1_test.fern"), ""},
		{"mp2_shard2", langSrcAbs(t, "tests/stdlib/mp2_shard2_test.fern"), ""},
		{"mp2_shard3", langSrcAbs(t, "tests/stdlib/mp2_shard3_test.fern"), ""},
		{"mp1", langSrcAbs(t, "tests/stdlib/mp1_test.fern"), ""},
		{"mp2_boundary", langSrcAbs(t, "tests/stdlib/mp2_boundary_test.fern"), ""},
		{"mp2_smoke", langSrcAbs(t, "tests/stdlib/mp2_smoke_test.fern"), ""},
		{"mpeg12_freeformat", langSrcAbs(t, "tests/stdlib/mpeg12_freeformat_test.fern"), ""},
		{"mp3_freeformat", langSrcAbs(t, "tests/stdlib/mp3_freeformat_test.fern"), ""},
		{"mp3_freeformat_boundary", langSrcAbs(t, "tests/stdlib/mp3_freeformat_boundary_test.fern"), ""},
		{"mp3_freeformat_smoke", langSrcAbs(t, "tests/stdlib/mp3_freeformat_smoke_test.fern"), ""},
		{"mp3_file", langSrcAbs(t, "tests/stdlib/mp3_file_test.fern"), ""},
		{"mp3_file_smoke", langSrcAbs(t, "tests/stdlib/mp3_file_smoke_test.fern"), ""},
		{"mp3_input", langSrcAbs(t, "tests/stdlib/mp3_input_test.fern"), ""},
		{"mp3_input_smoke", langSrcAbs(t, "tests/stdlib/mp3_input_smoke_test.fern"), ""},
		{"mp3_seek", langSrcAbs(t, "tests/stdlib/mp3_seek_test.fern"), ""},
		{"mp3_seek_smoke", langSrcAbs(t, "tests/stdlib/mp3_seek_smoke_test.fern"), ""},
		{"flac_file", langSrcAbs(t, "tests/stdlib/flac_file_test.fern"), ""},
		{"audio_tags", langSrcAbs(t, "tests/stdlib/audio_tags_test.fern"), ""},
		{"audio_eq", langSrcAbs(t, "tests/stdlib/audio_eq_test.fern"), ""},
		{"ai_chat", langSrcAbs(t, "tests/stdlib/ai_chat_test.fern"), ""},
		{"ai_sample", langSrcAbs(t, "tests/stdlib/ai_sample_test.fern"), ""},
		{"ai_picture", langSrcAbs(t, "tests/stdlib/ai_picture_test.fern"), ""},
		{"ai_scene", langSrcAbs(t, "tests/stdlib/ai_scene_test.fern"), ""},
		{"ai_clip", langSrcAbs(t, "tests/stdlib/ai_clip_test.fern"), ""},
		{"ai_gguf", langSrcAbs(t, "tests/stdlib/ai_gguf_test.fern"), ""},
		{"ai_install", langSrcAbs(t, "tests/stdlib/ai_install_test.fern"), ""},
		{"ai_decoder", langSrcAbs(t, "tests/stdlib/ai_decoder_test.fern"), ""},
		{"ai_files", langSrcAbs(t, "tests/stdlib/ai_files_test.fern"), ""},
		{"ai_generate", langSrcAbs(t, "tests/stdlib/ai_generate_test.fern"), ""},
		{"ai_safetensors", langSrcAbs(t, "tests/stdlib/ai_safetensors_test.fern"), ""},
		{"ai_tensor", langSrcAbs(t, "tests/stdlib/ai_tensor_test.fern"), ""},
		{"ai_tokenizer", langSrcAbs(t, "tests/stdlib/ai_tokenizer_test.fern"), ""},
		{"audio_spectrum", langSrcAbs(t, "tests/stdlib/audio_spectrum_test.fern"), ""},
		{"audio_tempo", langSrcAbs(t, "tests/stdlib/audio_tempo_test.fern"), ""},
		{"flac_file_smoke", langSrcAbs(t, "tests/stdlib/flac_file_smoke_test.fern"), ""},
		{"flac_input", langSrcAbs(t, "tests/stdlib/flac_input_test.fern"), ""},
		{"flac_input_smoke", langSrcAbs(t, "tests/stdlib/flac_input_smoke_test.fern"), ""},
		{"flac_seek", langSrcAbs(t, "tests/stdlib/flac_seek_test.fern"), ""},
		{"opus", langSrcAbs(t, "tests/stdlib/opus_test.fern"), ""},
		{"opus_encoder", langSrcAbs(t, "tests/stdlib/opus_encoder_test.fern"), ""},
		{"opus_range", langSrcAbs(t, "tests/stdlib/opus_range_test.fern"), ""},
		{"opus_silk_math", langSrcAbs(t, "tests/stdlib/opus_silk_math_test.fern"), ""},
		{"opus_silk_predict", langSrcAbs(t, "tests/stdlib/opus_silk_predict_test.fern"), ""},
		{"opus_silk_entropy", langSrcAbs(t, "tests/stdlib/opus_silk_entropy_test.fern"), ""},
		{"opus_silk", langSrcAbs(t, "tests/stdlib/opus_silk_test.fern"), ""},
		{"opus_silk_resample", langSrcAbs(t, "tests/stdlib/opus_silk_resample_test.fern"), ""},
		{"opus_silk_output", langSrcAbs(t, "tests/stdlib/opus_silk_output_test.fern"), ""},
		{"opus_silk_loss", langSrcAbs(t, "tests/stdlib/opus_silk_loss_test.fern"), ""},
		{"opus_silk_recovery", langSrcAbs(t, "tests/stdlib/opus_silk_recovery_test.fern"), ""},
		{"opus_silk_fec", langSrcAbs(t, "tests/stdlib/opus_silk_fec_test.fern"), ""},
		{"opus_playback", langSrcAbs(t, "tests/stdlib/opus_playback_test.fern"), ""},
		{"opus_pvq", langSrcAbs(t, "tests/stdlib/opus_pvq_test.fern"), ""},
		{"opus_rate", langSrcAbs(t, "tests/stdlib/opus_rate_test.fern"), ""},
		{"opus_energy", langSrcAbs(t, "tests/stdlib/opus_energy_test.fern"), ""},
		{"opus_vq", langSrcAbs(t, "tests/stdlib/opus_vq_test.fern"), ""},
		{"opus_bands", langSrcAbs(t, "tests/stdlib/opus_bands_test.fern"), ""},
		{"opus_band_analysis", langSrcAbs(t, "tests/stdlib/opus_band_analysis_test.fern"), ""},
		{"opus_mdct", langSrcAbs(t, "tests/stdlib/opus_mdct_test.fern"), ""},
		{"opus_celt", langSrcAbs(t, "tests/stdlib/opus_celt_test.fern"), ""},
		{"opus_celt_encoder", langSrcAbs(t, "tests/stdlib/opus_celt_encoder_test.fern"), ""},
		{"opus_celt_prefilter", langSrcAbs(t, "tests/stdlib/opus_celt_prefilter_test.fern"), ""},
		{"opus_celt_frame", langSrcAbs(t, "tests/stdlib/opus_celt_frame_test.fern"), ""},
		{"opus_packet", langSrcAbs(t, "tests/stdlib/opus_packet_test.fern"), ""},
		{"opus_delimited", langSrcAbs(t, "tests/stdlib/opus_delimited_test.fern"), ""},
		{"opus_headers", langSrcAbs(t, "tests/stdlib/opus_headers_test.fern"), ""},
		{"opus_multistream", langSrcAbs(t, "tests/stdlib/opus_multistream_test.fern"), ""},
		{"opus_multistream_smoke", langSrcAbs(t, "tests/stdlib/opus_multistream_smoke_test.fern"), ""},
		{"opus_file", langSrcAbs(t, "tests/stdlib/opus_file_test.fern"), ""},
		{"opus_file_smoke", langSrcAbs(t, "tests/stdlib/opus_file_smoke_test.fern"), ""},
		{"opus_seek", langSrcAbs(t, "tests/stdlib/opus_seek_test.fern"), ""},
		{"opus_seek_smoke", langSrcAbs(t, "tests/stdlib/opus_seek_smoke_test.fern"), ""},
		{"opus_input", langSrcAbs(t, "tests/stdlib/opus_input_test.fern"), ""},
		{"opus_input_smoke", langSrcAbs(t, "tests/stdlib/opus_input_smoke_test.fern"), ""},
		{"opus_timing", langSrcAbs(t, "tests/stdlib/opus_timing_test.fern"), ""},
		{"opus_pitch", langSrcAbs(t, "tests/stdlib/opus_pitch_test.fern"), ""},
		{"opus_pitch_doubling", langSrcAbs(t, "tests/stdlib/opus_pitch_doubling_test.fern"), ""},
		{"net_broadcast", langSrcAbs(t, "tests/stdlib/net_broadcast_test.fern"), ""},
		{"net_multicast", langSrcAbs(t, "tests/stdlib/net_multicast_test.fern"), ""},
		{"mdns", langSrcAbs(t, "tests/stdlib/mdns_test.fern"), ""},
		{"mdns_net", langSrcAbs(t, "tests/stdlib/mdns_net_test.fern"), ""},
		{"android_draw", langSrcAbs(t, "tests/stdlib/android_draw_test.fern"), ""},
		{"android_motion", langSrcAbs(t, "tests/stdlib/android_motion_test.fern"), ""},
		{"android_trace", langSrcAbs(t, "tests/stdlib/android_trace_test.fern"), ""},
		{"android_sensors", langSrcAbs(t, "tests/stdlib/android_sensors_test.fern"), ""},
		{"android_thermal", langSrcAbs(t, "tests/stdlib/android_thermal_test.fern"), ""},
		{"android_handles", langSrcAbs(t, "tests/stdlib/android_handles_test.fern"), ""},
		{"android_fonts", langSrcAbs(t, "tests/stdlib/android_fonts_test.fern"), ""},
		{"jni_bind", langSrcAbs(t, "tests/stdlib/jni_bind_test.fern"), ""},
		{"android_testkit", langSrcAbs(t, "tests/stdlib/android_testkit_test.fern"), ""},
		{"android_text", langSrcAbs(t, "tests/stdlib/android_text_test.fern"), ""},
		{"android_ui_scene", langSrcAbs(t, "tests/stdlib/android_ui_scene_test.fern"), ""},
		{"android_ui", langSrcAbs(t, "tests/stdlib/android_ui_test.fern"), ""},
		{"jpeg", langSrcAbs(t, "tests/stdlib/jpeg_test.fern"), ""},
		{"jpeg_huffman", langSrcAbs(t, "tests/stdlib/jpeg_huffman_test.fern"), ""},
		{"qoi", langSrcAbs(t, "tests/stdlib/qoi_test.fern"), ""},
		{"etc2", langSrcAbs(t, "tests/stdlib/etc2_test.fern"), ""},
		{"qr", langSrcAbs(t, "tests/stdlib/qr_test.fern"), ""},
		{"qr_decode", langSrcAbs(t, "tests/stdlib/qr_decode_test.fern"), ""},
		{"datamatrix", langSrcAbs(t, "tests/stdlib/datamatrix_test.fern"), ""},
		{"datamatrix_scan", langSrcAbs(t, "tests/stdlib/datamatrix_scan_test.fern"), ""},
		{"aztec", langSrcAbs(t, "tests/stdlib/aztec_test.fern"), ""},
		{"aztec_scan", langSrcAbs(t, "tests/stdlib/aztec_scan_test.fern"), ""},
		{"pdf", langSrcAbs(t, "tests/stdlib/pdf_test.fern"), ""},
		{"pdf_cmap", langSrcAbs(t, "tests/stdlib/pdf_cmap_test.fern"), ""},
		{"pdf_field", langSrcAbs(t, "tests/stdlib/pdf_field_test.fern"), ""},
		{"pdf_font", langSrcAbs(t, "tests/stdlib/pdf_font_test.fern"), ""},
		{"pdf_func", langSrcAbs(t, "tests/stdlib/pdf_func_test.fern"), ""},
		{"pdf_read", langSrcAbs(t, "tests/stdlib/pdf_read_test.fern"), ""},
		{"pdf_encrypted", langSrcAbs(t, "tests/stdlib/pdf_encrypted_test.fern"), ""},
		{"pdf_render", langSrcAbs(t, "tests/stdlib/pdf_render_test.fern"), ""},
		{"pdf_render_image", langSrcAbs(t, "tests/stdlib/pdf_render_image_test.fern"), ""},
		{"pdf_render_jpx", langSrcAbs(t, "tests/stdlib/pdf_render_jpx_test.fern"), ""},
		{"pdf_render_text", langSrcAbs(t, "tests/stdlib/pdf_render_text_test.fern"), ""},
		{"pdf_text", langSrcAbs(t, "tests/stdlib/pdf_text_test.fern"), ""},
		{"svg", langSrcAbs(t, "tests/stdlib/svg_test.fern"), ""},
		{"pdf417", langSrcAbs(t, "tests/stdlib/pdf417_test.fern"), ""},
		{"pdf417_scan", langSrcAbs(t, "tests/stdlib/pdf417_scan_test.fern"), ""},
		{"qr_scan", langSrcAbs(t, "tests/stdlib/qr_scan_test.fern"), ""},
		{"barcode", langSrcAbs(t, "tests/stdlib/barcode_test.fern"), ""},
		{"barcode_scan", langSrcAbs(t, "tests/stdlib/barcode_scan_test.fern"), ""},
		{"vision", langSrcAbs(t, "tests/stdlib/vision_test.fern"), ""},
		{"vision_page", langSrcAbs(t, "tests/stdlib/vision_page_test.fern"), ""},
		{"gif", langSrcAbs(t, "tests/stdlib/gif_test.fern"), ""},
		{"exif", langSrcAbs(t, "tests/stdlib/exif_test.fern"), ""},
		{"fax", langSrcAbs(t, "tests/stdlib/fax_test.fern"), ""},
		{"jbig2", langSrcAbs(t, "tests/stdlib/jbig2_test.fern"), ""},
		{"jpeg2000", langSrcAbs(t, "tests/stdlib/jpeg2000_test.fern"), ""},
		{"icc", langSrcAbs(t, "tests/stdlib/icc_test.fern"), ""},
		{"webp", langSrcAbs(t, "tests/stdlib/webp_test.fern"), ""},
		{"png_animation", langSrcAbs(t, "tests/stdlib/png_animation_test.fern"), ""},
		{"png_decode", langSrcAbs(t, "tests/stdlib/png_decode_test.fern"), ""},
		{"jxl", langSrcAbs(t, "tests/stdlib/jxl_test.fern"), ""},
		{"mvt", langSrcAbs(t, "tests/stdlib/mvt_test.fern"), ""},
		{"pmtiles", langSrcAbs(t, "tests/stdlib/pmtiles_test.fern"), ""},
		{"tessellate", langSrcAbs(t, "tests/stdlib/tessellate_test.fern"), ""},
		{"jxl_decode", langSrcAbs(t, "tests/stdlib/jxl_decode_test.fern"), ""},
		{"truetype", langSrcAbs(t, "tests/stdlib/truetype_test.fern"), ""},
		{"vector", langSrcAbs(t, "tests/stdlib/vector_test.fern"), ""},
		{"truetype_var", langSrcAbs(t, "tests/stdlib/truetype_var_test.fern"), ""},
		{"truetype_cff", langSrcAbs(t, "tests/stdlib/truetype_cff_test.fern"), ""},
		{"truetype_origin", langSrcAbs(t, "tests/stdlib/truetype_origin_test.fern"), ""},
		{"cff_program", langSrcAbs(t, "tests/stdlib/cff_program_test.fern"), ""},
		{"type1", langSrcAbs(t, "tests/stdlib/type1_test.fern"), ""},
		{"truetype_program", langSrcAbs(t, "tests/stdlib/truetype_program_test.fern"), ""},
		{"shape", langSrcAbs(t, "tests/stdlib/shape_test.fern"), ""},
		{"shape_indic", langSrcAbs(t, "tests/stdlib/shape_indic_test.fern"), ""},
		{"shape_script", langSrcAbs(t, "tests/stdlib/shape_script_test.fern"), ""},
		{"shape_vertical", langSrcAbs(t, "tests/stdlib/shape_vertical_test.fern"), ""},
		{"truetype_color", langSrcAbs(t, "tests/stdlib/truetype_color_test.fern"), ""},
		{"truetype_bitmap", langSrcAbs(t, "tests/stdlib/truetype_bitmap_test.fern"), ""},
		{"android_property", langSrcAbs(t, "tests/stdlib/android_property_test.fern"), ""},
		{"android_attestation", langSrcAbs(t, "tests/stdlib/android_attestation_test.fern"), ""},
		{"http_forwarded", langSrcAbs(t, "tests/stdlib/http_forwarded_test.fern"), ""},
		{"http_trace", langSrcAbs(t, "tests/stdlib/http_trace_test.fern"), ""},
		{"metrics", langSrcAbs(t, "tests/stdlib/metrics_test.fern"), ""},
		{"http_accesslog", langSrcAbs(t, "tests/stdlib/http_accesslog_test.fern"), ""},
		{"http_cookie", langSrcAbs(t, "tests/stdlib/http_cookie_test.fern"), ""},
		{"http_form", langSrcAbs(t, "tests/stdlib/http_form_test.fern"), ""},
		{"http_multipart", langSrcAbs(t, "tests/stdlib/http_multipart_test.fern"), ""},
		{"http_sse", langSrcAbs(t, "tests/stdlib/http_sse_test.fern"), ""},
		{"http_websocket", langSrcAbs(t, "tests/stdlib/http_websocket_test.fern"), ""},
		{"mock_platform_canned", langSrcAbs(t, "tests/stdlib/mock_platform_canned_test.fern"), ""},
		{"sim_fetch", langSrcAbs(t, "tests/stdlib/sim_fetch_test.fern"), ""},
		{"sim_fetch_h3", langSrcAbs(t, "tests/stdlib/sim_fetch_h3_test.fern"), ""},
		{"sim_platform", langSrcAbs(t, "tests/stdlib/sim_platform_test.fern"), ""},
		{"async_combinators", langSrcAbs(t, "tests/stdlib/async_combinators_test.fern"), ""},
		{"http_body", langSrcAbs(t, "tests/stdlib/http_body_test.fern"), ""},
		{"http_request_body_stream", langSrcAbs(t, "tests/stdlib/http_request_body_stream_test.fern"), ""},
		{"http_body_json", langSrcAbs(t, "tests/stdlib/http_body_json_test.fern"), ""},
		{"http_chunk_decoder", langSrcAbs(t, "tests/stdlib/http_chunk_decoder_test.fern"), ""},
		{"http_response_headers_migrated", langSrcAbs(t, "tests/stdlib/http_response_headers_migrated_test.fern"), ""},
		{"string_prelude_migrated", langSrcAbs(t, "tests/stdlib/string_prelude_migrated_test.fern"), ""},
		{"runner_bench", langSrcAbs(t, "tests/stdlib/runner_bench_test.fern"), "# bench "},
		{"bench_module", langSrcAbs(t, "tests/stdlib/bench_test.fern"), "# Suite: std/bench harness"},
		{"rel_tol_and_ms_bench", langSrcAbs(t, "tests/stdlib/rel_tol_and_ms_bench_test.fern"), "# bench "},
		{"batch8", langSrcAbs(t, "tests/stdlib/batch8_test.fern"), "# golden file bootstrapped at "},
		{"process_assertions", langSrcAbs(t, "tests/stdlib/process_assertions_test.fern"), ""},
		{"process_output_shortcuts", langSrcAbs(t, "tests/stdlib/process_output_shortcuts_test.fern"), ""},
		{"fern_binary_e2e", langSrcAbs(t, "tests/stdlib/fern_binary_e2e_test.fern"), ""},
		{"sort_wider", langSrcAbs(t, "tests/stdlib/sort_wider_test.fern"), ""},
		{"array_reductions", langSrcAbs(t, "tests/stdlib/array_reductions_test.fern"), ""},
		{"array_structural_verbs", langSrcAbs(t, "tests/stdlib/array_structural_verbs_test.fern"), ""},
		{"log", langSrcAbs(t, "tests/stdlib/log_test.fern"), ""},
		{"wide_numerics", langSrcAbs(t, "tests/stdlib/wide_numerics_test.fern"), ""},
		{"wider_array_contains_count", langSrcAbs(t, "tests/stdlib/wider_array_contains_count_test.fern"), ""},
		{"sorted_unique_range", langSrcAbs(t, "tests/stdlib/sorted_unique_range_test.fern"), ""},
		{"all_substring_array", langSrcAbs(t, "tests/stdlib/all_substring_array_test.fern"), ""},
		{"array_prefix_suffix_subseq", langSrcAbs(t, "tests/stdlib/array_prefix_suffix_subseq_test.fern"), ""},
		{"batch7", langSrcAbs(t, "tests/stdlib/batch7_test.fern"), ""},
		{"io_buffered", langSrcAbs(t, "tests/stdlib/io_buffered_test.fern"), ""},
		{"io_read_up_to", langSrcAbs(t, "tests/stdlib/io_read_up_to_test.fern"), ""},
		{"io_traits", langSrcAbs(t, "tests/stdlib/io_traits_test.fern"), ""},
		{"kv", langSrcAbs(t, "tests/stdlib/kv_test.fern"), ""},
		{"bidi", langSrcAbs(t, "tests/stdlib/bidi_test.fern"), ""},
		{"hyphen", langSrcAbs(t, "tests/stdlib/hyphen_test.fern"), ""},
		{"paragraph", langSrcAbs(t, "tests/stdlib/paragraph_test.fern"), ""},
		{"linebreak", langSrcAbs(t, "tests/stdlib/linebreak_test.fern"), ""},
		{"typeset", langSrcAbs(t, "tests/stdlib/typeset_test.fern"), ""},
		{"i18n", langSrcAbs(t, "tests/stdlib/i18n_test.fern"), ""},
		{"iter", langSrcAbs(t, "tests/stdlib/iter_test.fern"), ""},
		{"ci_string_and_log_kv", langSrcAbs(t, "tests/stdlib/ci_string_and_log_kv_test.fern"), ""},
		{"env_unreachable", langSrcAbs(t, "tests/stdlib/env_unreachable_test.fern"), ""},
		{"file_lines_and_timestamp", langSrcAbs(t, "tests/stdlib/file_lines_and_timestamp_test.fern"), ""},
		{"f64_special", langSrcAbs(t, "tests/stdlib/f64_special_test.fern"), ""},
		{"float", langSrcAbs(t, "tests/stdlib/float_test.fern"), ""},
		{"helpers", langSrcAbs(t, "tests/stdlib/helpers_test.fern"), ""},
		{"json_detail", langSrcAbs(t, "tests/stdlib/json_detail_test.fern"), ""},
		{"json_parse_at", langSrcAbs(t, "tests/stdlib/json_parse_at_test.fern"), ""},
		{"json_value_ownership", langSrcAbs(t, "tests/stdlib/json_value_ownership_test.fern"), ""},
		{"one_of_none_of", langSrcAbs(t, "tests/stdlib/one_of_none_of_test.fern"), ""},
		{"set_eq", langSrcAbs(t, "tests/stdlib/set_eq_test.fern"), ""},
		{"string_count_and_dir_listing", langSrcAbs(t, "tests/stdlib/string_count_and_dir_listing_test.fern"), ""},
		{"timing", langSrcAbs(t, "tests/stdlib/timing_test.fern"), ""},
		{"unions_migrated", langSrcAbs(t, "tests/stdlib/unions_migrated_test.fern"), ""},
		{"math", langSrcAbs(t, "tests/stdlib/math_test.fern"), ""},
		{"path", langSrcAbs(t, "tests/stdlib/path_test.fern"), ""},
		{"hex", langSrcAbs(t, "tests/stdlib/hex_test.fern"), ""},
		{"builder", langSrcAbs(t, "tests/stdlib/builder_test.fern"), ""},
		{"base64", langSrcAbs(t, "tests/stdlib/base64_test.fern"), ""},
		{"url", langSrcAbs(t, "tests/stdlib/url_test.fern"), ""},
		{"deflate", langSrcAbs(t, "tests/stdlib/deflate_test.fern"), ""},
		{"net", langSrcAbs(t, "tests/stdlib/net_test.fern"), ""},
		{"fetch_proxy", langSrcAbs(t, "tests/stdlib/fetch_proxy_test.fern"), ""},
		{"fetch_pool", langSrcAbs(t, "tests/stdlib/fetch_pool_test.fern"), ""},
		{"cli", langSrcAbs(t, "tests/stdlib/cli_test.fern"), ""},
		{"constmap", langSrcAbs(t, "tests/stdlib/constmap_test.fern"), ""},
		{"envflag", langSrcAbs(t, "tests/stdlib/envflag_test.fern"), ""},
		{"format", langSrcAbs(t, "tests/stdlib/format_test.fern"), ""},
		{"css", langSrcAbs(t, "tests/stdlib/css_test.fern"), ""},
		{"css_cascade", langSrcAbs(t, "tests/stdlib/css_cascade_test.fern"), ""},
		{"css_values", langSrcAbs(t, "tests/stdlib/css_values_test.fern"), ""},
		{"css_style", langSrcAbs(t, "tests/stdlib/css_style_test.fern"), ""},
		{"epub_flow", langSrcAbs(t, "tests/stdlib/epub_flow_test.fern"), ""},
		{"epub_page", langSrcAbs(t, "tests/stdlib/epub_page_test.fern"), ""},
		{"epub_fixed", langSrcAbs(t, "tests/stdlib/epub_fixed_test.fern"), ""},
		{"csv", langSrcAbs(t, "tests/stdlib/csv_test.fern"), ""},
		{"int", langSrcAbs(t, "tests/stdlib/int_test.fern"), ""},
		{"i32", langSrcAbs(t, "tests/stdlib/i32_test.fern"), ""},
		{"i32_bit_arith", langSrcAbs(t, "tests/stdlib/i32_bit_arith_test.fern"), ""},
		{"i32_to_string_radix", langSrcAbs(t, "tests/stdlib/i32_to_string_radix_test.fern"), ""},
		{"i32_bit_length", langSrcAbs(t, "tests/stdlib/i32_bit_length_test.fern"), ""},
		{"i64", langSrcAbs(t, "tests/stdlib/i64_test.fern"), ""},
		{"i64_range", langSrcAbs(t, "tests/stdlib/i64_range_test.fern"), ""},
		{"i64_bit_ops", langSrcAbs(t, "tests/stdlib/i64_bit_ops_test.fern"), ""},
		{"i64_to_string_radix", langSrcAbs(t, "tests/stdlib/i64_to_string_radix_test.fern"), ""},
		{"u64", langSrcAbs(t, "tests/stdlib/u64_test.fern"), ""},
		{"uuid", langSrcAbs(t, "tests/stdlib/uuid_test.fern"), ""},
		{"woff", langSrcAbs(t, "tests/stdlib/woff_test.fern"), ""},
		{"xml", langSrcAbs(t, "tests/stdlib/xml_test.fern"), ""},
		{"json_roundtrip", langSrcAbs(t, "tests/stdlib/json_roundtrip_test.fern"), ""},
		{"json_pointer", langSrcAbs(t, "tests/stdlib/json_pointer_test.fern"), ""},
		{"json_object", langSrcAbs(t, "tests/stdlib/json_object_test.fern"), ""},
		{"json_document", langSrcAbs(t, "tests/stdlib/json_document_test.fern"), ""},
		{"reedsolomon", langSrcAbs(t, "tests/stdlib/reedsolomon_test.fern"), ""},
		{"regex", langSrcAbs(t, "tests/stdlib/regex_test.fern"), ""},
		{"regex_syntax", langSrcAbs(t, "tests/stdlib/regex_syntax_test.fern"), ""},
		{"pcre", langSrcAbs(t, "tests/stdlib/pcre_test.fern"), ""},
		{"encoding", langSrcAbs(t, "tests/stdlib/encoding_test.fern"), ""},
		{"compress", langSrcAbs(t, "tests/stdlib/compress_test.fern"), ""},
		{"array_combinators", langSrcAbs(t, "tests/stdlib/array_combinators_test.fern"), ""},
		{"array_hof", langSrcAbs(t, "tests/stdlib/array_hof_test.fern"), ""},
		{"array_accessors", langSrcAbs(t, "tests/stdlib/array_accessors_test.fern"), ""},
		{"array_dedup", langSrcAbs(t, "tests/stdlib/array_dedup_test.fern"), ""},
		{"array_binary_search", langSrcAbs(t, "tests/stdlib/array_binary_search_test.fern"), ""},
		{"array_min_max_index", langSrcAbs(t, "tests/stdlib/array_min_max_index_test.fern"), ""},
		{"array_all_equal", langSrcAbs(t, "tests/stdlib/array_all_equal_test.fern"), ""},
		{"array_method_surface", langSrcAbs(t, "tests/stdlib/array_method_surface_test.fern"), ""},
		{"array_none", langSrcAbs(t, "tests/stdlib/array_none_test.fern"), ""},
		{"array_rotate", langSrcAbs(t, "tests/stdlib/array_rotate_test.fern"), ""},
		{"array_count_sum_by", langSrcAbs(t, "tests/stdlib/array_count_sum_by_test.fern"), ""},
		{"array_extremum_by", langSrcAbs(t, "tests/stdlib/array_extremum_by_test.fern"), ""},
		{"array_batch", langSrcAbs(t, "tests/stdlib/array_batch_test.fern"), ""},
		{"iter_combinators", langSrcAbs(t, "tests/stdlib/iter_combinators_test.fern"), ""},
		{"num_reducers", langSrcAbs(t, "tests/stdlib/num_reducers_test.fern"), ""},
		{"time_iso_span", langSrcAbs(t, "tests/stdlib/time_iso_span_test.fern"), ""},
		{"time_calendar", langSrcAbs(t, "tests/stdlib/time_calendar_test.fern"), ""},
		{"time_http_date", langSrcAbs(t, "tests/stdlib/time_http_date_test.fern"), ""},
		{"filetime", langSrcAbs(t, "tests/stdlib/filetime_test.fern"), ""},
		{"fdt", langSrcAbs(t, "tests/stdlib/fdt_test.fern"), ""},
		{"pvh", langSrcAbs(t, "tests/stdlib/pvh_test.fern"), ""},
		{"classfile", langSrcAbs(t, "tests/stdlib/classfile_test.fern"), ""},
		{"cpio", langSrcAbs(t, "tests/stdlib/cpio_test.fern"), ""},
		{"elf", langSrcAbs(t, "tests/stdlib/elf_test.fern"), ""},
		{"binary", langSrcAbs(t, "tests/stdlib/binary_test.fern"), ""},
		{"tz", langSrcAbs(t, "tests/stdlib/tz_test.fern"), ""},
		{"string_replace_split", langSrcAbs(t, "tests/stdlib/string_replace_split_test.fern"), ""},
		{"string_rsplit_once", langSrcAbs(t, "tests/stdlib/string_rsplit_once_test.fern"), ""},
		{"string_trim", langSrcAbs(t, "tests/stdlib/string_trim_test.fern"), ""},
		{"string_partition", langSrcAbs(t, "tests/stdlib/string_partition_test.fern"), ""},
		{"string_parse_radix", langSrcAbs(t, "tests/stdlib/string_parse_radix_test.fern"), ""},
		{"string_parse_bool", langSrcAbs(t, "tests/stdlib/string_parse_bool_test.fern"), ""},
		{"string_zfill", langSrcAbs(t, "tests/stdlib/string_zfill_test.fern"), ""},
		{"string_swap_case", langSrcAbs(t, "tests/stdlib/string_swap_case_test.fern"), ""},
		{"utf8", langSrcAbs(t, "tests/stdlib/utf8_test.fern"), ""},
		{"utf8_lanes", langSrcAbs(t, "tests/stdlib/utf8_lanes_test.fern"), ""},
		{"string_escape_count", langSrcAbs(t, "tests/stdlib/string_escape_count_test.fern"), ""},
		{"string_slice_extract", langSrcAbs(t, "tests/stdlib/string_slice_extract_test.fern"), ""},
		{"string_classify_transform", langSrcAbs(t, "tests/stdlib/string_classify_transform_test.fern"), ""},
		{"sort_by_and_ci", langSrcAbs(t, "tests/stdlib/sort_by_and_ci_test.fern"), ""},
		{"sort_family", langSrcAbs(t, "tests/stdlib/sort_family_test.fern"), ""},
		{"option_combinators", langSrcAbs(t, "tests/stdlib/option_combinators_test.fern"), ""},
		{"result_combinators", langSrcAbs(t, "tests/stdlib/result_combinators_test.fern"), ""},
		{"rc_struct_drop", langSrcAbs(t, "tests/stdlib/rc_struct_drop_test.fern"), ""},
		{"map_verbs", langSrcAbs(t, "tests/stdlib/map_verbs_test.fern"), ""},
		{"u32_arith", langSrcAbs(t, "tests/stdlib/u32_arith_test.fern"), ""},
		{"u16", langSrcAbs(t, "tests/stdlib/u16_test.fern"), ""},
		{"i16", langSrcAbs(t, "tests/stdlib/i16_test.fern"), ""},
		{"crypto", langSrcAbs(t, "tests/stdlib/crypto_test.fern"), ""},
		{"digest_md5", langSrcAbs(t, "tests/stdlib/digest_md5_test.fern"), ""},
		{"digest_sha1", langSrcAbs(t, "tests/stdlib/digest_sha1_test.fern"), ""},
		{"digest_sha224", langSrcAbs(t, "tests/stdlib/digest_sha224_test.fern"), ""},
		{"digest_sha256", langSrcAbs(t, "tests/stdlib/digest_sha256_test.fern"), ""},
		{"digest_sha384", langSrcAbs(t, "tests/stdlib/digest_sha384_test.fern"), ""},
		{"digest_sha512", langSrcAbs(t, "tests/stdlib/digest_sha512_test.fern"), ""},
		{"blake2s", langSrcAbs(t, "tests/stdlib/blake2s_test.fern"), ""},
		{"digest_blake2b", langSrcAbs(t, "tests/stdlib/digest_blake2b_test.fern"), ""},
		{"digest_sm3", langSrcAbs(t, "tests/stdlib/digest_sm3_test.fern"), ""},
		{"chacha20poly1305", langSrcAbs(t, "tests/stdlib/chacha20poly1305_test.fern"), ""},
		{"aes_gcm", langSrcAbs(t, "tests/stdlib/aes_gcm_test.fern"), ""},
		{"aes", langSrcAbs(t, "tests/stdlib/aes_test.fern"), ""},
		{"des", langSrcAbs(t, "tests/stdlib/des_test.fern"), ""},
		{"rc4", langSrcAbs(t, "tests/stdlib/rc4_test.fern"), ""},
		{"field25519", langSrcAbs(t, "tests/stdlib/field25519_test.fern"), ""},
		{"x25519", langSrcAbs(t, "tests/stdlib/x25519_test.fern"), ""},
		{"mlkem768", langSrcAbs(t, "tests/stdlib/mlkem768_test.fern"), ""},
		{"mldsa", langSrcAbs(t, "tests/stdlib/mldsa_test.fern"), ""},
		{"hpke", langSrcAbs(t, "tests/stdlib/hpke_test.fern"), ""},
		{"noise", langSrcAbs(t, "tests/stdlib/noise_test.fern"), ""},
		{"wireguard", langSrcAbs(t, "tests/stdlib/wireguard_test.fern"), ""},
		{"wireguard_config", langSrcAbs(t, "tests/stdlib/wireguard_config_test.fern"), ""},
		{"montgomery", langSrcAbs(t, "tests/stdlib/montgomery_test.fern"), ""},
		{"p256", langSrcAbs(t, "tests/stdlib/p256_test.fern"), ""},
		{"ed25519", langSrcAbs(t, "tests/stdlib/ed25519_test.fern"), ""},
		{"wycheproof_aes_gcm", langSrcAbs(t, "tests/stdlib/wycheproof_aes_gcm_test.fern"), ""},
		{"wycheproof_chacha20poly1305", langSrcAbs(t, "tests/stdlib/wycheproof_chacha20poly1305_test.fern"), ""},
		{"wycheproof_x25519", langSrcAbs(t, "tests/stdlib/wycheproof_x25519_test.fern"), ""},
		{"wycheproof_ed25519", langSrcAbs(t, "tests/stdlib/wycheproof_ed25519_test.fern"), ""},
		{"rsa", langSrcAbs(t, "tests/stdlib/rsa_test.fern"), ""},
		{"rsa_sign", langSrcAbs(t, "tests/stdlib/rsa_sign_test.fern"), ""},
		{"crypto_stream", langSrcAbs(t, "tests/stdlib/crypto_stream_test.fern"), ""},
		{"argon2id", langSrcAbs(t, "tests/stdlib/argon2id_test.fern"), ""},
		{"scrypt", langSrcAbs(t, "tests/stdlib/scrypt_test.fern"), ""},
		{"tls_client", langSrcAbs(t, "tests/stdlib/tls_client_test.fern"), ""},
		{"tls_der", langSrcAbs(t, "tests/stdlib/tls_der_test.fern"), ""},
		{"tls_handshake", langSrcAbs(t, "tests/stdlib/tls_handshake_test.fern"), ""},
		{"tls_keyschedule", langSrcAbs(t, "tests/stdlib/tls_keyschedule_test.fern"), ""},
		{"tls_keyshare", langSrcAbs(t, "tests/stdlib/tls_keyshare_test.fern"), ""},
		{"tls_message", langSrcAbs(t, "tests/stdlib/tls_message_test.fern"), ""},
		{"tls_mozilla", langSrcAbs(t, "tests/stdlib/tls_mozilla_test.fern"), ""},
		{"tls_record", langSrcAbs(t, "tests/stdlib/tls_record_test.fern"), ""},
		{"tls_roots", langSrcAbs(t, "tests/stdlib/tls_roots_test.fern"), ""},
		{"tls_server", langSrcAbs(t, "tests/stdlib/tls_server_test.fern"), ""},
		{"tls_identity_shared_key", langSrcAbs(t, "tests/stdlib/tls_identity_shared_key_test.fern"), ""},
		{"tls_tls12", langSrcAbs(t, "tests/stdlib/tls12_test.fern"), ""},
		{"tls_ocsp", langSrcAbs(t, "tests/stdlib/tls_ocsp_test.fern"), ""},
		{"tls_verify", langSrcAbs(t, "tests/stdlib/tls_verify_test.fern"), ""},
		{"tls_x509", langSrcAbs(t, "tests/stdlib/tls_x509_test.fern"), ""},
		{"hash_checksums", langSrcAbs(t, "tests/stdlib/hash_checksums_test.fern"), ""},
		{"mitigations", langSrcAbs(t, "tests/stdlib/mitigations_test.fern"), ""},
		{"parse_limits", langSrcAbs(t, "tests/stdlib/parse_limits_test.fern"), ""},
		{"prop", langSrcAbs(t, "tests/stdlib/prop_test.fern"), ""},
		{"worker", langSrcAbs(t, "tests/stdlib/worker_test.fern"), ""},
		{"supervisor", langSrcAbs(t, "tests/stdlib/supervisor_test.fern"), ""},
		{"sim_worker", langSrcAbs(t, "tests/stdlib/sim_worker_test.fern"), ""},
		{"frames", langSrcAbs(t, "tests/stdlib/frames_test.fern"), ""},
		{"pagetable", langSrcAbs(t, "tests/stdlib/pagetable_test.fern"), ""},
		{"http_body_text", langSrcAbs(t, "tests/stdlib/http_body_text_test.fern"), ""},
		{"http_framing_outcome", langSrcAbs(t, "tests/stdlib/http_framing_outcome_test.fern"), ""},
		{"http_outgoing", langSrcAbs(t, "tests/stdlib/http_outgoing_test.fern"), ""},
		{"http_response_split", langSrcAbs(t, "tests/stdlib/http_response_split_test.fern"), ""},
		{"stream_read_line", langSrcAbs(t, "tests/stdlib/stream_read_line_test.fern"), ""},
		{"string_ordering", langSrcAbs(t, "tests/stdlib/string_ordering_test.fern"), ""},
		{"time_duration", langSrcAbs(t, "tests/stdlib/time_duration_test.fern"), ""},
		{"time_instant", langSrcAbs(t, "tests/stdlib/time_instant_test.fern"), ""},
		{"video_av1_annex_b_input", langSrcAbs(t, "tests/stdlib/video_av1_annex_b_input_test.fern"), ""},
		{"video_av1_annex_b", langSrcAbs(t, "tests/stdlib/video_av1_annex_b_test.fern"), ""},
		{"video_av1_metadata", langSrcAbs(t, "tests/stdlib/video_av1_metadata_test.fern"), ""},
		{"video_avc_input", langSrcAbs(t, "tests/stdlib/video_avc_input_test.fern"), ""},
		{"video_hevc_input", langSrcAbs(t, "tests/stdlib/video_hevc_input_test.fern"), ""},
		{"synthetic_fail", failing, ""},
	}
	var cases []selfHostStdTestCase
	for _, tc := range all {
		if strings.HasPrefix(tc.name, "tls_") == tls {
			cases = append(cases, tc)
		}
	}
	return cases
}

func runSelfHostDriverStdin(t *testing.T, runner []string, driverBin, src string, args ...string) []byte {
	t.Helper()
	cmd := runX86_64Bin(runner, driverBin, args...)
	cmd.Stdin = strings.NewReader(src)
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		t.Fatalf("self-host driver failed: %v\n%s", err, out)
	}
	return out
}

func buildBinArm64(t *testing.T, gcc, dir, name, asm string) string {
	t.Helper()
	return e2eharness.BuildBinArm64(t, gcc, dir, name, asm)
}
