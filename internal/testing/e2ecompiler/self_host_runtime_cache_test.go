package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runtimeCache compiles with a cache directory of its own. A FERN_ variable of
// the host can turn the cache off, so only the variables of a row are set.
type runtimeCache struct {
	cli *selfHostCLI
	dir string
}

func (c runtimeCache) compile(t *testing.T, target, src string, env []string, flags ...string) []byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out")
	cmd := c.cli.compileCmd(target, out, src, flags...)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + c.dir, "FERN_CACHE_DIR=" + c.dir}, env...)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile %s %v: %v\n%s", target, flags, err, msg)
	}
	image, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return image
}

func (c runtimeCache) entries(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(c.dir, "runtime", "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

// backdate gives each entry an old time. A hit leaves the time as it is, and
// a miss writes the entry again.
func (c runtimeCache) backdate(t *testing.T) time.Time {
	t.Helper()
	old := time.Unix(1000000000, 0)
	for _, p := range c.entries(t) {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	return old
}

func (c runtimeCache) written(t *testing.T, old time.Time) int {
	t.Helper()
	n := 0
	for _, p := range c.entries(t) {
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if !st.ModTime().Equal(old) {
			n++
		}
	}
	return n
}

func TestSelfHostRuntimeCache(t *testing.T) {
	cli := buildSelfHostCLI(t)
	work := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(work, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	hello := write("hello.fern", "function main(): i32 { print(\"hello\"); return 0; }\n")
	// Its records and its variants move the numbers of the declarations.
	other := write("other.fern", `import "std/i32";
struct Point { x: i32, y: i32 }
enum Shape { Dot(Point), Line(Point, Point), Empty }
function size(s: Shape): i32 {
  match s { Dot(p) => p.x, Line(a, b) => a.x + b.y, Empty => 0 }
}
function main(): i32 {
  let all: Shape[] = [];
  for i in 0..5 { all = all.append(if i % 2 == 0 { Dot(Point { x: i, y: 1 }) } else { Line(Point { x: i, y: 2 }, Point { x: 3, y: i }) }); }
  let sum = 0;
  for s in all.append(Empty) { sum += size(s); }
  print("sum " + sum.to_string());
  return 0;
}
`)
	// A debug variable turns the cache off.
	off := []string{"FERN_DEBUG_SSA_DENY=0"}

	for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-darwin"} {
		t.Run(target, func(t *testing.T) {
			c := runtimeCache{cli, t.TempDir()}
			want := map[string][]byte{hello: c.compile(t, target, hello, off), other: c.compile(t, target, other, off)}
			if got := c.entries(t); len(got) != 0 {
				t.Fatalf("a compile with a debug variable wrote %d entries: %v", len(got), got)
			}
			if !bytes.Equal(c.compile(t, target, hello, nil), want[hello]) {
				t.Fatal("the compile that fills the cache gives a different image")
			}
			if len(c.entries(t)) == 0 {
				t.Fatal("the compile wrote no entry")
			}
			old := c.backdate(t)
			if !bytes.Equal(c.compile(t, target, hello, nil), want[hello]) {
				t.Error("a compile from the cache gives a different image")
			}
			if n := c.written(t, old); n != 0 {
				t.Errorf("a second compile of one program wrote %d entries again", n)
			}
			if !bytes.Equal(c.compile(t, target, other, nil), want[other]) {
				t.Error("a program that reads the entries of a different program gives a different image")
			}
			if !bytes.Equal(c.compile(t, target, hello, nil, "-size"), c.compile(t, target, hello, off, "-size")) {
				t.Error("-size takes an entry of a build with no flag")
			}
		})
	}

	t.Run("damaged", func(t *testing.T) {
		c := runtimeCache{cli, t.TempDir()}
		want := c.compile(t, "x86-64-linux", hello, nil)
		for name, damage := range map[string]func([]byte) []byte{
			"empty": func(b []byte) []byte { return nil },
			"cut":   func(b []byte) []byte { return b[:len(b)-9] },
			"byte":  func(b []byte) []byte { b[len(b)/2] ^= 1; return b },
			"key":   func(b []byte) []byte { b[0] ^= 1; return b },
		} {
			paths := c.entries(t)
			for _, p := range paths {
				raw, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, damage(raw), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			old := c.backdate(t)
			if !bytes.Equal(c.compile(t, "x86-64-linux", hello, nil), want) {
				t.Errorf("%s: a damaged entry changes the image", name)
			}
			if n := c.written(t, old); n != len(paths) {
				t.Errorf("%s: the compile wrote %d of %d damaged entries again", name, n, len(paths))
			}
		}
	})

	t.Run("name of a routine", func(t *testing.T) {
		c := runtimeCache{cli, t.TempDir()}
		c.compile(t, "x86-64-linux", hello, nil)
		clash := write("clash.fern", "function __fern_print_str(s: string): i32 { return s.len(); }\nfunction main(): i32 { print(\"hello\"); return __fern_print_str(\"\"); }\n")
		cmd := cli.compileCmd("x86-64-linux", filepath.Join(work, "clash"), clash)
		cmd.Env = []string{"HOME=" + c.dir, "FERN_CACHE_DIR=" + c.dir}
		msg, err := cmd.CombinedOutput()
		if _, failed := err.(*exec.ExitError); !failed || !strings.Contains(string(msg), "is the name of a runtime routine") {
			t.Errorf("a program that defines a cached routine: %v\n%s", err, msg)
		}
	})
}
