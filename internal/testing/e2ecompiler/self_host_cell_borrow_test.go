package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// quiet reads a cell and uses the read before any write or call, so the
// read borrows the cell's content. written and called put a write or a call
// between the read and its use, so each keeps an owned copy. local reads a
// cell whose last use is the read, so the cell must stay alive until the
// payload is read. finalized, finalized_array, indirect_finalized and
// nested_finalized hold a value whose finalizer can write the cell, directly,
// through a call or through a drop, so each read keeps an owned copy.
// quiet_finalized holds a value whose finalizer writes no cell, so its read
// borrows.
const cellBorrowProgram = `import "core/mem";

struct Err { msg: string, code: i32 }

struct Clear { state: Cell[Option[Err]] }

impl mem.Drop for Clear {
    @noinline function (self: Self) drop(): void { self.state.set(None); }
}

struct Counted { n: i32 }

@noinline function tally(n: i32): i32 { return n * 2; }

impl mem.Drop for Counted {
    @noinline function (self: Self) drop(): void { let k = tally(self.n); }
}

struct Indirect { state: Cell[Option[Err]] }

impl mem.Drop for Indirect {
    @noinline function (self: Self) drop(): void { let k = clear(self.state); }
}

struct Nested { state: Cell[Option[Err]] }

impl mem.Drop for Nested {
    @noinline function (self: Self) drop(): void { let inner = Clear { state: self.state }; }
}

@noinline function quiet(c: Cell[Option[Err]]): i32 {
    if let Some(e) = c.get() {
        return e.code;
    }
    return 0 - 1;
}

@noinline function written(c: Cell[Option[Err]]): i32 {
    let o: Option[Err] = c.get();
    c.set(None);
    if let Some(e) = o {
        return e.code + e.msg.len();
    }
    return 0 - 1;
}

@noinline function clear(c: Cell[Option[Err]]): i32 {
    c.set(None);
    return 1;
}

@noinline function called(c: Cell[Option[Err]]): i32 {
    let o: Option[Err] = c.get();
    let k: i32 = clear(c);
    if let Some(e) = o {
        return e.code + k;
    }
    return 0 - k;
}

@noinline function local(code: i32): i32 {
    let c: Cell[Option[Err]] = cell_new(Some(Err { msg: "local", code: code }));
    if let Some(e) = c.get() {
        return e.code + e.msg.len();
    }
    return 0 - 1;
}

@noinline function finalized(c: Cell[Option[Err]]): i32 {
    let old = c.get();
    let guard = Clear { state: c };
    if let Some(e) = old { return e.code + e.msg.len(); }
    return 0 - 1;
}

@noinline function finalized_array(c: Cell[Option[Err]], own guards: Clear[]): i32 {
    let old = c.get();
    let count = guards.len();
    if let Some(e) = old { return e.code + e.msg.len() + count; }
    return 0 - 1;
}

@noinline function quiet_finalized(c: Cell[Option[Err]]): i32 {
    let old = c.get();
    let guard = Counted { n: 1 };
    if let Some(e) = old { return e.code + e.msg.len(); }
    return 0 - 1;
}

@noinline function indirect_finalized(c: Cell[Option[Err]]): i32 {
    let old = c.get();
    let guard = Indirect { state: c };
    if let Some(e) = old { return e.code + e.msg.len(); }
    return 0 - 1;
}

@noinline function nested_finalized(c: Cell[Option[Err]]): i32 {
    let old = c.get();
    let guard = Nested { state: c };
    if let Some(e) = old { return e.code + e.msg.len(); }
    return 0 - 1;
}

function main(): i32 {
    let c: Cell[Option[Err]] = cell_new(Some(Err { msg: "boom", code: 7 }));
    if (quiet(c) != 7) {
        return 1;
    }
    if (written(c) != 11 || written(c) != 0 - 1) {
        return 2;
    }
    c.set(Some(Err { msg: "again", code: 3 }));
    if (called(c) != 4 || called(c) != 0 - 1) {
        return 3;
    }
    if (local(5) != 10 || quiet(c) != 0 - 1) {
        return 4;
    }
    c.set(Some(Err { msg: "drop", code: 11 }));
    if (finalized(c) != 15 || quiet(c) != 0 - 1) {
        return 6;
    }
    c.set(Some(Err { msg: "array", code: 17 }));
    let guards = [Clear { state: c }];
    if (finalized_array(c, guards) != 23 || quiet(c) != 0 - 1) {
        return 7;
    }
    c.set(Some(Err { msg: "kept", code: 13 }));
    if (quiet_finalized(c) != 17 || quiet(c) != 13) {
        return 8;
    }
    c.set(Some(Err { msg: "via", code: 19 }));
    if (indirect_finalized(c) != 22 || quiet(c) != 0 - 1) {
        return 9;
    }
    c.set(Some(Err { msg: "deep", code: 23 }));
    if (nested_finalized(c) != 27 || quiet(c) != 0 - 1) {
        return 10;
    }
    if (__rc_underflow_count() != 0) {
        return 5;
    }
    return 42;
}
`

