package e2ecompiler

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSelfHostExampleGitUnit(t *testing.T) {
	path, err := filepath.Abs("../../../examples/git/git_test.fern")
	if err != nil {
		t.Fatal(err)
	}
	testCensusTargets(t, path)
}

// gitTool runs one implementation of git in a directory.
type gitTool struct {
	name string
	cmd  func(args ...string) *exec.Cmd
}

func (g gitTool) run(t *testing.T, dir, stdin string, args ...string) (string, string, int) {
	t.Helper()
	cmd := g.cmd(args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	// A tool may give more variables, which come after these.
	extra := cmd.Env
	cmd.Env = append(append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "LC_ALL=C", "GIT_TEST_DATE_NOW=1800000000", "GIT_COMMITTER_DATE=2026-01-02T03:04:05Z", "GIT_AUTHOR_DATE=2026-01-02T03:04:05Z"), extra...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	if cmd.ProcessState == nil {
		t.Fatalf("%s did not start: %s", g.name, &stderr)
	}
	return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
}

// gitOracle is the git binary. A missing oracle fails the test.
func gitOracle(t *testing.T) gitTool {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal("git is required: it is the oracle of the git example")
	}
	return gitTool{name: "git", cmd: func(args ...string) *exec.Cmd { return exec.Command(git, args...) }}
}

// gitPort builds the port for target and gives a tool that runs it.
func gitPort(t *testing.T, cli *selfHostCLI, target string) gitTool {
	t.Helper()
	src, err := filepath.Abs("../../../examples/git/git.fern")
	if err != nil {
		t.Fatal(err)
	}
	if target == "x86-64-linux" {
		bin := cli.x86Binary(t, src)
		return gitTool{name: "fern git", cmd: func(args ...string) *exec.Cmd { return runX86_64Bin(cli.runner, bin, args...) }}
	}
	_, qemu := arm64Tooling(t)
	bin := cli.arm64Binary(t, src)
	return gitTool{name: "fern git", cmd: func(args ...string) *exec.Cmd { return runArm64Bin(qemu, bin, args...) }}
}

// gitRun is one target of the port with one hash of a repository. digits is
// the count of hexadecimal digits of a name with that hash.
type gitRun struct {
	target, format string
	digits         int
}

func gitRuns() []gitRun {
	var runs []gitRun
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		runs = append(runs, gitRun{target, "sha1", 40}, gitRun{target, "sha256", 64})
	}
	return runs
}

// gitInit makes an empty repository in dir whose names have the hash of
// run. A git that cannot make such a repository fails the test.
func gitInit(t *testing.T, oracle gitTool, dir string, run gitRun) {
	t.Helper()
	if _, stderr, code := oracle.run(t, dir, "", "init", "-q", "--object-format="+run.format, "-b", "main", "."); code != 0 {
		t.Fatalf("git init --object-format=%s: exit %d\n%s", run.format, code, stderr)
	}
	out, _, _ := oracle.run(t, dir, "", "rev-parse", "--show-object-format")
	if strings.TrimSpace(out) != run.format {
		t.Fatalf("git made a repository with the hash %q, want %s", strings.TrimSpace(out), run.format)
	}
	if empty, _, _ := oracle.run(t, dir, "", "hash-object", "-t", "tree", "/dev/null"); len(strings.TrimSpace(empty)) != run.digits {
		t.Fatalf("git gives the name %q in a %s repository, want %d digits", strings.TrimSpace(empty), run.format, run.digits)
	}
}

// gitFixture makes a repository with one commit, a tree in a tree, a path
// that git quotes, a branch, a light tag and a tag object. Each object is
// loose, and its name is of the hash of run. It gives the names of the
// commit, of its tree and of one blob.
func gitFixture(t *testing.T, oracle gitTool, dir string, run gitRun) (commit, tree, blob string) {
	t.Helper()
	must := func(stdin string, args ...string) string {
		t.Helper()
		out, stderr, code := oracle.run(t, dir, stdin, args...)
		if code != 0 {
			t.Fatalf("git %v: exit %d\n%s", args, code, stderr)
		}
		return strings.TrimSpace(out)
	}
	gitInit(t, oracle, dir, run)
	for name, text := range map[string]string{"a.txt": "hello\n", "d/e/f.bin": "x", "sp ace.txt": "q", "t\tb": "u", "d/caf\xc3\xa9": "e"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	id := []string{"-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}
	must("", "add", "-A")
	must("", append(id, "commit", "-q", "-m", "first", "--date=2026-01-02T03:04:05Z")...)
	must("", append(id, "tag", "-a", "v1", "-m", "tag one")...)
	must("", "tag", "light")
	must("", "branch", "side")
	return must("", "rev-parse", "HEAD"), must("", "rev-parse", "HEAD^{tree}"), must("", "rev-parse", "HEAD:a.txt")
}

// gitLineClient sends one record at a time and checks the response before
// allowing the next request or a change to the files under test.
func gitLineClient(t *testing.T, cmd *exec.Cmd) (send func(string, string), finish func()) {
	t.Helper()
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { input.Close() })
	output, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { output.Close() })
	t.Cleanup(func() { writer.Close() })
	cmd.Stdout = writer
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	})
	writer.Close()
	send = func(name, want string) {
		t.Helper()
		if _, err := io.WriteString(input, name+"\n"); err != nil {
			t.Fatal(err)
		}
		if err := output.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
			t.Fatal(err)
		}
		got := make([]byte, len(want))
		if _, err := io.ReadFull(output, got); err != nil {
			t.Fatalf("%v reply for %q with stdin open: %v", cmd.Args, name, err)
		}
		if string(got) != want {
			t.Fatalf("%v reply for %q = %q, want %q", cmd.Args, name, got, want)
		}
	}
	finish = func() {
		t.Helper()
		input.Close()
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	return send, finish
}

// A batch client reads each complete response before it sends the next name.
func gitInteractiveBatch(t *testing.T, oracle, port gitTool, dir, blob, mode string) {
	t.Helper()
	t.Setenv("GIT_INDEX_FILE", filepath.Join(t.TempDir(), "index"))
	if _, stderr, code := oracle.run(t, dir, "", "read-tree", "HEAD"); code != 0 {
		t.Fatal(stderr)
	}
	cmd := port.cmd("cat-file", mode)
	cmd.Dir = dir
	send, finish := gitLineClient(t, cmd)
	for _, name := range []string{blob, "missing-name", blob + "\r", "HEAD:a.txt", ":a.txt", ":0:a.txt"} {
		oracleName := name
		if name == ":0:a.txt" {
			// The live client has already read the index containing a.txt.
			if _, stderr, code := oracle.run(t, dir, "", "update-index", "--force-remove", "a.txt"); code != 0 {
				t.Fatal(stderr)
			}
			oracleName = blob
		}
		want, stderr, code := oracle.run(t, dir, oracleName+"\n", "cat-file", mode)
		if code != 0 {
			t.Fatalf("git %s: %s", mode, stderr)
		}
		send(name, want)
	}
	finish()
}

