package e2ecompiler

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

const wordsDriver = `import "std/builder";
import "std/filesystem";
import "./parser"; import "./lexer"; import "./checker"; import "./asm_arm64_ir"; import "./arm64_native";
import "./asm_ir"; import "./x86_native"; import "./util";
import "./modloader"; import "./flatten"; import "./treeshake"; import "./semlower"; import "./platforms";
import "std/process";
function first_diff(a: i32[], b: i32[]): i32 {
    let n: i32 = a.len();
    if (b.len() < n) { n = b.len(); }
    let i: i32 = 0;
    while (i < n) {
        if (a[i] != b[i]) { return i; }
        i = i + 1;
    }
    if (a.len() != b.len()) { return n; }
    return 0 - 1;
}
function first_diff_u8(a: u8[], b: u8[]): i32 {
    let n: i32 = a.len();
    if (b.len() < n) { n = b.len(); }
    let i: i32 = 0;
    while (i < n) {
        if (a[i] != b[i]) { return i; }
        i = i + 1;
    }
    if (a.len() != b.len()) { return n; }
    return 0 - 1;
}
// marks counts the record lines of the mixed text: the lines a marker byte
// (1 to 5) starts, each one record the assembler takes in place of text.
function marks(text: string): i32 {
    let n: i32 = 0;
    let at_start: bool = true;
    let i: i32 = 0;
    while (i < text.len()) {
        if (at_start && text[i] >= 1 && text[i] <= 5) { n = n + 1; }
        at_start = text[i] == b'\n';
        i = i + 1;
    }
    return n;
}
// starts_at is true when prefix is at text[at].
function starts_at(text: string, at: i32, prefix: string): bool {
    if (at + prefix.len() > text.len()) { return false; }
    let i: i32 = 0;
    while (i < prefix.len()) {
        if (text[at + i] != prefix[i]) { return false; }
        i = i + 1;
    }
    return true;
}
// runtime_label is true for the label at text[at] of a function of the
// runtime bundle. The compiler emits that bundle as text on purpose.
function runtime_label(text: string, at: i32): bool {
    return starts_at(text, at, "__fern_") || starts_at(text, at, "__fn___fern_");
}
// text_insns counts the instruction lines the mixed text still hands the
// assembler as text: an indented line that is not a record, a label or a
// directive. It does not count the functions of the runtime bundle.
function text_insns(text: string): i32 {
    let n: i32 = 0;
    let at: i32 = 0;
    let runtime: bool = false;
    while (at < text.len()) {
        let end: i32 = at;
        while (end < text.len() && text[end] != b'\n') { end = end + 1; }
        if (end > at && text[at] == b'_' && text[end - 1] == b':') { runtime = runtime_label(text, at); }
        if (!runtime && end - at > 4 && text[at] == b' ' && text[at + 4] != b'.') { n = n + 1; }
        at = end + 1;
    }
    return n;
}
function report(records: i32, text: i32, code: i32, unknown: string[], code_diff: i32, data_diff: i32, eh_diff: i32): () {
    print("records " + util.i32_to_string(records));
    print("text " + util.i32_to_string(text));
    print("code " + util.i32_to_string(code));
    print("unknown " + util.i32_to_string(unknown.len()));
    for u in unknown { print("  " + u); }
    print("code_diff " + util.i32_to_string(code_diff));
    print("data_diff " + util.i32_to_string(data_diff));
    print("eh_diff " + util.i32_to_string(eh_diff));
}
// The program in an image at 4 MiB, which gives __ehdr_start an address.
function linked(a: x86_native.X86Asm): x86_native.X86Asm {
    let text_at: i32 = 4198400;
    x86_native.x86_link(a, text_at, text_at + x86_native.x86_data_base(a, a.text.len()), 4194304)
}
function main(): i32 {
    let av = process.arguments();
    let Some(target) = platforms.named(av[1]) else { return 2; };
    let src: string = "";
    match (filesystem.read(av[2])) { Ok(text) => { src = text; }, Err(_) => { return 2; } }
    let entry = parser.parse_module(lexer.tokenize(src));
    let g: modloader.Graph = modloader.load_graph(modloader.no_overlay(), av[2], entry, "");
    entry = g.entry;
    let loaded = g.loaded;
    let missing = g.missing;
    if (modloader.report_unresolved(missing, "words")) {
        return 2;
    }
    let merged = flatten.bundle(entry, loaded, target);
    let shaken = treeshake.treeshake(checker.annotate_module(merged));
    let d = semlower.driven_annotated(shaken, target);
    let recs = builder.new(4096);
    if (target == platforms.Arm64LinuxTarget) {
        let text: string = asm_arm64_ir.emit_module_or_error_sub(d.full, false, d.sub, None);
        let mixed: string = asm_arm64_ir.emit_module_or_error_sub(d.full, false, d.sub, Some(recs));
        let words: u8[] = recs.take_bytes();
        let a = arm64_native.arm64_gas_program(text);
        let b = arm64_native.arm64_gas_program_words(mixed, words, 0, false);
        let eh: i32 = first_diff(arm64_native.arm64_eh_frame(a, 0 as i64, 0 as i64), arm64_native.arm64_eh_frame(b, 0 as i64, 0 as i64));
        report(marks(mixed), text_insns(mixed), a.asm.text.len() / 4, b.unknown, first_diff_u8(a.asm.text, b.asm.text), first_diff(a.data, b.data), eh);
        return 0;
    }
    let xtext: string = asm_ir.emit_module_or_error_sub(d.full, d.sub, None);
    let xmixed: string = asm_ir.emit_module_or_error_sub(d.full, d.sub, Some(recs));
    let xwords: u8[] = recs.take_bytes();
    let xa = linked(x86_native.x86_gas_assemble_words_unlinked(xtext, [], false));
    let xb = linked(x86_native.x86_gas_assemble_words_unlinked(xmixed, xwords, false));
    let xeh: i32 = first_diff(x86_native.x86_eh_frame(xa, 0 as i64, 0 as i64), x86_native.x86_eh_frame(xb, 0 as i64, 0 as i64));
    report(marks(xmixed), text_insns(xmixed), xa.text.len(), xb.unknown, first_diff_u8(xa.text, xb.text), first_diff(xa.rodata, xb.rodata), xeh);
    return 0;
}
`