// certifierDumpOf returns the lowered RC view of name, as the certifier
// lifts it from the emitted ops.
func certifierDumpOf(t *testing.T, h ssaBackendHost, src, name string) string {
	t.Helper()
	cmd := exec.Command(h.cli, "-O", "-target", "x86-64-linux", "-emit", "asm", "-o", filepath.Join(t.TempDir(), "out.s"), src, h.stdlib)
	cmd.Env = append(os.Environ(), "FERN_RC_CERTIFY=report", "FERN_DEBUG_RC_CERTIFY_DUMP="+name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("dumping %s: %v\n%s", name, err, out)
	}
	marker := "func " + name + " {\n"
	at := strings.Index(string(out), marker)
	if at < 0 {
		t.Fatalf("no certifier dump of %s:\n%s", name, out)
	}
	body := string(out)[at:]
	if end := strings.Index(body, "\n}\n"); end >= 0 {
		body = body[:end+3]
	}
	return body
}

func TestSelfHostCellReadBorrows(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "cell_borrow.fern")
	if err := os.WriteFile(src, []byte(cellBorrowProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"quiet", "local"} {
		dump := certifierDumpOf(t, h, src, name)
		if !strings.Contains(dump, "arr_at 1 rc") {
			t.Fatalf("%s does not read its cell as an array slot, so the shape below is not a cell read:\n%s", name, dump)
		}
		if strings.Contains(dump, "__fern_rc_inc") {
			t.Errorf("%s retains the content its cell read borrows:\n%s", name, dump)
		}
	}
	if dump := certifierDumpOf(t, h, src, "quiet"); strings.Contains(dump, "__sem_release_") {
		t.Errorf("quiet releases a copy of its cell read:\n%s", dump)
	}
	for _, name := range []string{"written", "called"} {
		dump := certifierDumpOf(t, h, src, name)
		if !strings.Contains(dump, "__fern_rc_inc") {
			t.Errorf("%s reads its cell before a write or a call replaces the content, so the read must own a copy:\n%s", name, dump)
		}
	}
	for _, name := range []string{"finalized", "finalized_array", "indirect_finalized", "nested_finalized", "quiet_finalized"} {
		dump := certifierDumpOf(t, h, src, name)
		read := regexp.MustCompile(`(?m)^\s*(v[0-9]+) = arr_at 1 rc `).FindStringSubmatch(dump)
		if len(read) != 2 {
			t.Fatalf("%s has no cell read:\n%s", name, dump)
		}
		retained := strings.Contains(dump, "call __fern_rc_inc "+read[1]+"\n")
		if name == "quiet_finalized" && retained {
			t.Errorf("%s retains its cell read, but no finalizer it can run writes a cell:\n%s", name, dump)
		}
		if name != "quiet_finalized" && !retained {
			t.Errorf("%s must retain its cell snapshot across an implicit finalizer:\n%s", name, dump)
		}
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-O", "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		run := exec.Command(bin)
		if len(tg.runner) > 0 {
			run = exec.Command(tg.runner[0], append(tg.runner[1:], bin)...)
		}
		_ = run.Run()
		if got := run.ProcessState.ExitCode(); got != 42 {
			t.Errorf("%s: exit %d, want 42 (1: quiet, 2: written, 3: called, 4: local, 5: a count went below zero, 6-10: a finalizer case)", tg.target, got)
		}
	}
}

func TestSelfHostCellReadBorrowsCensus(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "cell_borrow.fern")
	if err := os.WriteFile(src, []byte(cellBorrowProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	stderr, exit := runWithStdin(t, cli.runner, cli.x86Binary(t, src, "FERN_LEAKCHECK=1"), nil)
	if exit != 42 {
		t.Fatalf("leakcheck: exit = %d, want 42\n%s", exit, stderr)
	}
	assertBalancedCensus(t, stderr)
	stderr, exit = runWithStdin(t, cli.runner, cli.x86Binary(t, src, "FERN_SANITIZE=1"), nil)
	if exit != 42 || forArrStructSanitizerFault(stderr, true) {
		t.Fatalf("sanitize: exit = %d, want 42, and no sanitizer report\n%s", exit, stderr)
	}
}
