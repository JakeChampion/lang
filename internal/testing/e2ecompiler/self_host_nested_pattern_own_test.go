package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const nestedPatternOwnDecls = `import "std/net";
import "std/result";
function take(own s: Socket): i32 { let _ = net.close(s); 1 }
@noinline function one(n: i32): (Socket, i32) {
  let Ok(s) = net.udp_socket(net.socket_addr(net.ipv4_loopback(), 0)) else { exit(9); };
  (s, n)
}
@noinline function deep(n: i32): ((Socket, i32), Socket) { let (b, _) = one(n); (one(n), b) }
@noinline function lent(s: Socket): (Socket, i32) { (s, 1) }
@noinline function lent_deep(s: Socket): ((Socket, i32), Socket) { let (b, _) = one(1); ((s, 1), b) }
@noinline function beside(s: Socket): ((Socket, i32), Socket) { (one(1), s) }
function main(): i32 {
  let t = 3;
  let (h, z) = one(0);
  let k = h.fd * 0 + z;
  `

// A name of a nested tuple pattern can move into an own parameter when its
// part of the value is fresh. Each accepted program runs and leaves no block
// and no socket.
func TestSelfHostNestedPatternOwn(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct {
		name, body string
		refused    bool
	}{
		{"call-in-a-tuple", "let ((a, n), m) = (one(3), 4); k + take(a) + n + m - 8", false},
		{"two-calls", "let ((a, n), (b, m)) = (one(3), one(4)); k + take(b) + take(a) + n + m - 9", false},
		{"nested-result", "let ((a, n), b) = deep(3); k + take(b) + take(a) + n - 5", false},
		{"loop", "for i in 0..9 { let ((a, n), b) = deep(i); k += take(b) + take(a) + n - i; } k - 18", false},
		{"if-value", "let ((a, n), b) = if t > 9 { deep(3) } else { deep(4) }; k + take(b) + take(a) + n - 6", false},
		{"fresh-part-beside-a-lent-one", "let ((a, n), b) = beside(h); k + take(a) + n + b.fd * 0 - 2", false},
		{"lent-in-a-tuple", "let ((a, n), m) = (lent(h), 4); k + take(a) + h.fd * 0 + n + m", true},
		{"lent-nested-part", "let ((a, n), b) = lent_deep(h); k + take(a) + h.fd * 0 + n + b.fd * 0", true},
		{"lent-part-beside-a-fresh-one", "let ((a, n), b) = beside(h); k + take(b) + h.fd * 0 + n + a.fd * 0", true},
		{"taken-twice", "let ((a, n), m) = (one(3), 4); k + take(a) + take(a) + n + m", true},
		{"read-after", "let ((a, n), m) = (one(3), 4); k += take(a); k + a.fd * 0 + n + m", true},
		{"taken-in-a-loop", "let ((a, n), m) = (one(3), 4); for i in 0..3 { k += take(a); } k + n + m", true},
		{"from-a-name", "let q = deep(3); let ((a, n), b) = q; k += take(a); k + q.0.0.fd * 0 + n + b.fd * 0", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := nestedPatternOwnDecls + tc.body + "\n}\n"
			if tc.refused {
				path := filepath.Join(t.TempDir(), "main.fern")
				if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				got, _ := runX86_64Bin(cli.runner, cli.bin, "-check", path, cli.stdlib).CombinedOutput()
				if !strings.Contains(string(got), "E051") {
					t.Fatalf("the program is accepted, want E051:\n%s", got)
				}
				return
			}
			out, code := cli.exitOf(t, src, "x86-64-linux", "FERN_SANITIZE=1")
			if code != 0 || strings.Contains(out, "fern-sanitizer:") {
				t.Fatalf("exit %d\n%s", code, out)
			}
		})
	}
}
