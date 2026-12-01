package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const flatDebugReadProgram = `struct Mark { id: i32, tag: i32, mask: i32 }

function group_of(c: Mark): i32 {
    return c.tag >> 2;
}

@noinline function group_end(cs: Mark[], start: i32): i32 {
    let end = start + 1;
    while (end < cs.len() && group_of(cs[end]) == group_of(cs[start])) {
        end += 1;
    }
    return end;
}

function main(): i32 {
    let cs: Mark[] = [];
    for i in 0..12 {
        cs = cs.append(Mark { id: i, tag: i, mask: 7 - i });
    }
    if (group_end(cs, 0) != 4 || group_end(cs, 5) != 8 || group_end(cs, 11) != 12) {
        return 1;
    }
    return 42;
}
`

func flatDebugReadDump(t *testing.T, h ssaBackendHost, src string, flags ...string) string {
	t.Helper()
	args := append([]string{"-O", "-target", "x86-64-linux"}, flags...)
	args = append(args, "-emit", "asm", "-o", filepath.Join(t.TempDir(), "out.s"), src, h.stdlib)
	cmd := exec.Command(h.cli, args...)
	cmd.Env = append(os.Environ(), "FERN_DEBUG_SEM_DUMP=group_end")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("dumping group_end with %v: %v\n%s", flags, err, out)
	}
	at := strings.Index(string(out), "FERN_SEM_DUMP: group_end ")
	if at < 0 {
		t.Fatalf("no semantic dump of group_end with %v:\n%s", flags, out)
	}
	body := string(out)[at:]
	if end := strings.Index(body, "\n}\n"); end >= 0 {
		body = body[:end+3]
	}
	return body
}

// A read of an element of a flat array loads only the slots of the fields
// that the function reads. The debug binding of the record parameter of an
// inlined callee is not a read, so -g loads the same slots.
func TestSelfHostFlatReadIgnoresDebugBinding(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "flat_debug_read.fern")
	if err := os.WriteFile(src, []byte(flatDebugReadProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	plain := flatDebugReadDump(t, h, src)
	if got := strings.Count(plain, "= array_get "); got != 2 {
		t.Fatalf("group_end has %d slot reads, want 2, so Mark[] is not flat or group_of is not inlined:\n%s", got, plain)
	}
	debug := flatDebugReadDump(t, h, src, "-g")
	if got := strings.Count(debug, "= array_get "); got != 2 {
		t.Errorf("group_end has %d slot reads with -g, want 2:\n%s", got, debug)
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		if combined, err := exec.Command(h.cli, "-O", "-g", "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput(); err != nil {
			t.Fatalf("%s: building: %v\n%s", tg.target, err, combined)
		}
		run := exec.Command(bin)
		if len(tg.runner) > 0 {
			run = exec.Command(tg.runner[0], append(tg.runner[1:], bin)...)
		}
		_ = run.Run()
		if got := run.ProcessState.ExitCode(); got != 42 {
			t.Errorf("%s: exit %d, want 42", tg.target, got)
		}
	}
}