// TestSelfHostExampleGitAgainstGit runs each command with git and with the
// port in one repository, at the top and in a directory below it. The
// standard output, the standard error output and the exit status are those
// of git.
func TestSelfHostExampleGitAgainstGit(t *testing.T) {
	oracle := gitOracle(t)
	cli := buildSelfHostCLI(t)
	for _, run := range gitRuns() {
		port := gitPort(t, cli, run.target)
		t.Run(run.target+"-"+run.format, func(t *testing.T) {
			top := t.TempDir()
			commit, tree, blob := gitFixture(t, oracle, top, run)
			t.Run("textconv", func(t *testing.T) {
				dir := t.TempDir()
				_, _, hash := gitFixture(t, oracle, dir, run)
				if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.txt diff=display\n*.raw -diff\n*.fail diff=failing\n*.work diff=display ident text eol=crlf working-tree-encoding=UTF-16LE filter=case\n*.unknown diff=unregistered\n"), 0644); err != nil {
					t.Fatal(err)
				}
				for driver, command := range map[string]string{"display": "od -An -tx1", "failing": "false"} {
					if _, err, code := oracle.run(t, dir, "", "config", "diff."+driver+".textconv", command); code != 0 {
						t.Fatal(err)
					}
				}
				for key, value := range map[string]string{"filter.case.smudge": "tr e E", "diff.default.textconv": "basename"} {
					if _, err, code := oracle.run(t, dir, "", "config", key, value); code != 0 {
						t.Fatal(err)
					}
				}
				keyword, errText, code := oracle.run(t, dir, "$Id$\nhello\n", "hash-object", "-w", "--stdin")
				if code != 0 {
					t.Fatal(errText)
				}
				keyword = strings.TrimSpace(keyword)
				for _, c := range []struct {
					input string
					args  []string
				}{
					{"", []string{"HEAD:sp ace.txt"}},
					{"", []string{":0:a.txt"}},
					{"", []string{"--path=other.txt", hash}},
					{"", []string{"--path", "other.raw", hash}},
					{"", []string{"--path=other.fail", hash}},
					{"", []string{"--path=other.work", keyword}},
					{"", []string{"--path=other.unknown", hash}},
					{keyword + " other.work\n", []string{"--batch"}},
					{keyword + " other.work\n", []string{"--batch", "unused"}},
					{"", []string{"HEAD:d"}},
					{"", []string{hash}},
					{hash + " other.txt\n" + hash + " other.raw\n", []string{"--batch"}},
					{hash + " other.txt\x00", []string{"--batch=%(objectsize) %(rest)", "-Z"}},
					{hash + "\n", []string{"--buffer", "--batch"}},
					{hash + " other.txt\n", []string{"--batch-check"}},
					{"contents " + hash + "\n", []string{"--batch-command"}},
				} {
					for _, mode := range []string{"--textconv", "--filters"} {
						gitCompare(t, oracle, port, dir, c.input, append([]string{"cat-file", mode}, c.args...)...)
					}
				}
				t.Run("persistent display cache", func(t *testing.T) {
					path := filepath.Join(dir, "calls")
					command := "echo invoked >> calls && cat"
					for k, v := range map[string]string{"user.name": "Cache Test", "user.email": "cache@example.invalid", "diff.cached.textconv": command, "diff.cached.cachetextconv": "true"} {
						if _, why, code := oracle.run(t, dir, "", "config", k, v); code != 0 {
							t.Fatal(why)
						}
					}
					if err := os.WriteFile(filepath.Join(dir, ".git", "info", "attributes"), []byte("*.cache diff=cached\n"), 0644); err != nil {
						t.Fatal(err)
					}
					reads := []struct {
						tool gitTool
						oid  string
					}{{port, hash}, {oracle, hash}, {oracle, keyword}, {port, keyword}, {port, hash}}
					for _, read := range reads {
						want, _, _ := oracle.run(t, dir, "", "cat-file", "blob", read.oid)
						out, why, code := read.tool.run(t, dir, "", "cat-file", "--textconv", "--path=a.cache", read.oid)
						if code != 0 || out != want {
							t.Fatalf("%s: %q, %s", read.tool.name, out, why)
						}
					}
					if _, why, code := oracle.run(t, dir, "", "config", "diff.cached.textconv", "echo changed >> calls && wc -c <"); code != 0 {
						t.Fatal(why)
					}
					for _, tool := range []gitTool{port, oracle} {
						out, why, code := tool.run(t, dir, "", "cat-file", "--textconv", "--path=a.cache", keyword)
						if code != 0 || strings.TrimSpace(out) != "11" {
							t.Fatalf("%s: converted length %q, %s", tool.name, out, why)
						}
					}
					got, err := os.ReadFile(path)
					if err != nil || string(got) != "invoked\ninvoked\nchanged\n" {
						t.Fatalf("driver invocations %q: %v", got, err)
					}
				})
				t.Run("clean and smudge round trip", func(t *testing.T) {
					for key, value := range map[string]string{"filter.case.clean": "tr E e", "filter.case.required": "true"} {
						if _, err, code := oracle.run(t, dir, "", "config", key, value); code != 0 {
							t.Fatal(err)
						}
					}
					// After cleaning and UTF-16LE decoding, the stored form has LF and a contracted ident.
					work := "$\x00I\x00d\x00:\x00 \x00x\x00 \x00$\x00\r\x00\n\x00E\x00\r\x00\n\x00"
					want, why, code := oracle.run(t, dir, "$Id$\ne\n", "hash-object", "--stdin", "--no-filters")
					if code != 0 {
						t.Fatal(why)
					}
					for _, tool := range []gitTool{port, oracle} {
						got, why, code := tool.run(t, dir, work, "hash-object", "-w", "--stdin", "--path=round.work")
						if code != 0 || got != want || why != "" {
							t.Fatalf("%s wrote %q, exit %d, stderr %q, want %q", tool.name, got, code, why, want)
						}
						raw, why, code := oracle.run(t, dir, "", "cat-file", "blob", strings.TrimSpace(got))
						if code != 0 || raw != "$Id$\ne\n" {
							t.Fatalf("stored bytes %q, exit %d, stderr %q", raw, code, why)
						}
					}
					gitCompare(t, oracle, port, dir, "", "cat-file", "--filters", "--path=round.work", strings.TrimSpace(want))
					for _, command := range []string{"exit 137", "kill -TERM $$", "printf partial; false"} {
						if _, err, code := oracle.run(t, dir, "", "config", "filter.case.clean", command); code != 0 {
							t.Fatal(err)
						}
						gitCompare(t, oracle, port, dir, work, "hash-object", "-w", "--stdin", "--path=round.work")
					}
				})
			})
			t.Run("Shift-JIS working tree", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				attrs := filepath.Join(dir, ".gitattributes")
				if err := os.WriteFile(attrs, []byte("*.jp working-tree-encoding=SHIFT-JIS\n*.win working-tree-encoding=CP932\n"), 0644); err != nil {
					t.Fatal(err)
				}
				const work = "\x93\xfa\x96\x7b\xb1\\~\x81\x60"
				const stored = "日本ｱ¥‾〜"
				id, why, code := oracle.run(t, dir, stored, "hash-object", "-w", "--stdin", "--no-filters")
				if code != 0 {
					t.Fatal(why)
				}
				got, why, code := port.run(t, dir, work, "hash-object", "-w", "--stdin", "--path=a.jp")
				if got != id || code != 0 || why != "" {
					t.Fatalf("Shift-JIS write got %q, status %d, stderr %q, want %q", got, code, why, id)
				}
				gitCompare(t, oracle, port, dir, "", "cat-file", "--filters", "--path=a.jp", strings.TrimSpace(id))
				for _, invalid := range []string{"\x81", "\x81\x7f", "\x87\x40", "\xf0\x40"} {
					gitCompare(t, oracle, port, dir, invalid, "hash-object", "-w", "--stdin", "--path=a.jp")
				}
				if _, why, code := oracle.run(t, dir, "", "config", "core.checkRoundtripEncoding", "CP932"); code != 0 {
					t.Fatal(why)
				}
				// NEC and IBM extension bytes both name U+7E8A. Only the IBM
				// spelling survives the write-side round-trip check.
				for _, work := range []string{"\xed\x40", "\xfa\x5c", "\xf0\x40", "\x81\x60"} {
					gitCompare(t, oracle, port, dir, work, "hash-object", "-w", "--stdin", "--path=a.win")
				}
				winID, why, code := oracle.run(t, dir, "纊～\\~", "hash-object", "-w", "--stdin", "--no-filters")
				if code != 0 {
					t.Fatal(why)
				}
				gitCompare(t, oracle, port, dir, "", "cat-file", "--filters", "--path=a.win", strings.TrimSpace(winID))
			})
			t.Run("batch follows tree symlinks", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				must := func(data string, args ...string) string {
					t.Helper()
					out, err, code := oracle.run(t, dir, data, args...)
					if code != 0 {
						t.Fatalf("git %v: %s", args, err)
					}
					return strings.TrimSpace(out)
				}
				var entries strings.Builder
				for _, entry := range []struct{ mode, name, body string }{
					{"100644", "file", "payload"}, {"120000", "alias", "file"},
					{"120000", "abs", "/outside"}, {"120000", "up", "../outside"},
					{"120000", "broken", "absent"}, {"120000", "cycle", "cycle"},
				} {
					hash := must(entry.body, "hash-object", "-w", "--stdin")
					fmt.Fprintf(&entries, "%s blob %s\t%s\n", entry.mode, hash, entry.name)
				}
				tree := must(entries.String(), "mktree")
				paths := []string{"alias", "file/", "cycle", "abs/sub", "up/sub", "broken", "missing"}
				for _, term := range []string{"\n", "\x00"} {
					args := []string{"cat-file", "--batch", "--follow-symlinks"}
					if term == "\x00" {
						args = append(args, "-Z")
					}
					var data strings.Builder
					for _, path := range paths {
						data.WriteString(tree + ":" + path + term)
					}
					gitCompare(t, oracle, port, dir, data.String(), args...)
				}
			})
			t.Run("closed standard input", func(t *testing.T) {
				want, _, code := oracle.run(t, top, "", "hash-object", "--stdin")
				if code != 0 {
					t.Fatal("could not hash the empty blob")
				}
				for _, tool := range []gitTool{oracle, port} {
					target := tool.cmd("hash-object", "--stdin")
					args := append([]string{"-c", `exec "$@" <&-`, "sh"}, target.Args...)
					cmd := exec.Command("sh", args...)
					cmd.Dir = top
					out, err := cmd.CombinedOutput()
					if err != nil || string(out) != want {
						t.Errorf("%s with closed stdin: got %q, %v; want %q", tool.name, out, err, want)
					}
				}
			})
			t.Run("batch final write errors", func(t *testing.T) {
				out, err := os.Open(os.DevNull)
				if err != nil {
					t.Fatal(err)
				}
				defer out.Close()
				for _, data := range []string{"missing\n", "HEAD\n", "missing\nHEAD\n", "HEAD\nmissing\n"} {
					var want string
					for _, tool := range []gitTool{oracle, port} {
						cmd := tool.cmd("cat-file", "--batch-check", "--buffer")
						var diagnostic bytes.Buffer
						cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = top, strings.NewReader(data), out, &diagnostic
						if err := cmd.Run(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 128 {
							t.Fatalf("%s with %q: expected exit 128, got %v", tool.name, data, err)
						}
						if tool.name == oracle.name {
							want = diagnostic.String()
						} else if got := diagnostic.String(); got != want {
							t.Errorf("%s with %q: stderr %q, want %q", tool.name, data, got, want)
						}
					}
				}
			})
			t.Run("global working directory", func(t *testing.T) {
				outside := t.TempDir()
				for _, args := range [][]string{
					{"-C", top, "-C", "d", "-C", "", "rev-parse", "--show-prefix", "HEAD"},
					{"--no-pager", "-C", top, "log", "-1", "--oneline"},
					{"--no-optional-locks", "-C", top, "rev-parse", "HEAD"},
					{"-C", top, "--no-optional-locks", "hash-object", "-w", "a.txt"},
					{"-C", top, "-P", "-C", "d", "--no-pager", "rev-parse", "--show-prefix"},
					{"-C", top, "-C", "d/e", "hash-object", "f.bin"},
					{"-C", top, "-C", "d/e", "cat-file", "-t", ":f.bin"},
					{"-C", top, "-C", "d/e", "cat-file", "-t", ":3:f.bin"},
					{"-C", top, "-C", "d/e", "cat-file", "-t", ":3:./f.bin"},
					{"-C", top, "-C", "missing", "rev-parse", "HEAD"},
					{"-C", top, "-C", "a.txt", "rev-parse", "HEAD"},
				} {
					gitCompare(t, oracle, port, outside, "", args...)
				}
			})
			t.Run("buffered batch streams blobs before EOF", func(t *testing.T) {
				for _, tool := range []gitTool{oracle, port} {
					cmd := tool.cmd("cat-file", "--batch", "--buffer")
					cmd.Dir = top
					send, finish := gitLineClient(t, cmd)
					send(blob, blob+" blob 6\nhello\n")
					send("missing", "\nmissing missing\n")
					finish()
				}
			})
			t.Run("ls-tree help outside a repository", func(t *testing.T) {
				t.Setenv("GIT_DISCOVERY_ACROSS_FILESYSTEM", "1")
				dir := t.TempDir()
				for _, flag := range []string{"-h", "--help-all"} {
					gitCompare(t, oracle, port, dir, "", "ls-tree", flag)
					gitCompare(t, oracle, port, dir, "", "ls-tree", flag, "HEAD")
				}
			})
			t.Run("output errors", func(t *testing.T) {
				out, err := os.Open(os.DevNull)
				if err != nil {
					t.Fatal(err)
				}
				defer out.Close()
				check := func(args ...string) {
					t.Helper()
					run := func(tool gitTool) (string, int) {
						cmd := tool.cmd(args...)
						cmd.Dir, cmd.Stdout = top, out
						var diagnostic bytes.Buffer
						cmd.Stderr = &diagnostic
						_ = cmd.Run()
						if cmd.ProcessState == nil {
							t.Fatalf("%s did not start", tool.name)
						}
						return diagnostic.String(), cmd.ProcessState.ExitCode()
					}
					want, code := run(oracle)
					if got, status := run(port); got != want || status != code || status != 128 {
						t.Errorf("%v: got %q, %d; want %q, %d", args, got, status, want, code)
					}
				}
				for _, args := range [][]string{{"-p", blob}, {"-s", blob}, {"-t", blob}, {"-p", tree}, {"tree", "HEAD"}, {"commit", "v1"}, {"tag", "v1"}} {
					check(append([]string{"cat-file"}, args...)...)
				}
				for _, flags := range [][]string{nil, {"--buffer"}, {"--no-buffer"}} {
					check(append([]string{"cat-file", "--batch-check", "--batch-all-objects"}, flags...)...)
				}
				for _, flush := range []string{"0", "1", "bad"} {
					t.Setenv("GIT_FLUSH", flush)
					check("hash-object", "a.txt")
				}
			})
			t.Run("loose objects below a search-only directory", func(t *testing.T) {
				objects := filepath.Join(top, ".git", "objects")
				info, err := os.Stat(objects)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(objects, 0111); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.Chmod(objects, info.Mode().Perm()); err != nil {
						t.Error(err)
					}
				})
				gitCompare(t, oracle, port, top, "", "cat-file", "--batch-check", "--batch-all-objects")
			})
			t.Run("pathspec environment", func(t *testing.T) {
				for _, tc := range []struct {
					env  []string
					path string
				}{
					{[]string{"GIT_GLOB_PATHSPECS=1"}, "a.txt"},
					{[]string{"GIT_GLOB_PATHSPECS=true"}, ":(literal)a.txt"},
					{[]string{"GIT_ICASE_PATHSPECS=yes"}, ":!a.txt"},
					{[]string{"GIT_NOGLOB_PATHSPECS=1"}, ":(glob)a.txt"},
					{[]string{"GIT_LITERAL_PATHSPECS=1", "GIT_ICASE_PATHSPECS=1"}, "a.txt"},
					{[]string{"GIT_GLOB_PATHSPECS=1", "GIT_NOGLOB_PATHSPECS=1"}, "a.txt"},
					{[]string{"GIT_ICASE_PATHSPECS=bad"}, "a.txt"},
				} {
					gitCompareEnv(t, oracle, port, top, tc.env, "ls-tree", "HEAD", "--", tc.path)
				}
			})
			t.Run("absolute pathspecs", func(t *testing.T) {
				outside := t.TempDir()
				alias := filepath.Join(outside, "worktree")
				loop := filepath.Join(outside, "loop")
				if err := os.Symlink("loop", loop); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(top, alias); err != nil {
					t.Fatal(err)
				}
				for _, dir := range []string{top, filepath.Join(top, "d")} {
					for _, path := range []string{top, filepath.Join(top, "a.txt"), filepath.Join(alias, "d"), outside, loop} {
						gitCompare(t, oracle, port, dir, "", "ls-tree", "-r", "HEAD", "--", path)
						gitCompare(t, oracle, port, dir, "", "log", "--format=%H", "--", path)
					}
				}
			})
			t.Run("unrelated object directory entries", func(t *testing.T) {
				dir := filepath.Join(top, ".git", "objects", blob[:2])
				for _, name := range []string{"other\xff", blob[2:8] + strings.Repeat("z", len(blob)-8)} {
					path := filepath.Join(dir, name)
					if err := os.WriteFile(path, nil, 0o600); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { os.Remove(path) })
				}
				alias := filepath.Join(dir, strings.ToUpper(blob[2:]))
				if err := os.Link(filepath.Join(dir, blob[2:]), alias); err == nil {
					t.Cleanup(func() { os.Remove(alias) })
				} else if !os.IsExist(err) {
					t.Fatal(err)
				}
				gitCompare(t, oracle, port, top, "", "cat-file", "-p", blob[:8])
				gitCompare(t, oracle, port, top, blob[:8]+"\n", "cat-file", "--batch-check")
			})
			t.Run("cat-file mailmap", func(t *testing.T) {
				work := t.TempDir()
				gitFixture(t, oracle, work, run)
				if err := os.WriteFile(filepath.Join(work, ".mailmap"), []byte("Canonical <new@example.com> <t@example.com>\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				gitCompare(t, oracle, port, work, "", "cat-file", "--mailmap", "commit", "v1")
				gitCompare(t, oracle, port, work, "", "cat-file", "--use-mailmap", "-s", "HEAD")
				gitCompare(t, oracle, port, work, "HEAD\nv1\n", "cat-file", "--mailmap", "--batch")
				gitCompare(t, oracle, port, work, "info HEAD\nmailmap true\ncontents v1\nflush\nmailmap false\ninfo HEAD\n", "cat-file", "--batch-command", "--buffer")
			})
			t.Run("tree path quoting", func(t *testing.T) {
				work := t.TempDir()
				gitFixture(t, oracle, work, run)
				for _, value := range []string{"true", "false", "", "00", "invalid"} {
					if _, stderr, code := oracle.run(t, work, "", "config", "core.quotePath", value); code != 0 {
						t.Fatalf("setting core.quotePath: %s", stderr)
					}
					gitCompare(t, oracle, port, work, "", "cat-file", "-p", "HEAD:d")
					for _, flag := range []string{"--name-only", "--name-status", "--raw", "--numstat", "--summary", "--stat", "-p"} {
						gitCompare(t, oracle, port, work, "", "log", "--format=", flag, "HEAD")
					}
					for _, args := range [][]string{{"-r", "HEAD"}, {"--name-only", "HEAD:d"}, {"-rz", "HEAD"}, {"--format=[%(path)]", "-rz", "HEAD"}, {"-h"}} {
						gitCompare(t, oracle, port, work, "", append([]string{"ls-tree"}, args...)...)
					}
				}
			})
			for _, mode := range []string{"--batch", "--batch-check"} {
				t.Run(mode, func(t *testing.T) { gitInteractiveBatch(t, oracle, port, top, blob, mode) })
			}
			t.Run("batch reads the surviving duplicate pack", func(t *testing.T) {
				dir := t.TempDir()
				commit, _, blob := gitFixture(t, oracle, dir, run)
				objects := filepath.Join(dir, ".git", "objects")
				var packs []string
				for _, names := range []string{blob, blob + "\n" + commit} {
					hash, stderr, code := oracle.run(t, dir, names+"\n", "pack-objects", ".git/objects/pack/pack")
					if code != 0 {
						t.Fatal(stderr)
					}
					packs = append(packs, filepath.Join(objects, "pack", "pack-"+strings.TrimSpace(hash)+".pack"))
				}
				if err := os.Remove(filepath.Join(objects, blob[:2], blob[2:])); err != nil {
					t.Fatal(err)
				}
				for _, path := range packs {
					if err := os.Rename(path, path+".away"); err != nil {
						t.Fatal(err)
					}
					for _, mode := range []string{"--batch", "--batch-check", "--batch-check=%(objectname) %(objectsize:disk)"} {
						gitCompare(t, oracle, port, dir, blob+"\n", "cat-file", mode)
					}
					if err := os.Rename(path+".away", path); err != nil {
						t.Fatal(err)
					}
				}
			})
			t.Run("batch reports corrupt packs", func(t *testing.T) {
				dir := t.TempDir()
				_, _, blob := gitFixture(t, oracle, dir, run)
				hash, stderr, code := oracle.run(t, dir, blob+"\n", "pack-objects", ".git/objects/pack/pack")
				if code != 0 {
					t.Fatal(stderr)
				}
				objects := filepath.Join(dir, ".git", "objects")
				if err := os.Remove(filepath.Join(objects, blob[:2], blob[2:])); err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(objects, "pack", "pack-"+strings.TrimSpace(hash)+".pack")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(path, 0o600); err != nil {
					t.Fatal(err)
				}
				for _, mutate := range []func([]byte) []byte{
					func(b []byte) []byte { return b[:1] },
					func(b []byte) []byte { b[0] = 'X'; return b },
					func(b []byte) []byte { b[7] = 4; return b },
					func(b []byte) []byte { b[11] = 2; return b },
					func(b []byte) []byte { b[len(b)-1] ^= 1; return b },
				} {
					if err := os.WriteFile(path, mutate(bytes.Clone(data)), 0o600); err != nil {
						t.Fatal(err)
					}
					gitCompare(t, oracle, port, dir, blob+"\n"+blob+"\n", "cat-file", "--batch-check")
				}
			})
			t.Run("batch reports a missing submodule commit", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				oid := strings.Repeat("1", run.digits)
				tree, stderr, code := oracle.run(t, dir, "160000 commit "+oid+"\tchild\n", "mktree", "--missing")
				if code != 0 {
					t.Fatal(stderr)
				}
				path := strings.TrimSpace(tree) + ":child"
				out, stderr, code := port.run(t, dir, path+"\n"+oid+"\n", "cat-file", "--batch")
				if code != 0 || stderr != "" || out != oid+" submodule\n"+oid+" missing\n" {
					t.Fatalf("got exit %d, stdout %q, stderr %q", code, out, stderr)
				}
			})
			t.Run("batch discovers a new pack", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				name, stderr, code := oracle.run(t, dir, "new object", "hash-object", "--stdin")
				if code != 0 {
					t.Fatal(stderr)
				}
				name = strings.TrimSpace(name)
				cmd := port.cmd("cat-file", "--batch-check")
				cmd.Dir = dir
				send, finish := gitLineClient(t, cmd)
				send(name, name+" missing\n")
				if _, stderr, code := oracle.run(t, dir, "new object", "hash-object", "-w", "--stdin"); code != 0 {
					t.Fatal(stderr)
				}
				if _, stderr, code := oracle.run(t, dir, name+"\n", "pack-objects", ".git/objects/pack/pack"); code != 0 {
					t.Fatal(stderr)
				}
				if err := os.Remove(filepath.Join(dir, ".git", "objects", name[:2], name[2:])); err != nil {
					t.Fatal(err)
				}
				send(name[:12], name+" blob 10\n")
				send(name, name+" blob 10\n")
				finish()
			})
			t.Run("byte directory records", func(t *testing.T) {
				for _, file := range []string{".git", ".git/commondir"} {
					work := t.TempDir()
					meta := filepath.Join(work, "meta\xff\nname")
					if err := os.Symlink(filepath.Join(top, ".git"), meta); err != nil {
						t.Fatal(err)
					}
					record := "gitdir: " + meta
					if file == ".git/commondir" {
						if err := os.Mkdir(filepath.Join(work, ".git"), 0o755); err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile(filepath.Join(work, ".git/HEAD"), []byte(commit+"\n"), 0o644); err != nil {
							t.Fatal(err)
						}
						record = meta
					}
					if err := os.WriteFile(filepath.Join(work, file), []byte(record+"\r\n"), 0o644); err != nil {
						t.Fatal(err)
					}
					gitCompare(t, oracle, port, work, "", "cat-file", "-p", blob)
				}
			})
			zero := strings.Repeat("0", len(commit))
			cases := []struct {
				stdin string
				args  []string
			}{
				{"", []string{"rev-parse", "HEAD"}},
				{"", []string{"rev-parse", "main", "v1", "light", "side", "heads/main", "refs/heads/main", "tags/v1"}},
				{"", []string{"rev-parse", "--git-dir"}},
				{"", []string{"rev-parse", "nosuch"}},
				{"", []string{"rev-parse", "HEAD", "nosuch", "main"}},
				{"", []string{"rev-parse", "--verify", "nosuch"}},
				{"", []string{"rev-parse", "--verify", "HEAD"}},
				{"", []string{"rev-parse", "--short", "HEAD"}},
				{"", []string{"rev-parse", "--short=10", "v1"}},
				// A length above 40 in a SHA-256 repository, and a length
				// past the name, which gives the full name.
				{"", []string{"rev-parse", "--short=41", "HEAD", "v1"}},
				{"", []string{"rev-parse", "--short=50", "HEAD"}},
				{"", []string{"rev-parse", "--show-toplevel", "--path-format=relative", "--show-toplevel", "--path-format=absolute", "--show-toplevel"}},
				{"", []string{"rev-parse", "--show-prefix", "--show-cdup", "--is-inside-git-dir", "--is-inside-work-tree", "--is-bare-repository"}},
				{"", []string{"rev-parse", "--short=63", "HEAD"}},
				{"", []string{"rev-parse", "--short=64", "HEAD"}},
				{"", []string{"rev-parse", "--short=99", "HEAD"}},
				{"", []string{"rev-parse", "--short= +50suffix", "HEAD"}},
				{"", []string{"rev-parse", "--short=not-a-number", "HEAD"}},
				{"", []string{"rev-parse", "--short=18446744073709551666", "HEAD"}},
				{"", []string{"rev-parse", commit[:8]}},
				{"", []string{"rev-parse", strings.ToUpper(commit)}},
				{"", []string{"rev-parse", zero}},
				{"", []string{"rev-parse", strings.Repeat("0", 104-run.digits)}},
				{"", []string{"cat-file", "-t", "HEAD"}},
				{"", []string{"cat-file", "-s", "HEAD"}},
				{"", []string{"cat-file", "-p", "HEAD"}},
				{"", []string{"cat-file", "-p", tree}},
				{"", []string{"cat-file", "-t", tree}},
				{"", []string{"cat-file", "-s", tree}},
				{"", []string{"cat-file", "-t", "v1"}},
				{"", []string{"cat-file", "-p", "v1"}},
				{"", []string{"cat-file", "tag", "v1"}},
				{"", []string{"cat-file", "commit", "v1"}},
				{"", []string{"cat-file", "tree", "v1"}},
				{"", []string{"cat-file", "blob", blob}},
				{"", []string{"cat-file", "blob", "HEAD"}},
				{"", []string{"cat-file", "--", "tree", "HEAD"}},
				{"", []string{"cat-file", "tree", "--", "HEAD"}},
				{"", []string{"cat-file", "unknown", "nosuch"}},
				{"", []string{"cat-file", "-p", blob}},
				{"", []string{"cat-file", "-s", blob}},
				{"", []string{"cat-file", "-t", blob[:6]}},
				{"", []string{"cat-file", "-t", "nosuch"}},
				{"", []string{"cat-file", "-p", zero}},
				{"", []string{"cat-file", "-t", zero}},
				{"", []string{"cat-file", "-s", zero}},
				{"", []string{"cat-file", "-e", "HEAD"}},
				{"", []string{"cat-file", "-e", zero}},
				{":a.txt\n:0:a.txt\nHEAD:a.txt\n:1:a.txt\n" + blob + "\n", []string{"cat-file", "--batch-check=%(objectmode)|%(objectname)"}},
				{"HEAD:\nHEAD:/\nHEAD:d/\nHEAD:d//\nHEAD:d//e\nHEAD:a.txt/\nHEAD:./d/../a.txt/.\n", []string{"cat-file", "--batch-check=%(objectmode)|%(objectname)"}},
				{"", []string{"cat-file", "-t", "HEAD:/d"}},
				{"", []string{"cat-file", "-t", "HEAD:d//e"}},
				{"", []string{"cat-file", "-t", "HEAD:./a.txt/"}},
				{"info HEAD\ninfo HEAD:../outside\ninfo HEAD\nflush\n", []string{"cat-file", "--batch-command", "--buffer"}},
				{"HEAD:a.txt  \tinput label\nmissing trailing\n", []string{"cat-file", "--batch-check=%(objectmode)|%(objectname)|%(rest)"}},
				{"HEAD\n", []string{"cat-file", "--batch-ch=%(objectname)", "--no-b"}},
				{"info HEAD\nflush\n", []string{"cat-file", "--batch-co", "--bu"}},
				{"", []string{"cat-file", "--batch-c=fmt"}},
				{"", []string{"cat-file", "--batch-a=yes"}},
				{"", []string{"cat-file", "-th"}},
				{"", []string{"cat-file", "--help-all"}},
				{"", []string{"cat-file", "--allow-unknown-type", "-s", "HEAD"}},
				{"", []string{"cat-file", "--a", "-s", "HEAD"}},
				{"", []string{"cat-file", "--no-allow=x"}},
				{"", []string{"cat-file", "-textconv"}},
				{"", []string{"cat-file", "-e", "-textconv"}},
				{"", []string{"cat-file", "-tzQ"}},
				{"", []string{"cat-file", "--not-a-cat-file-option"}},
				{"", []string{"cat-file", "--no-mailmap", "--no-use-mailmap", "-p", "HEAD"}},
				{"HEAD\n", []string{"cat-file", "--no-unordered", "--no-follow-symlinks", "--no-path", "--no-filter", "--batch-check"}},
				{"HEAD\n" + blob + "\nmissing\n", []string{"cat-file", "--filter=blob:none", "--batch-check=%(objectname)"}},
				{"contents HEAD\x00info " + blob + "\x00", []string{"cat-file", "--batch-command", "-Z", "--filter", "object:type=blob"}},
				{"", []string{"cat-file", "--batch-all-objects", "--batch", "--filter=blob:limit=1"}},
				{"", []string{"cat-file", "--filter=tree:2", "--batch-check"}},
				{"", []string{"cat-file", "--filter=combine:blob:none+object%3atype%3dcommit", "--batch-check"}},
				{"HEAD\n", []string{"cat-file", "--filter=tree:2", "--no-filter", "--batch-check"}},
				{"", []string{"cat-file", "--path"}},
				{"", []string{"cat-file", "--pa=", "-t", "HEAD"}},
				{"HEAD\n", []string{"cat-file", "--path=foo", "--batch-check"}},
				{"", []string{"cat-file", "--path", "-t", "--no-path", "-p", "HEAD"}},
				{"", []string{"cat-file", "--no-filter=value", "-t", "HEAD"}},
				{"", []string{"cat-file", "--no-fi", "--no-un", "--no-m", "-t", "HEAD"}},
				{"", []string{"cat-file", "--no-f=x"}},
				{"", []string{"cat-file", "--no-u"}},
				{"", []string{"cat-file", "--no-allow-unknown-type", "-t", "--end-of-options", "HEAD"}},
				{"", []string{"cat-file", "HEAD", "-t"}},
				{"", []string{"cat-file", "-ss", "HEAD", "--"}},
				{"", []string{"cat-file", "tree", "--", "HEAD"}},
				{"", []string{"cat-file", "-ps", "HEAD"}},
				{"", []string{"cat-file", "-e"}},
				{"", []string{"cat-file", "HEAD", "--batch-check"}},
				{"", []string{"cat-file", "--batch", "-t"}},
				{"HEAD\nmissing\n", []string{"cat-file", "--batch", "--"}},
				{"info HEAD\x00", []string{"cat-file", "-Z", "--batch-command", "--"}},
				{"", []string{"cat-file", "--batch-check", "--", "--batch"}},
				{"", []string{"cat-file", "--batch-check", "HEAD", "--batch"}},
				{"HEAD\n", []string{"cat-file", "--batch", "--batch"}},
				{"", []string{"cat-file", "--batch-command=%(bad)", "--buffer", "--batch-check"}},
				{"HEAD\nmissing\nHEAD\n", []string{"cat-file", "--batch", "--buffer"}},
				{"HEAD\x00missing\x00HEAD\x00", []string{"cat-file", "--batch-check", "-Z", "--buffer"}},
				{"HEAD\nmissing\n", []string{"cat-file", "--no-buffer", "--batch"}},
				{"HEAD\x00missing\x00", []string{"cat-file", "--batch-check", "-Z", "--buffer", "--no-buffer"}},
				{"info HEAD label\ncontents HEAD:a.txt\nflush\n", []string{"cat-file", "--buffer", "--batch-command=%% %(rest) %(objectsize)"}},
				{"", []string{"cat-file", "--batch-check=%(bad)"}},
				{"", []string{"cat-file", "--batch-check=%(unfinished"}},
				{"ignored\n", []string{"cat-file", "--batch", "--batch-all-objects"}},
				{"invalid command\n", []string{"cat-file", "--batch-command", "--batch-all-objects", "-Z"}},
				{"info HEAD\ncontents " + blob + "\ninfo absent\n", []string{"cat-file", "--batch-command"}},
				{"contents " + blob + "\x00flush\x00info HEAD", []string{"cat-file", "--batch-command", "-Z", "--buffer"}},
				{"info HEAD\nunknown\n", []string{"cat-file", "--buffer", "--batch-command"}},
				{"info HEAD\nflush\n", []string{"cat-file", "--batch-command"}},
				{"\x00", []string{"cat-file", "-z", "--batch-command"}},
				{"HEAD\nnosuch\n" + tree + "\n\nv1\n" + blob + "\n", []string{"cat-file", "--batch-check"}},
				{"HEAD\nnosuch\n" + blob + "\nv1", []string{"cat-file", "--batch"}},
				{"HEAD\x00line\nbreak\x00" + blob, []string{"cat-file", "--batch-check", "-z"}},
				{blob + "\x00bad\xffname\x00\x00HEAD:a.txt", []string{"cat-file", "-Z", "--batch"}},
				{"", []string{"cat-file", "--batch-check"}},
				{"", []string{"rev-parse", "HEAD^{tree}", "HEAD:", "HEAD:d", "HEAD:d/e/f.bin", "v1^{commit}", "v1^{}", "v1^{tag}", "v1^{tree}", "HEAD^0", "HEAD~0"}},
				{"", []string{"rev-parse", "HEAD^"}},
				{"", []string{"rev-parse", "HEAD~1"}},
				{"", []string{"rev-parse", "HEAD:nosuch"}},
				{"", []string{"rev-parse", "--verify", "HEAD:nosuch"}},
				{"", []string{"rev-parse", "HEAD^{bogus}"}},
				{"", []string{"rev-parse", "HEAD^{"}},
				{"", []string{"cat-file", "-p", "HEAD:a.txt"}},
				{"", []string{"cat-file", "-t", "v1^{tree}"}},
				{"", []string{"cat-file", "-p", "HEAD:nosuch"}},
				{"", []string{"cat-file", "-s", "HEAD:d"}},
				{"HEAD:a.txt\nHEAD^{tree}\nv1^{}\nHEAD:nosuch\nHEAD^\n", []string{"cat-file", "--batch-check"}},
				{"", []string{"ls-tree", "HEAD"}},
				{"", []string{"ls-tree", "-r", "HEAD"}},
				{"", []string{"ls-tree", "-t", "HEAD"}},
				{"", []string{"ls-tree", "-r", "-t", "HEAD"}},
				{"", []string{"ls-tree", "-d", "HEAD"}},
				{"", []string{"ls-tree", "-d", "-r", "HEAD"}},
				{"", []string{"ls-tree", "-d", "-t", "HEAD"}},
				{"", []string{"ls-tree", "-l", "HEAD"}},
				{"", []string{"ls-tree", "-r", "-t", "--long", "HEAD"}},
				{"", []string{"ls-tree", "--name-only", "HEAD"}},
				{"", []string{"ls-tree", "-rrq", "HEAD"}},
				{"", []string{"ls-tree", "-format", "HEAD"}},
				{"", []string{"ls-tree", "HEAD", "-zñ"}},
				{"", []string{"ls-tree", "--end-of-options", "HEAD"}},
				{"", []string{"ls-tree", "HEAD", "--end-of-options", "--name-only"}},
				{"", []string{"ls-tree", "--format", "--end-of-options", "HEAD"}},
				{"", []string{"ls-tree", "-rh", "HEAD"}},
				{"", []string{"ls-tree", "--help-all"}},
				{"", []string{"ls-tree", "HEAD", "--help"}},
				{"", []string{"ls-tree", "--name-only", "--long=x", "HEAD"}},
				{"", []string{"ls-tree", "--fo=%(objectname)", "--ab=8", "HEAD"}},
				{"", []string{"ls-tree", "--obj", "--no-full-n", "HEAD"}},
				{"", []string{"ls-tree", "--fu", "HEAD"}},
				{"", []string{"ls-tree", "--n=x", "HEAD"}},
				{"", []string{"ls-tree", "--no-", "HEAD"}},
				{"", []string{"ls-tree", "--name-only", "-r", "-t", "HEAD"}},
				{"", []string{"ls-tree", "--full-tree", "-r", "HEAD"}},
				{"", []string{"ls-tree", "v1"}},
				{"", []string{"ls-tree", "HEAD:d"}},
				{"", []string{"ls-tree", "HEAD^{tree}"}},
				{"", []string{"ls-tree", "nosuch"}},
				{"", []string{"ls-tree", "HEAD:nosuch"}},
				{"", []string{"ls-tree", "HEAD:a.txt"}},
				{"", []string{"ls-tree", "HEAD", "d"}},
				{"", []string{"ls-tree", "HEAD", "d/"}},
				{"", []string{"ls-tree", "HEAD", "d/e"}},
				{"", []string{"ls-tree", "HEAD", "d/e/"}},
				{"", []string{"ls-tree", "HEAD", "d/e/f.bin"}},
				{"", []string{"ls-tree", "HEAD", "a.txt", "nosuch", "d"}},
				{"", []string{"ls-tree", "-r", "HEAD", ":/a.txt", ":(top)d"}},
				{"", []string{"ls-tree", "--full-name", "HEAD", ":/:a.txt"}},
				{"", []string{"ls-tree", "--name-only", "HEAD", ":(top)"}},
				{"", []string{"ls-tree", "HEAD", ":/d/../a.txt"}},
				{"", []string{"ls-tree", "HEAD", ":/!a.txt"}},
				{"", []string{"ls-tree", "HEAD", ":/#a.txt"}},
				{"", []string{"ls-tree", "HEAD", ":(literal)a.txt", ":()d"}},
				{"", []string{"ls-tree", "-r", "HEAD", ":(literal,top)d"}},
				{"", []string{"ls-tree", "HEAD", ":(literal)../../../../a.txt"}},
				{"", []string{"ls-tree", "HEAD", ":(top,literal"}},
				{"", []string{"ls-tree", "HEAD", ":(icase)a.txt"}},
				{"", []string{"ls-tree", "HEAD", ":(attr,exclude,glob,icase,glob)x"}},
				{"", []string{"ls-tree", "HEAD", ":(literal,glob)x"}},
				{"", []string{"ls-tree", "HEAD", ":(glob"}},
				{"", []string{"ls-tree", "HEAD", ":(attr:diff -text !custom key=one-two)a.txt"}},
				{"", []string{"ls-tree", "HEAD", `:(attr:key=a\,b,icase)a.txt`}},
				{"", []string{"ls-tree", "HEAD", ":(attr:)a.txt"}},
				{"", []string{"ls-tree", "HEAD", ":(attr:x,attr:y)a.txt"}},
				{"", []string{"ls-tree", "HEAD", ":(attr:--bad)a.txt"}},
				{"", []string{"ls-tree", "HEAD", ":(attr:x=a.b)a.txt"}},
				{"", []string{"ls-tree", "HEAD", ":(attr:diff)../../../../x"}},
				{"", []string{"ls-tree", "HEAD", ":(glob,unknown)x"}},
				{"", []string{"ls-tree", "HEAD", ":(top,unknown"}},
				{"", []string{"ls-tree", "HEAD", `:(bad\,flag)x`}},
				{"", []string{"ls-tree", "HEAD", `:(bad\)flag)x`}},
				{"", []string{"ls-tree", "HEAD", ":(glob)../../../../x"}},
				{"", []string{"ls-tree", "HEAD", ":a.txt", "::d", ":../a.txt"}},
				{"", []string{"ls-tree", "--name-only", "HEAD", ":"}},
				{"", []string{"ls-tree", "HEAD", ":^a.txt"}},
				{"", []string{"ls-tree", "HEAD", ":!../../../../a.txt"}},
				{"", []string{"ls-tree", "invalid-revision", ""}},
				{"", []string{"ls-tree", "HEAD:a.txt", ""}},
				{"", []string{"ls-tree", "-r", "HEAD", "d"}},
				{"", []string{"ls-tree", "-r", "-t", "HEAD", "d/e"}},
				{"", []string{"ls-tree", "-t", "HEAD", "d/e/f.bin"}},
				{"", []string{"ls-tree", "-d", "HEAD", "d"}},
				{"", []string{"ls-tree", "-d", "HEAD", "d/"}},
				{"", []string{"ls-tree", "-d", "-r", "HEAD", "d"}},
				{"", []string{"ls-tree", "-r", "-d", "HEAD"}},
				{"", []string{"ls-tree", "-l", "HEAD", "d/"}},
				{"", []string{"ls-tree", "--name-only", "HEAD", "d/e"}},
				{"", []string{"ls-tree", "--object-only", "HEAD"}},
				{"", []string{"ls-tree", "--object-only", "-r", "HEAD", "d"}},
				{"", []string{"ls-tree", "-r", "--format", "%(objectmode):%(objecttype):%(objectname) %(objectsize:padded) %(path)", "HEAD"}},
				{"", []string{"ls-tree", "-rz", "--format=[%(path)]%% %x00%n", "HEAD"}},
				{"", []string{"ls-tree", "--format=%(unknown)", "HEAD"}},
				{"", []string{"ls-tree", "--format=%(unknown)", "HEAD", "no-such-path"}},
				{"", []string{"ls-tree", "--name-status", "--name-only", "HEAD"}},
				{"", []string{"ls-tree", "-z", "HEAD"}},
				{"", []string{"ls-tree", "-z", "-r", "HEAD"}},
				{"", []string{"ls-tree", "--abbrev", "HEAD"}},
				{"", []string{"ls-tree", "--abbrev=0", "HEAD"}},
				{"", []string{"ls-tree", "--abbrev= +6", "HEAD"}},
				{"", []string{"ls-tree", "--abbrev=8", "--no-abbrev", "HEAD"}},
				{"", []string{"ls-tree", "--abbrev=6x", "HEAD"}},
				{"", []string{"ls-tree", "--abbrev=10", "-r", "HEAD"}},
				{"", []string{"ls-tree", "--full-name", "HEAD"}},
				{"", []string{"ls-tree", "--full-name", "-r", "HEAD"}},
				{"", []string{"ls-tree", "--full-name", "--no-full-name", "-r", "HEAD"}},
				{"", []string{"ls-tree", "--full-tree", "--no-full-tree", "HEAD", "."}},
				{"", []string{"ls-tree", "--full-name", "--full-tree", "--no-full-tree", "HEAD"}},
				{"", []string{"ls-tree", "--no-full-name=1", "HEAD"}},
				{"", []string{"ls-tree", "--full-tree", "HEAD"}},
				{"", []string{"ls-tree", "--full-tree", "HEAD", "d"}},
				{"", []string{"ls-tree", "HEAD", "."}},
				{"", []string{"ls-tree", "HEAD", ".."}},
				{"", []string{"ls-tree", "HEAD", "../a.txt"}},
				{"", []string{"ls-tree", "-r", "HEAD", ".."}},
				{"", []string{"ls-tree", "-r", "-t", "HEAD", "../.."}},
				{"", []string{"ls-tree", "HEAD", "e"}},
				{"", []string{"ls-tree", "-r", "HEAD", "e"}},
				{"", []string{"ls-tree", "-r", "HEAD", "d/caf"}},
				{"", []string{"ls-tree", "HEAD", "--", "d"}},
				{"", []string{"ls-tree", "HEAD", "sp ace.txt"}},
				{"", []string{"ls-tree", "HEAD:d", "e"}},
				{"", []string{"ls-tree", "HEAD:d", "."}},
				{"", []string{"ls-tree", "-rt", "HEAD"}},
				{"", []string{"ls-tree", "HEAD", "./d/", "."}},
				{"", []string{"ls-tree", "HEAD", "d/."}},
				{"", []string{"ls-tree", "HEAD", "a"}},
				{"", []string{"ls-tree", "HEAD", "a.txt/"}},
				{"", []string{"ls-tree", "HEAD", "d//e"}},
				{"", []string{"ls-tree", "-l", "HEAD", "d/e/"}},
				{"", []string{"ls-tree", "HEAD", "e/", "caf\xc3\xa9"}},
				{"", []string{"ls-tree", "-r", "-t", "HEAD", "e", "f.bin"}},
				{"", []string{"ls-tree", "HEAD", "sp ace.txt", "t\tb"}},
				{"", []string{"ls-tree", "HEAD", ""}},
				{"", []string{"log"}},
				{"", []string{"log", "--oneline"}},
				{"", []string{"log", "--format=%H %h %T %t|%P|%p|%an %ae %ad %at|%cn %ce %cd %ct|%s|%b|%B|%%|%x"}},
				{"", []string{"log", "--pretty=format:%s"}},
				{"", []string{"log", "--pretty=tformat:%s"}},
				{"", []string{"log", "--format="}},
				{"", []string{"log", "-n", "0"}},
				{"", []string{"log", "v1"}},
				{"", []string{"log", "HEAD:"}},
				{"", []string{"log", "nosuch"}},
				{"", []string{"log", "HEAD:nosuch"}},
				{"", []string{"log", "--bogus"}},
				{"", []string{"hash-object", "-t", "bogus", "nosuchfile"}},
				{"x", []string{"hash-object", "-t", "bogus", "--stdin"}},
				{"", []string{"hash-object", "--unknown=value"}},
				{"", []string{"hash-object", "--n"}},
				{"", []string{"hash-object", "--no-"}},
				{"", []string{"hash-object", "--no-=x"}},
				{"", []string{"hash-object", "--=value"}},
				{"", []string{"hash-object", "--no-no-filters=x"}},
				{"", []string{"hash-object", "a.txt"}},
				{"", []string{"hash-object", "a.txt", "sp ace.txt"}},
				{"", []string{"hash-object", "nosuchfile"}},
				{"", []string{"hash-object", "-t", "bogus", "a.txt"}},
				{"abc", []string{"hash-object", "--stdin"}},
				{"abc", []string{"hash-object", "--stdin", "a.txt"}},
			}
			for _, dir := range []string{filepath.Join(top, ".git"), filepath.Join(top, ".git", "objects")} {
				gitCompare(t, oracle, port, dir, "", "rev-parse", "--show-prefix", "--show-cdup", "--is-inside-git-dir", "--is-inside-work-tree", "--is-bare-repository", "--show-toplevel")
			}
			t.Run("cat-file batch unreadable stdin", func(t *testing.T) {
				input, err := os.Open(top)
				if err != nil {
					t.Fatal(err)
				}
				defer input.Close()
				for _, tool := range []gitTool{oracle, port} {
					cmd := tool.cmd("cat-file", "--batch-command", "--buffer")
					cmd.Dir, cmd.Stdin = top, input
					if output, err := cmd.CombinedOutput(); err != nil || len(output) != 0 {
						t.Fatalf("%s: %v, output %q", tool.name, err, output)
					}
				}
			})
			t.Run("explicit worktree", func(t *testing.T) {
				t.Setenv("GIT_DIR", filepath.Join(top, ".git"))
				t.Setenv("GIT_WORK_TREE", filepath.Join(top, "d"))
				for _, dir := range []string{top, filepath.Join(top, "d", "e")} {
					gitCompare(t, oracle, port, dir, "", "rev-parse", "--show-prefix", "--show-cdup", "--is-inside-git-dir", "--is-inside-work-tree", "--is-bare-repository", "--show-toplevel")
				}
			})
			for _, dir := range []string{top, filepath.Join(top, "d"), filepath.Join(top, "d", "e")} {
				for _, c := range cases {
					args := c.args
					if dir != top && c.args[0] == "hash-object" {
						args = nil
						for _, a := range c.args {
							if strings.HasSuffix(a, ".txt") || a == "nosuchfile" {
								a = strings.Repeat("../", strings.Count(strings.TrimPrefix(dir, top), string(filepath.Separator))) + a
							}
							args = append(args, a)
						}
					}
					wantOut, wantErr, wantCode := oracle.run(t, dir, c.stdin, args...)
					gotOut, gotErr, gotCode := port.run(t, dir, c.stdin, args...)
					if gotOut != wantOut || gotErr != wantErr || gotCode != wantCode {
						t.Errorf("git %v in %s:\n got exit %d, stdout %q, stderr %q\nwant exit %d, stdout %q, stderr %q", args, strings.TrimPrefix(dir, top), gotCode, gotOut, gotErr, wantCode, wantOut, wantErr)
					}
				}
			}
			t.Run("hash-object ident", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				input := "$Id: expanded $\x00$Id: next $\n$Id: open\n$"
				for name, body := range map[string]string{".gitattributes": "*.id ident\n", "active.id": input} {
					if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				for _, args := range [][]string{
					{"active.id"}, {"--no-filters", "active.id"}, {"--stdin", "--path", "active.id"},
					{"--stdin", "--path=active.id", "--no-path"}, {"--stdin", "--path=active.id", "--no-filters"},
					{"--stdin-paths", "--path=active.id"},
				} {
					gitCompare(t, oracle, port, dir, input, append([]string{"hash-object"}, args...)...)
				}
				gitCompare(t, oracle, port, dir, "active.id\n", "hash-object", "--stdin-paths")
			})
			t.Run("hash-object validates filters on first conversion", func(t *testing.T) {
				for _, setting := range []string{"required = rubbish", "clean", "process", "smudge"} {
					dir := t.TempDir()
					gitInit(t, oracle, dir, run)
					path := filepath.Join(dir, ".git", "config")
					config, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, append(config, []byte("\n[filter \"unused.driver\"]\n"+setting+"\n")...), 0o600); err != nil {
						t.Fatal(err)
					}
					for _, args := range [][]string{{".git/config"}, {"--path=f", "--stdin"}, {"--stdin"}, {"--no-filters", ".git/config"}, {"-t", "tree", "--path=f", "--stdin"}} {
						gitCompare(t, oracle, port, dir, "", append([]string{"hash-object"}, args...)...)
					}
				}
			})
			t.Run("hash-object requires a clean filter for matching paths", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("f filter=example\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				for _, required := range []string{"true", "false"} {
					if _, stderr, code := oracle.run(t, dir, "", "config", "filter.example.required", required); code != 0 {
						t.Fatal(stderr)
					}
					for _, path := range []string{"f", "./f", "other"} {
						gitCompare(t, oracle, port, dir, "input", "hash-object", "--stdin", "--path="+path)
					}
				}
			})
			t.Run("hash-object line endings", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				for _, rule := range []string{"text", "text=auto", "text eol=crlf", "-text"} {
					if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("f "+rule+"\n"), 0o600); err != nil {
						t.Fatal(err)
					}
					for _, data := range []string{"a\r\nb\n", "a\x00\r\n", "a\rX\r\n"} {
						gitCompare(t, oracle, port, dir, data, "hash-object", "--stdin", "--path=f")
						gitCompare(t, oracle, port, dir, data, "hash-object", "-w", "--stdin", "--path=f")
					}
				}
			})
			t.Run("hash-object retains active attribute directories", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
					t.Fatal(err)
				}
				write := func(path, data string) {
					t.Helper()
					if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				data := "$Id: expanded $"
				write("f", data)
				write("sub/f", data)
				write("sub/.gitattributes", "f ident\n")
				clean, stderr, code := oracle.run(t, dir, "", "hash-object", "sub/f")
				if code != 0 {
					t.Fatal(stderr)
				}
				raw, stderr, code := oracle.run(t, dir, "", "hash-object", "f")
				if code != 0 || raw == clean {
					t.Fatalf("expected distinct hashes: %q, %q, %s", raw, clean, stderr)
				}
				cmd := port.cmd("hash-object", "--stdin-paths")
				cmd.Dir = dir
				send, finish := gitLineClient(t, cmd)
				send("sub/f", clean)
				write("sub/.gitattributes", "f -ident\n")
				send("sub/f", clean)
				send("f", raw)
				send("sub/f", raw)
				finish()
			})
			t.Run("hash-object working tree encoding", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				for _, encoding := range []string{"cp819", "latin2", "ISO-8859-3", "latin5", "ISO8859-11", "ascii", "UTF-8", "ISO-IR-193", "OSF05010001", "ISO-10646/UTF-8", "utf8//", "UTF-8//IGNORE", "ISO-10646/UTF8/TRANSLIT", "CP1252//TRANSLIT", "CP1252//UNKNOWN", "CP1252/TRANSLIT", "UTF-16BE//IGNORE", "UTF-16LE-BOM//TRANSLIT", "CP1252//", "UTF-16/", "UTF-16LE///", "UCS-4LE/", "UTF-16", "UTF-16LE", "UTF-32BE", "UCS-2", "UCS-2BE", "OSF00010100", "OSF00010101", "OSF00010102", "UNICODE", "UCS-4", "UCS-4LE", "WCHAR_T", "CSUCS4", "MS-ANSI", "cp1251", "437", "CP437", "CSPC8CODEPAGE437", "IBM437", "CP866", "KOI8-R", "KOI8-RU", "KOI8U", "macintosh", "mac-uk", "CP10007", "unknown-encoding"} {
					rule := "f text ident working-tree-encoding=" + encoding + "\n"
					if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte(rule), 0o600); err != nil {
						t.Fatal(err)
					}
					inputs := []string{"$Id: value $\x00\xe9\r\n", "\xff\xfe=\xd8\x00\xde", "\x00\x01\xf6\x00", "\x80\x81\xae\xbe", "\xa2\xc6\xf0\xff"}
					if encoding == "UCS-4" || encoding == "UCS-4LE" || encoding == "WCHAR_T" || encoding == "CSUCS4" {
						inputs = append(inputs, "\x7f\xff\xff\xff", "\xff\xff\xff\x7f", "\x00\x00\xd8\x00", "\x00\x00\x00")
					}
					for _, data := range inputs {
						gitCompare(t, oracle, port, dir, data, "hash-object", "--path=f", "--stdin")
						gitCompare(t, oracle, port, dir, data, "hash-object", "-w", "--path=f", "--stdin")
					}
				}
			})
			t.Run("hash-object worktree encoding round trip", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("f working-tree-encoding=UTF-16 text eol=lf\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				for _, setting := range []string{"UTF-16LE", "ASCII, utf-16", "UTF16", ""} {
					if _, stderr, code := oracle.run(t, dir, "", "config", "core.checkRoundtripEncoding", setting); code != 0 {
						t.Fatal(stderr)
					}
					for _, data := range []string{"\xfe\xff\x00A", "\xff\xfeA\x00", "\xff\xfe", "\xff\xfe\r\x00\n\x00"} {
						gitCompare(t, oracle, port, dir, data, "hash-object", "--stdin", "--path=f")
						gitCompare(t, oracle, port, dir, data, "hash-object", "-w", "--stdin", "--path=f")
					}
				}
			})
			t.Run("hash-object worktree encoding aliases", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				for _, encoding := range []string{
					"8859_2", "OSF00010002", "8859_3", "OSF00010003", "8859_4", "OSF00010004",
					"8859_5", "OSF00010005", "8859_6", "OSF00010006", "8859_7", "OSF00010007",
					"ELOT_928", "8859_8", "OSF00010008", "OSF0001000A", "BALTIC", "CSIBM921",
					"OSF100201B5", "OSF10020352", "WINBALTRIM",
				} {
					if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("f working-tree-encoding="+encoding+"\n"), 0o600); err != nil {
						t.Fatal(err)
					}
					gitCompare(t, oracle, port, dir, "\xc1\n", "hash-object", "--path=f", "--stdin")
				}
			})
			t.Run("hash-object DOS worktree encodings", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				var data [256]byte
				for i := range data {
					data[i] = byte(i)
				}
				for _, encoding := range []string{
					"CP770", "CP771", "CP772", "CP773", "CP774", "CP775", "IBM775", "CSPC775BALTIC",
					"850", "CP850", "IBM850", "CSPC850MULTILINGUAL",
					"852", "CP852", "IBM852", "CSPCP852", "OSF10020354",
					"855", "CP855", "IBM855", "CSIBM855", "OSF10020357",
					"858", "CP858", "IBM858", "CSPC858MULTILINGUAL",
					"860", "CP860", "IBM860", "CSIBM860",
					"861", "CP861", "IBM861", "CPIBM861", "OSF1002035D",
					"862", "CP862", "IBM862", "CSPC862LATINHEBREW", "OSF1002035E",
					"863", "CP863", "IBM863", "CSIBM863", "OSF1002035F",
					"865", "CP865", "IBM865", "CSIBM865",
					"866NAV", "CP866NAV", "IBM866NAV",
					"CP1124", "CSIBM1124", "IBM-1124", "IBM1124",
					"CP1125", "RUSCII", "IBM848",
				} {
					if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("f working-tree-encoding="+encoding+"\n"), 0o600); err != nil {
						t.Fatal(err)
					}
					gitCompare(t, oracle, port, dir, string(data[:]), "hash-object", "-w", "--path=f", "--stdin")
				}
			})
			t.Run("hash-object Arabic DOS worktree encoding", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				for _, encoding := range []string{"864", "CP864", "CSIBM864", "IBM864"} {
					if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("f working-tree-encoding="+encoding+"\n"), 0o600); err != nil {
						t.Fatal(err)
					}
					for _, data := range []string{"25%", "\xb0\xc1", "\x9b"} {
						gitCompare(t, oracle, port, dir, data, "hash-object", "--path=f", "--stdin")
					}
				}
			})
			t.Run("hash-object Turkish and Greek DOS worktree encodings", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				for _, encoding := range []string{"857", "CP857", "CSIBM857", "IBM857", "OSF10020359", "869", "CP-GR", "CP869", "CSIBM869", "IBM869", "OSF10020365"} {
					if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("f working-tree-encoding="+encoding+"\n"), 0o600); err != nil {
						t.Fatal(err)
					}
					for _, data := range []string{"\xa1\xe0\xfe", "\x80", "\xd5", "\xe7"} {
						gitCompare(t, oracle, port, dir, data, "hash-object", "--path=f", "--stdin")
					}
				}
			})
			t.Run("hash-object Thai worktree encodings", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				for _, encoding := range []string{"CP874", "IBM874", "874", "WINDOWS-874", "TIS-620", "TIS620", "TIS620-0", "TIS620.2529-1", "TIS620.2533-0", "ISO-IR-166"} {
					if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("f working-tree-encoding="+encoding+"\n"), 0o600); err != nil {
						t.Fatal(err)
					}
					for _, data := range []string{"\xa1\xd2\xf0", "\x80", "\x81", "\xa0", "\xdb"} {
						gitCompare(t, oracle, port, dir, data, "hash-object", "-w", "--path=f", "--stdin")
					}
				}
			})
			t.Run("hash-object short regular stdin", func(t *testing.T) {
				f, err := os.Open(filepath.Join(top, "a.txt"))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				var want []byte
				for _, tool := range []gitTool{oracle, port} {
					if _, err := f.Seek(1, io.SeekStart); err != nil {
						t.Fatal(err)
					}
					cmd := tool.cmd("hash-object", "--stdin")
					cmd.Dir, cmd.Stdin = top, f
					output, err := cmd.CombinedOutput()
					if err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 128 {
						t.Fatalf("%s: %v (%s)", tool.name, err, output)
					}
					if want == nil {
						want = output
					} else if !bytes.Equal(want, output) {
						t.Errorf("got %q, want %q", output, want)
					}
				}
			})
			t.Run("hash-object directory stdin", func(t *testing.T) {
				input, err := os.Open(top)
				if err != nil {
					t.Fatal(err)
				}
				defer input.Close()
				for _, flags := range [][]string{nil, {"-w"}, {"-t", "bogus"}} {
					args := append([]string{"hash-object", "--stdin"}, flags...)
					var want []byte
					for _, tool := range []gitTool{oracle, port} {
						cmd := tool.cmd(args...)
						cmd.Dir, cmd.Stdin = top, input
						output, err := cmd.CombinedOutput()
						if err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 128 {
							t.Fatalf("%s %v: %v (%s)", tool.name, args, err, output)
						}
						if want == nil {
							want = output
						} else if !bytes.Equal(want, output) {
							t.Errorf("%v: got %q, want %q", args, output, want)
						}
					}
				}
			})
			t.Run("config with byte comment", func(t *testing.T) {
				path := filepath.Join(top, ".git", "config")
				original, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, append(original, []byte("\n# raw \xff\n[core]\n abbrev = 12\n")...), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.WriteFile(path, original, 0o644); err != nil {
						t.Error(err)
					}
				})
				gitCompare(t, oracle, port, top, "", "rev-parse", "--short", blob)
				gitCompare(t, oracle, port, top, "", "cat-file", "-p", blob)
			})
			for _, value := range []string{"010", "0x10", "false", "auto", "3", "08", "5\v", "5\x7f", "a\tb", "a\nb"} {
				if _, stderr, code := oracle.run(t, top, "", "config", "core.abbrev", value); code != 0 {
					t.Fatal(stderr)
				}
				gitCompare(t, oracle, port, top, "", "rev-parse", "--short", "HEAD")
				gitCompare(t, oracle, port, top, "", "rev-parse", "--short=5", "HEAD")
				gitCompare(t, oracle, port, top, "", "log", "-1", "--format=%h")
			}
			if _, stderr, code := oracle.run(t, top, "", "config", "--unset", "core.abbrev"); code != 0 {
				t.Fatal(stderr)
			}
			// The port writes a loose object, and git reads it and finds the store sound.
			text := "written by the port\n" + strings.Repeat("line\n", 4000)
			want, errText, status := oracle.run(t, top, text, "hash-object", "--stdin")
			if status != 0 || len(strings.TrimSpace(want)) != run.digits {
				t.Fatalf("git hash-object: %q, %s", want, errText)
			}
			// Preserve a temporary file that belongs to a different writer.
			fanout := filepath.Join(top, ".git", "objects", want[:2])
			if err := os.MkdirAll(fanout, 0755); err != nil {
				t.Fatal(err)
			}
			unfinished := filepath.Join(fanout, "tmp_obj_"+want[2:14])
			if err := os.WriteFile(unfinished, []byte("in progress"), 0600); err != nil {
				t.Fatal(err)
			}
			name, stderr, code := port.run(t, top, text, "hash-object", "-w", "--stdin")
			if code != 0 {
				t.Fatalf("hash-object -w: exit %d\n%s", code, stderr)
			}
			if got, err := os.ReadFile(unfinished); err != nil || string(got) != "in progress" {
				t.Fatalf("another writer's file changed: %q, %v", got, err)
			}
			if err := os.Remove(unfinished); err != nil {
				t.Fatal(err)
			}
			if name != want {
				t.Errorf("hash-object -w gave %q, and git gives %q", name, want)
			}
			if back, _, _ := oracle.run(t, top, "", "cat-file", "-p", strings.TrimSpace(name)); back != text {
				t.Errorf("git reads %d bytes from the object that the port wrote, want %d", len(back), len(text))
			}
			if out, stderr, code := oracle.run(t, top, "", "fsck", "--strict", "--no-dangling"); code != 0 {
				t.Errorf("git fsck after the write: exit %d\n%s%s", code, out, stderr)
			}
			emptyTree, _, code := oracle.run(t, top, "", "hash-object", "-t", "tree", "--stdin")
			if code != 0 {
				t.Fatal("hashing the empty tree")
			}
			for _, flag := range []string{"-e", "-t", "-s", "-p"} {
				gitCompare(t, oracle, port, top, "", "cat-file", flag, strings.TrimSpace(emptyTree))
			}
			gitCompare(t, oracle, port, top, emptyTree, "cat-file", "--batch")
			// A loose directory entry suffices for an existence query.
			absent := strings.Repeat("1", run.digits)
			path := filepath.Join(top, ".git", "objects", absent[:2], absent[2:])
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("missing", path); err != nil {
				t.Fatal(err)
			}
			gitCompare(t, oracle, port, top, "", "cat-file", "-e", absent)
			for _, format := range []string{"%(objectname)", "%(objectsize:disk):%(deltabase)"} {
				gitCompare(t, oracle, port, top, absent+"\n", "cat-file", "--batch-check="+format)
				gitCompare(t, oracle, port, top, "", "cat-file", "--batch-check="+format, "--batch-all-objects")
			}
			// The port reads the object that it wrote, and writes it one time only.
			if back, _, _ := port.run(t, top, "", "cat-file", "-p", strings.TrimSpace(name)); back != text {
				t.Errorf("the port reads %d bytes from its own object, want %d", len(back), len(text))
			}
			if again, _, code := port.run(t, top, text, "hash-object", "-w", "--stdin"); code != 0 || again != name {
				t.Errorf("the second write: exit %d, name %q", code, again)
			}
			branch := "refs/heads/sub\xfe/raw\xff"
			for _, args := range [][]string{{"update-ref", "-m", "set raw\xff ref", branch, commit}, {"symbolic-ref", "HEAD", branch}} {
				if _, stderr, code := oracle.run(t, top, "", args...); code != 0 {
					t.Fatal(stderr)
				}
			}
			for _, packed := range []bool{false, true} {
				if packed {
					if _, stderr, code := oracle.run(t, top, "", "pack-refs", "--all"); code != 0 {
						t.Fatal(stderr)
					}
				}
				gitCompare(t, oracle, port, top, "", "rev-parse", "HEAD", "main", branch, branch+"@{0}")
				gitCompare(t, oracle, port, top, "", "log", "--all", "--format=%H")
				gitCompare(t, oracle, port, top, "HEAD\nmain\n"+branch+"\n", "cat-file", "--batch-check")
			}
		})
	}
}

