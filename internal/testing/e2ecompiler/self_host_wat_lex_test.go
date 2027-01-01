package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSelfHostWatLex(t *testing.T) {
	if _, err := exec.LookPath("wasmtime"); err != nil {
		t.Skip("wasmtime not on PATH; skipping self-host wat_lex e2e")
	}
	gcc, runner := x86_64Tooling(t)

	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_run.fern", "wasm_run")

	lex := assemblerSource(t, "watbin.fern")
	source := lex + "\n" + watLexSelfTestMain

	wat := runCapture(t, gcc, runner, driverBin, []byte(source))
	if len(wat) == 0 {
		t.Fatal("wasm emitter produced 0 bytes for the wat_lex self-test")
	}
	watPath := filepath.Join(dir, "wat_lex_selftest.wat")
	if err := os.WriteFile(watPath, wat, 0o644); err != nil {
		t.Fatalf("write wat: %v", err)
	}
	cmd := exec.Command("wasmtime", "run", watPath)
	_ = cmd.Run()
	if code := cmd.ProcessState.ExitCode(); code != 0 {
		t.Errorf("wat_lex self-test failed at check %d\n--- WAT ---\n%s", code, wat)
	}
}

const watLexSelfTestMain = `
function main(): i32 {
    let ts: WatTok[] = wat_tokenize("(module (func $f (result i32)))");
    if (ts.len() != 11) { return 1; }
    if (ts[0].kind != OpenParen) { return 2; }
    if (ts[1].kind != WatAtom || ts[1].text != "module") { return 3; }
    if (ts[3].text != "func") { return 4; }
    if (ts[4].text != "$f") { return 5; }
    if (ts[7].text != "i32") { return 6; }
    if (ts[10].kind != CloseParen) { return 7; }
    let ds: WatTok[] = wat_tokenize("(data \"\\0a\")");
    if (ds.len() != 4) { return 8; }
    if (ds[1].text != "data") { return 9; }
    if (ds[2].kind != WatString || ds[2].text != "\\0a") { return 10; }
    let cs: WatTok[] = wat_tokenize("nop ;; (note)\n;;@loc 1 2 3 0\nend");
    if (cs.len() != 3 || cs[2].text != "end") { return 11; }
    if (cs[1].kind != WatMark || cs[1].text != "loc 1 2 3 0") { return 12; }
    return 0;
}
`