func TestSelfHostWordsMatchText(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := copySelfHostTree(t)
	if err := os.WriteFile(filepath.Join(dir, "words.fern"), []byte(wordsDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	driver := buildSelfHostBin(t, gcc, dir, "words.fern", "words")
	program := semsourceProgram(t, semsourceRCProgram)
	for _, tc := range []struct {
		target string
		share  int
	}{
		{"arm64-linux", 80},
		{"x86-64-linux", 80},
	} {
		t.Run(tc.target, func(t *testing.T) {
			cmd := runX86_64Bin(runner, driver, tc.target, program)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("driver: %v\n%s", err, stderr.String())
			}
			field := func(name string) int {
				m := regexp.MustCompile(`(?m)^` + name + ` (-?\d+)`).FindSubmatch(out)
				if m == nil {
					t.Fatalf("no %q line in driver output:\n%s", name, out)
				}
				n, _ := strconv.Atoi(string(m[1]))
				return n
			}
			if field("unknown") != 0 {
				t.Fatalf("an assembly refused:\n%s", out)
			}
			if records, text := field("records"), field("text"); records*100 < (records+text)*tc.share {
				t.Errorf("only %d records beside %d text instructions, under %d%%:\n%s", records, text, tc.share, out)
			}
			if at := field("code_diff"); at >= 0 {
				t.Errorf("code differs from the text path's at byte %d:\n%s", at, out)
			}
			if at := field("data_diff"); at >= 0 {
				t.Errorf("data differs from the text path's at byte %d:\n%s", at, out)
			}
			if at := field("eh_diff"); at >= 0 {
				t.Errorf(".eh_frame differs from the text path's at byte %d:\n%s", at, out)
			}
			t.Logf("%s", out)
		})
	}
}