// gitPackedFixture makes a repository whose objects are in one packfile,
// with chains of deltas: each commit changes one more line of a file of
// 400 lines. The last commit is a merge of two parents. The packfile is
// above 1 MiB. The names are of the hash of run. It gives the path of
// the index of the packfile.
func gitPackedFixture(t *testing.T, oracle gitTool, dir string, run gitRun) string {
	t.Helper()
	must := func(args ...string) string {
		t.Helper()
		out, stderr, code := oracle.run(t, dir, "", args...)
		if code != 0 {
			t.Fatalf("git %v: exit %d\n%s", args, code, stderr)
		}
		return strings.TrimSpace(out)
	}
	gitInit(t, oracle, dir, run)
	id := []string{"-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}
	// Bytes that zlib cannot make smaller put the packfile above 1 MiB. The
	// port then reads one object at a time from the file, and it reads the
	// whole file after reads for half of the objects.
	noise := make([]byte, 3<<19)
	state := uint32(2463534242)
	for i := range noise {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		noise[i] = byte(state)
	}
	if err := os.WriteFile(filepath.Join(dir, "noise.bin"), noise, 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 9; i++ {
		var big strings.Builder
		for line := 1; line <= 400; line++ {
			if line <= i*40 && line%40 == 0 {
				fmt.Fprintf(&big, "changed at %d\n", line)
			} else {
				fmt.Fprintf(&big, "line %d of the file\n", line)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "big.txt"), []byte(big.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "small.txt"), []byte(fmt.Sprintf("v%d\n", i)), 0o644); err != nil {
			t.Fatal(err)
		}
		must("add", "-A")
		must(append(id, "commit", "-q", "-m", fmt.Sprintf("commit %d", i))...)
	}
	must("checkout", "-q", "-b", "side", "HEAD~2")
	if err := os.WriteFile(filepath.Join(dir, "side.txt"), []byte("side\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	must("add", "-A")
	must(append(id, "commit", "-q", "--date=2026-03-04T05:06:07+0530", "-m", "on the side\nin two lines\n\nbody\twith a tab\n\nlast")...)
	must("checkout", "-q", "main")
	must(append(id, "merge", "-q", "--no-ff", "-m", "merge", "side")...)
	must(append(id, "tag", "-a", "v1", "-m", "tag one")...)
	must("-c", "pack.threads=1", "gc", "-q", "--aggressive", "--prune=now")
	return gitPackIndex(t, dir)
}

// gitPackOf gives the path of the one packfile of the repository in dir.
func gitPackOf(t *testing.T, dir string) string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, ".git", "objects", "pack", "*.pack"))
	if err != nil || len(found) != 1 {
		t.Fatalf("the repository has %d packfiles, want 1", len(found))
	}
	return found[0]
}

func gitPackIndex(t *testing.T, dir string) string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, ".git", "objects", "pack", "*.idx"))
	if err != nil || len(found) != 1 {
		t.Fatalf("the fixture has %d packfiles, want 1", len(found))
	}
	if info, err := os.Stat(strings.TrimSuffix(found[0], ".idx") + ".pack"); err != nil || info.Size() <= 1<<20 {
		t.Fatalf("the packfile of the fixture is not above 1 MiB: the port does not read it in parts")
	}
	return found[0]
}

// TestSelfHostExampleGitPacked reads a repository whose objects are in a
// packfile: with deltas by offset, and then with deltas by name. Each
// command gives the output of git, and verify-pack -v gives each line of
// git for the packfile. A packfile with one changed byte is refused.
func TestSelfHostExampleGitPacked(t *testing.T) {
	oracle := gitOracle(t)
	cli := buildSelfHostCLI(t)
	for _, run := range gitRuns() {
		port := gitPort(t, cli, run.target)
		t.Run(run.target+"-"+run.format, func(t *testing.T) {
			top := t.TempDir()
			idx := gitPackedFixture(t, oracle, top, run)
			t.Run("reuse automatically named pack files", func(t *testing.T) {
				data := string(fileBytes(t, strings.TrimSuffix(idx, ".idx")+".pack"))
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				args := []string{"index-pack", "--stdin", "--rev-index"}
				want, stderr, code := oracle.run(t, dir, data, args...)
				if code != 0 {
					t.Fatal(stderr)
				}
				stem := filepath.Join(dir, ".git", "objects", "pack", "pack-"+strings.TrimSpace(strings.TrimPrefix(want, "pack\t")))
				files := make(map[string]os.FileInfo)
				for _, ext := range []string{".pack", ".rev", ".idx"} {
					path := stem + ext
					info, err := os.Stat(path)
					if err != nil {
						t.Fatal(err)
					}
					files[path] = info
				}
				out, stderr, code := port.run(t, dir, data, args...)
				if code != 0 || out != want || stderr != "" {
					t.Fatalf("index-pack returned %d, %q, %q", code, out, stderr)
				}
				for path, before := range files {
					after, err := os.Stat(path)
					if err != nil || !os.SameFile(before, after) {
						t.Fatalf("index-pack replaced %s", path)
					}
				}
			})
			t.Run("keep file ownership", func(t *testing.T) {
				data := string(fileBytes(t, strings.TrimSuffix(idx, ".idx")+".pack"))
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				args := []string{"index-pack", "--stdin", "--keep=first"}
				want, stderr, code := oracle.run(t, dir, data, args...)
				if code != 0 {
					t.Fatal(stderr)
				}
				hash := strings.TrimSpace(strings.TrimPrefix(want, "keep\t"))
				path := filepath.Join(dir, ".git", "objects", "pack", "pack-"+hash+".keep")
				ref, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				got, stderr, code := port.run(t, dir, data, args...)
				if code != 0 || got != want || stderr != "" {
					t.Fatalf("first keep: %d, %q, %q", code, got, stderr)
				}
				file, err := os.Stat(path)
				if err != nil || file.Mode().Perm() != ref.Mode().Perm() {
					t.Fatalf("keep mode differs from Git: %v, %v", file, err)
				}
				got, stderr, code = port.run(t, dir, data, "index-pack", "--stdin", "--keep=second")
				if code != 0 || got != "pack\t"+hash+"\n" || stderr != "" || string(fileBytes(t, path)) != "first\n" {
					t.Fatalf("repeated keep: %d, %q, %q", code, got, stderr)
				}
			})
			t.Run("preserve existing stdin pack destination", func(t *testing.T) {
				path := filepath.Join(top, "named.pack")
				const previous = "previous contents"
				if err := os.WriteFile(path, []byte(previous), 0o600); err != nil {
					t.Fatal(err)
				}
				pack := string(fileBytes(t, strings.TrimSuffix(idx, ".idx")+".pack"))
				for _, input := range []string{"", pack} {
					gitCompare(t, oracle, port, top, input, "index-pack", "--stdin", "named.pack")
					if got := string(fileBytes(t, path)); got != previous {
						t.Fatal("index-pack changed the existing pack")
					}
				}
			})
			t.Run("replace read-only indexes", func(t *testing.T) {
				pack := strings.TrimSuffix(idx, ".idx") + ".pack"
				dir := t.TempDir()
				for _, ext := range []string{".idx", ".rev"} {
					if err := os.WriteFile(filepath.Join(dir, "rebuilt"+ext), []byte("previous"), 0o444); err != nil {
						t.Fatal(err)
					}
				}
				output := filepath.Join(dir, "rebuilt.idx")
				for range 2 {
					if _, stderr, code := port.run(t, top, "", "index-pack", "--rev-index", "-o", output, pack); code != 0 {
						t.Fatalf("index-pack exited %d: %s", code, stderr)
					}
				}
				want := filepath.Join(dir, "expected.idx")
				if _, stderr, code := oracle.run(t, top, "", "index-pack", "--rev-index", "-o", want, pack); code != 0 {
					t.Fatal(stderr)
				}
				for _, ext := range []string{".idx", ".rev"} {
					if !bytes.Equal(fileBytes(t, filepath.Join(dir, "expected"+ext)), fileBytes(t, filepath.Join(dir, "rebuilt"+ext))) {
						t.Fatalf("rebuilt %s differs from Git", ext)
					}
				}
			})
			t.Run("enumerate packed alternate and loose objects", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				for _, data := range []string{"unreachable\x00blob", ""} {
					if _, stderr, code := oracle.run(t, dir, data, "hash-object", "-w", "--stdin"); code != 0 {
						t.Fatal(stderr)
					}
				}
				objects := filepath.Join(dir, ".git", "objects")
				rel, err := filepath.Rel(objects, filepath.Join(top, ".git", "objects"))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(objects, "info", "alternates"), []byte(rel+"\n"+rel+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				gitCompare(t, oracle, port, dir, "ignored\n", "cat-file", "--batch-check", "--batch-all-objects", "-Z")
				name, stderr, code := oracle.run(t, top, "", "rev-parse", "HEAD")
				if code != 0 {
					t.Fatal(stderr)
				}
				gitCompare(t, oracle, port, dir, "", "cat-file", "-p", strings.TrimSpace(name))
				gitCompare(t, oracle, port, dir, name[:8]+"\n", "cat-file", "--batch-check=%(objectname) %(objectsize:disk)")

				for _, mode := range []string{"--batch", "--batch-check=%(objectname)", "--batch-command"} {
					gitCompare(t, oracle, port, dir, "", "cat-file", mode, "--batch-all-objects", "--unordered", "-Z")
				}
			})
			t.Run("mixed-case loose object names", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				fanout := filepath.Join(dir, ".git", "objects", "ab")
				if err := os.Mkdir(fanout, 0o700); err != nil {
					t.Fatal(err)
				}
				for i := 0; i < 24; i++ {
					name := strings.Repeat("f", run.digits-4) + fmt.Sprintf("%02x", i)
					if i%2 == 0 {
						name = strings.ToUpper(name)
					}
					if err := os.WriteFile(filepath.Join(fanout, name), nil, 0o600); err != nil {
						t.Fatal(err)
					}
					if i%4 == 0 {
						if err := os.WriteFile(filepath.Join(fanout, strings.ToLower(name)), nil, 0o600); err != nil {
							t.Fatal(err)
						}
					}
				}
				gitCompare(t, oracle, port, dir, "", "cat-file", "--batch-check=%(objectname)", "--batch-all-objects", "--unordered")
				gitCompare(t, oracle, port, dir, "", "rev-parse", "--disambiguate=abff")
			})
			t.Run("case of alternate paths", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				parent := t.TempDir()
				var alternates []string
				for _, name := range []string{"ALT", "alt"} {
					work := filepath.Join(parent, name)
					if err := os.Mkdir(work, 0o700); os.IsExist(err) {
						t.Skip("filesystem folds case")
					} else if err != nil {
						t.Fatal(err)
					}
					gitInit(t, oracle, work, run)
					if _, stderr, code := oracle.run(t, work, name, "hash-object", "-w", "--stdin"); code != 0 {
						t.Fatal(stderr)
					}
					alternates = append(alternates, filepath.Join(work, ".git", "objects"))
				}
				if err := os.WriteFile(filepath.Join(dir, ".git", "objects", "info", "alternates"), []byte(strings.Join(alternates, "\n")+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				for _, value := range []string{"false", "true", "invalid"} {
					if _, stderr, code := oracle.run(t, dir, "", "config", "core.ignoreCase", value); code != 0 {
						t.Fatal(stderr)
					}
					gitCompare(t, oracle, port, dir, "", "cat-file", "--batch-check", "--batch-all-objects")
				}
			})
			t.Run("cached empty tree storage size", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				name, stderr, code := oracle.run(t, dir, "", "hash-object", "-t", "tree", "-w", "--stdin")
				if code != 0 {
					t.Fatal(stderr)
				}
				format := "--batch-check=%(objectsize:disk):%(deltabase)"
				gitCompare(t, oracle, port, dir, name, "cat-file", format)
				gitCompare(t, oracle, port, dir, "", "cat-file", format, "--batch-all-objects", "--unordered")
			})
			t.Run("unrelated pack directory entry", func(t *testing.T) {
				path := filepath.Join(filepath.Dir(idx), "other\xff")
				if err := os.WriteFile(path, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				defer os.Remove(path)
				gitCompare(t, oracle, port, top, "", "cat-file", "-p", "HEAD")
			})
			outside := t.TempDir()
			for _, flags := range [][]string{
				{"-s"}, {"-vs"}, {"--stat-only", "--no-verbose"},
				{"-sv", "--no-stat-only"}, {"-s", "--no-stat-only"},
				{"--stat-only=yes"}, {"--no-stat-only=yes"},
				{"--v"}, {"--s"}, {"--verb", "--no-v"}, {"--stat", "--no-s"},
				{"--o", run.format}, {"--obj=" + run.format}, {"--o=invalid", "--no-o"},
				{"--v=yes"}, {"--no-stat=yes"}, {"--no-obj=bad"},
				{"-vx"}, {"-vé"}, {"-\x01"}, {"-ve"}, {"-ver"}, {"-stat-only"},
				{"-object-format"}, {"-no-verbose"}, {"-object-format=sha1"},
				{"--unknown"}, {"--unknown=x"}, {"---a"}, {"--x\x01"},
				{"--n"}, {"--no"}, {"--no-"}, {"--no-=x"}, {"--=x"}, {"--no=x"},
				{"-v-verbose"}, {"-v\t"}, {"-v\n"},
			} {
				args := append([]string{"verify-pack"}, flags...)
				gitCompare(t, oracle, port, top, "", append(args, idx)...)
			}
			gitCompare(t, oracle, port, top, "", "verify-pack", "-s", "missing.idx")
			gitCompare(t, oracle, port, top, "", "verify-pack", "-v", "--no-verbose", idx)
			gitCompare(t, oracle, port, top, "", "verify-pack", "--no-verbose", "--verbose", idx)
			gitCompare(t, oracle, port, top, "", "verify-pack", "--verbose=yes", idx)
			gitCompare(t, oracle, port, top, "", "verify-pack", "--no-verbose=no", idx)
			gitCompare(t, oracle, port, outside, "", "index-pack", "--object-format=")
			gitCompare(t, oracle, port, outside, "", "index-pack", "--object-format=unknown", "--object-format="+run.format, "p.pack")
			gitCompare(t, oracle, port, outside, "", "verify-pack", "-v", "--object-format", run.format, idx)
			gitCompare(t, oracle, port, outside, "", "verify-pack", "--object-format="+run.format, idx)
			gitCompare(t, oracle, port, outside, "", "verify-pack", "-v", "--object-format=unknown", idx, idx)
			gitCompare(t, oracle, port, top, "", "verify-pack", "--object-format=unknown", "--no-object-format", idx)
			compare := func(stdin string, args ...string) string {
				t.Helper()
				wantOut, wantErr, wantCode := oracle.run(t, top, stdin, args...)
				gotOut, gotErr, gotCode := port.run(t, top, stdin, args...)
				if gotOut != wantOut || gotErr != wantErr || gotCode != wantCode {
					t.Errorf("git %v:\n got exit %d, stdout %q, stderr %q\nwant exit %d, stdout %q, stderr %q", args, gotCode, gotOut, gotErr, wantCode, wantOut, wantErr)
				}
				return wantOut
			}
			check := func(idx string) {
				t.Helper()
				listing := compare("", "verify-pack", "-v", idx)
				if !strings.Contains(listing, "chain length = 2:") {
					t.Errorf("the fixture has no chain of two deltas:\n%s", listing)
				}
				compare("", "verify-pack", idx)
				compare("", "verify-pack", "-v", strings.TrimSuffix(idx, ".idx")+".pack")
				compare("", "verify-pack", "-v", strings.TrimSuffix(idx, ".idx"))
				var names strings.Builder
				for _, line := range strings.Split(listing, "\n") {
					if f := strings.Fields(line); len(f) >= 5 && len(f[0]) == run.digits {
						names.WriteString(f[0] + "\n")
						compare("", "cat-file", "-t", f[0])
						compare("", "cat-file", "-p", f[0][:9])
					}
				}
				compare(names.String()+"nosuch\n", "cat-file", "--batch-check")
				compare(names.String(), "cat-file", "--batch")
				compare(names.String(), "cat-file", "--batch-check=%(objectname) %(objectsize:disk) %(deltabase)")
				compare("", "rev-parse", "HEAD", "main", "v1", "tags/v1")
				compare("", "rev-parse", "--short", "HEAD")
				compare("", "cat-file", "-p", "HEAD")
				compare("", "cat-file", "-p", "v1")
				compare("", "rev-parse", "HEAD^", "HEAD^1", "HEAD^2", "HEAD~2", "HEAD^^", "HEAD^2~1", "HEAD^2^{tree}", "v1^{}", "v1~3", "HEAD^0", "HEAD~4:small.txt", "side^:big.txt")
				compare("", "rev-parse", "HEAD^3")
				compare("", "rev-parse", "HEAD~99")
				compare("", "cat-file", "-p", "HEAD^2")
				compare("", "cat-file", "-p", "HEAD~5:small.txt")
				compare("", "ls-tree", "-l", "HEAD")
				compare("", "ls-tree", "-r", "HEAD^2")
				compare("", "log")
				compare("", "log", "--oneline")
				compare("", "log", "-n", "3", "--format=%h %p|%an %ad|%cd|%s|%b")
				compare("", "log", "-2", "side")
				compare("", "log", "--max-count=4", "--pretty=format:%B|", "HEAD~1")
				compare("", "log", "--format=%t %T", "v1")

				// index-pack: the index and the reverse index have the bytes of git.
				data, err := os.ReadFile(strings.TrimSuffix(idx, ".idx") + ".pack")
				if err != nil {
					t.Fatal(err)
				}
				made := map[string]string{}
				for _, tool := range []gitTool{oracle, port} {
					dir := t.TempDir()
					if err := os.WriteFile(filepath.Join(dir, "p.pack"), data, 0o644); err != nil {
						t.Fatal(err)
					}
					// With no repository, index-pack has SHA-1 names.
					if run.format != "sha1" {
						if out, _, code := tool.run(t, dir, "", "index-pack", "p.pack"); code != 128 || out != "" {
							t.Errorf("%s index-pack of a %s packfile with no repository: exit %d, stdout %q, want exit 128", tool.name, run.format, code, out)
						}
					}
					for _, args := range [][]string{{"index-pack", "p.pack"}, {"index-pack", "-o", "q.idx", "p.pack"}, {"index-pack", "-o", "q.other", "p.pack"}, {"index-pack", "nosuch.pack"}} {
						args = append([]string{args[0], "--object-format=" + run.format}, args[1:]...)
						out, stderr, code := tool.run(t, dir, "", args...)
						made[tool.name] += fmt.Sprintf("%v: %d %q %q\n", args, code, out, stderr)
					}
					for _, name := range []string{"p.idx", "p.rev", "q.idx", "q.rev"} {
						b, err := os.ReadFile(filepath.Join(dir, name))
						if err != nil {
							t.Fatalf("%s index-pack made no %s: %v", tool.name, name, err)
						}
						made[tool.name] += fmt.Sprintf("%s: %x\n", name, b)
					}
				}
				if made[port.name] != made[oracle.name] {
					t.Errorf("index-pack:\n got %s\nwant %s", made[port.name], made[oracle.name])
				}
			}
			check(idx)
			gitIndexPackCases(t, oracle, port, fileBytes(t, strings.TrimSuffix(idx, ".idx")+".pack"), run.format)
			if _, stderr, code := oracle.run(t, top, "", "-c", "repack.useDeltaBaseOffset=false", "repack", "-q", "-a", "-d", "-f", "--depth=10"); code != 0 {
				t.Fatalf("git repack: exit %d\n%s", code, stderr)
			}
			idx = gitPackIndex(t, top)
			check(idx)
			compare("", "verify-pack", "-v", "nosuch.idx")
			emptyHash, stderr, code := oracle.run(t, top, "", "pack-objects", "empty")
			if code != 0 {
				t.Fatalf("creating empty pack: %s", stderr)
			}
			emptyIndex := "empty-" + strings.TrimSpace(emptyHash) + ".idx"
			compare("", "verify-pack", "-v", "--", emptyIndex)
			compare("", "verify-pack", "--", emptyIndex)
			compare("", "verify-pack", "-v", "--", emptyIndex, "nosuch.idx")
			compare("", "verify-pack", "--end-of-options", emptyIndex)
			compare("", "verify-pack", "--end-of-options")
			compare("", "verify-pack", "-vh", emptyIndex)
			compare("", "verify-pack", emptyIndex, "--help-all")
			compare("", "verify-pack", emptyIndex, "--help")
			compare("", "verify-pack", "-v", "--help")
			compare("", "verify-pack", "--", "--help")
			compare("", "verify-pack", "-v", "--end-of-options", emptyIndex, "--verbose", emptyIndex)
			compare("", "verify-pack", "-s", "--", "--object-format=unknown")
			compare("", "verify-pack", "-v", "-")

			// Without the reverse index of git, the port sorts the offsets of the index.
			revs, err := filepath.Glob(filepath.Join(top, ".git", "objects", "pack", "*.rev"))
			if err != nil || len(revs) != 1 {
				t.Fatalf("the fixture has %d reverse indexes, want 1", len(revs))
			}
			if err := os.Remove(revs[0]); err != nil {
				t.Fatal(err)
			}
			compare("", "log", "--format=%h %p %s")
			compare("", "ls-tree", "-r", "-l", "HEAD")
			compare("", "cat-file", "-p", "HEAD~3:big.txt")

			// With 16,384 packed objects or more, git gives 8 digits to a short name.
			many := filepath.Join(t.TempDir(), "many")
			if err := os.Mkdir(many, 0o755); err != nil {
				t.Fatal(err)
			}
			var stream, files strings.Builder
			for i := 1; i <= 16400; i++ {
				fmt.Fprintf(&stream, "blob\nmark :%d\ndata %d\n%d\n", i, len(fmt.Sprint(i)), i)
				fmt.Fprintf(&files, "M 100644 :%d f%d\n", i, i)
			}
			stream.WriteString("commit refs/heads/main\ncommitter T <t@example.com> 1700000000 +0000\ndata 4\nmany\n" + files.String())
			for _, step := range []struct {
				stdin string
				args  []string
			}{{"", []string{"init", "-q", "-b", "main", "--object-format=" + run.format, "."}}, {stream.String(), []string{"fast-import", "--quiet"}}, {"", []string{"repack", "-q", "-a", "-d"}}} {
				if _, stderr, code := oracle.run(t, many, step.stdin, step.args...); code != 0 {
					t.Fatalf("git %v: exit %d\n%s", step.args, code, stderr)
				}
			}
			if out, _, _ := oracle.run(t, many, "", "rev-parse", "--short", "HEAD"); len(strings.TrimSpace(out)) != 8 {
				t.Fatalf("git gives %q as the short name: the fixture does not have 8 digits", out)
			}

			// index-pack of 16,402 objects: each CPU makes the names of one part.
			if out, stderr, code := oracle.run(t, many, "", "index-pack", "-o", "by-git.idx", gitPackOf(t, many)); code != 0 {
				t.Fatalf("git index-pack: exit %d\n%s%s", code, out, stderr)
			}
			if out, stderr, code := port.run(t, many, "", "index-pack", "-o", "by-fern.idx", gitPackOf(t, many)); code != 0 {
				t.Fatalf("fern git index-pack: exit %d\n%s%s", code, out, stderr)
			}
			for _, ext := range []string{".idx", ".rev"} {
				want, err := os.ReadFile(filepath.Join(many, "by-git"+ext))
				if err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(filepath.Join(many, "by-fern"+ext))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("index-pack of the store of many objects: %s differs from that of git (%d and %d bytes)", ext, len(got), len(want))
				}
			}

			// A shallow clone: a commit at its edge has no parent.
			shallow := filepath.Join(t.TempDir(), "shallow")
			if _, stderr, code := oracle.run(t, top, "", "clone", "-q", "--depth=3", "file://"+top, shallow); code != 0 {
				t.Fatalf("git clone: exit %d\n%s", code, stderr)
			}
			for _, c := range []struct {
				dir  string
				args []string
			}{
				{many, []string{"rev-parse", "--short", "HEAD"}},
				{many, []string{"log", "--format=%h %t"}},
				{shallow, []string{"log", "--format=%h %p %s"}},
				{shallow, []string{"log", "--oneline", "HEAD~2"}},
				{shallow, []string{"rev-parse", "HEAD~2"}},
				{shallow, []string{"rev-parse", "HEAD~3"}},
			} {
				wantOut, wantErr, wantCode := oracle.run(t, c.dir, "", c.args...)
				gotOut, gotErr, gotCode := port.run(t, c.dir, "", c.args...)
				if gotOut != wantOut || gotErr != wantErr || gotCode != wantCode {
					t.Errorf("git %v in %s:\n got exit %d, stdout %q, stderr %q\nwant exit %d, stdout %q, stderr %q", c.args, filepath.Base(c.dir), gotCode, gotOut, gotErr, wantCode, wantOut, wantErr)
				}
			}

			// Git prints the object listing before reporting a bad index trailer.
			originalIndex := fileBytes(t, idx)
			changedIndex := bytes.Clone(originalIndex)
			changedIndex[len(changedIndex)-1] ^= 1
			rewriteFile(t, idx, changedIndex)
			compare("", "verify-pack", idx)
			compare("", "verify-pack", "-v", idx)
			compare("", "verify-pack", "-s", idx)
			rewriteFile(t, idx, originalIndex)

			// A valid index checksum must not hide a bad CRC for an object.
			width := run.digits / 2
			count := int(binary.BigEndian.Uint32(originalIndex[1028:1032]))
			badCRC := bytes.Clone(originalIndex)
			badCRC[1032+count*width] ^= 1
			trailer := len(badCRC) - width
			copy(badCRC[trailer:], gitValidationHash(run.format, badCRC[:trailer]))
			rewriteFile(t, idx, badCRC)
			compare("", "verify-pack", idx)
			compare("", "verify-pack", "-v", idx)
			compare("", "verify-pack", "-s", idx)
			rewriteFile(t, idx, originalIndex)

			// Git reconstructs the listing from packed data when the index points
			// at the wrong object or one byte past the start of an entry.
			for _, at := range []int{1032 + width - 1, 1032 + count*(width+4) + 3} {
				badEntry := bytes.Clone(originalIndex)
				badEntry[at] ^= 1
				copy(badEntry[trailer:], gitValidationHash(run.format, badEntry[:trailer]))
				rewriteFile(t, idx, badEntry)
				compare("", "verify-pack", idx)
				compare("", "verify-pack", "-v", idx)
				compare("", "verify-pack", "-s", idx)
				gitCompare(t, oracle, port, outside, "", "verify-pack", "--object-format="+run.format, idx)
				gitCompare(t, oracle, port, outside, "", "verify-pack", "-v", "--object-format="+run.format, idx)
			}
			rewriteFile(t, idx, originalIndex)

			// Match the diagnostic for damage to the header, an object, or the trailer.
			packed := strings.TrimSuffix(idx, ".idx") + ".pack"
			data, err := os.ReadFile(packed)
			if err != nil {
				t.Fatal(err)
			}
			for _, offset := range []int{0, 6} {
				changed := bytes.Clone(data)
				changed[offset] ^= 1
				rewriteFile(t, packed, changed)
				compare("", "verify-pack", "-v", idx)
				compare("", "cat-file", "--batch-check=%(objectname)", "--batch-all-objects")
				compare("", "cat-file", "--batch-check=%(objectname)", "--batch-all-objects", "--unordered")
			}
			rewriteFile(t, packed, data)

			// Verify the damaged copy while the repository still has a sound pack.
			copyBase := filepath.Join(t.TempDir(), "copy")
			if err := os.WriteFile(copyBase+".idx", fileBytes(t, idx), 0o644); err != nil {
				t.Fatal(err)
			}
			badSum := bytes.Clone(data)
			badSum[len(badSum)-1] ^= 0x40
			for _, changed := range [][]byte{data[:len(data)-1], append(bytes.Clone(data), 0), badSum} {
				if err := os.WriteFile(copyBase+".pack", changed, 0o644); err != nil {
					t.Fatal(err)
				}
				compare("", "verify-pack", copyBase+".idx")
				compare("", "verify-pack", "-v", copyBase+".idx")
			}
			data[len(data)/2] ^= 0x40
			rewriteFile(t, packed, data)
			compare("", "verify-pack", idx)
			compare("", "verify-pack", "-v", idx)
		})
	}
}

// fileBytes gives the bytes of a file.
// rewriteFile writes data to path, a file that git can make read-only.
func rewriteFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
