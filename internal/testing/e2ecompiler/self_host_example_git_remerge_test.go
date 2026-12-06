package e2ecompiler

import (
	"encoding/hex"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// gitRemergeCases are the forms of `log` with the diff of a merge against
// the merge of its two parents: the option and its other spellings, each
// form of the diff, the options that select and hide the changes, the
// forms of the text of a commit, and the other diffs of a merge after or
// before the option. The last cases are the other diffs of a merge with
// no form of the diff, with the pickaxe and with an ancestry path.
var gitRemergeCases = []string{
	"log --remerge-diff", "log --diff-merges=remerge", "log --diff-merges=r", "log --remerge-diff --all", "log --diff-merges=remerge --all",
	"log --remerge-diff --all --stat", "log --remerge-diff --all --raw", "log --remerge-diff --all --numstat --shortstat --format=%s",
	"log --remerge-diff --all --summary --format=%h", "log --remerge-diff --all --patch-with-stat", "log --remerge-diff --all --stat --summary --raw -p",
	"log --remerge-diff --all --name-only --oneline", "log --remerge-diff --all --name-status --format=%h", "log --remerge-diff --all -s",
	"log --remerge-diff --all --check", "log --diff-merges=remerge --all --stat", "log --diff-merges=r --all --name-status",
	"log --remerge-diff --all --oneline", "log --remerge-diff --all --format=", "log --remerge-diff --all --format=%h%x20%s",
	"log --remerge-diff --all --pretty=raw --parents", "log --remerge-diff --all --pretty=fuller", "log --remerge-diff --all --graph",
	"log --remerge-diff --all --graph --oneline --stat", "log --diff-merges=remerge --all --graph --oneline", "log --remerge-diff --all --color",
	"log --remerge-diff --all --color --color-moved", "log --remerge-diff --all --word-diff", "log --remerge-diff --all --color --graph --oneline",
	"log --remerge-diff --all -U0", "log --remerge-diff --all -U1 --no-renames", "log --remerge-diff --all -M20% --oneline",
	"log --remerge-diff --all -C --name-status", "log --remerge-diff --all --no-prefix --full-index", "log --remerge-diff --all --abbrev=12 --oneline --raw",
	"log --remerge-diff --all --src-prefix=x/ --dst-prefix=y/ -U5", "log --remerge-diff --all --histogram", "log --remerge-diff --all --patience --inter-hunk-context=2",
	"log --remerge-diff --all --text", "log --remerge-diff --all --oneline -S RESOLVED", "log --remerge-diff --all --oneline -S evil",
	"log --remerge-diff --all --oneline -G ^one", "log --remerge-diff --all --oneline -S nosuchtext", "log --remerge-diff --all --format=%h -- text.txt",
	"log --remerge-diff --all --format=%h -- dir moved-dir", "log --remerge-diff --all --oneline -- gone.txt", "log --remerge-diff --all --oneline -- r1.txt r2.txt",
	"log --remerge-diff --all --full-diff --format=%h -- text.txt",
	"log --remerge-diff --all --parents --format=%h -- text.txt", "log --remerge-diff --all --simplify-merges --format=%h -- text.txt dir",
	"log --remerge-diff --all --merges", "log --remerge-diff --all --no-merges --oneline", "log --remerge-diff --all --min-parents=3",
	"log --remerge-diff --all --first-parent", "log --first-parent --remerge-diff clean-1", "log --remerge-diff --all --date-order --format=%h",
	"log --remerge-diff --all --topo-order --oneline", "log --remerge-diff -n 3 --skip=1 --all", "log --remerge-diff content-1 --not base",
	"log --remerge-diff -m --all --format=%h", "log -m --remerge-diff --all --format=%h", "log --remerge-diff -c --all --format=%h",
	"log -c --remerge-diff --all --format=%h", "log --cc --diff-merges=remerge --all --format=%h", "log --remerge-diff --cc --all --format=%h",
	"log --remerge-diff --dd --all --format=%h", "log --dd --remerge-diff --all --format=%h", "log --remerge-diff --no-diff-merges --all --format=%h",
	"log --no-diff-merges --remerge-diff --all --format=%h", "log --remerge-diff --diff-merges=off --all --format=%h",
	"log --remerge-diff --diff-merges=1 --all --format=%h", "log --diff-merges=separate --diff-merges=remerge --all --format=%h",
	"log --remerge-diff --diff-merges=on --all --format=%h", "log --remerge-diff --diff-merges=m --all --stat --format=%h",
	"log --diff-merges=bogus", "log --remerge-diff -p --all --format=%h", "log -p --diff-merges=remerge --all --format=%h",
	// The diffs of a merge that an earlier option of the same kind set.
	"log -c -m --all --format=%h", "log --cc --diff-merges=off --all --format=%h", "log --dd --no-diff-merges --all --format=%h",
	"log --cc -m -p --all --format=%h",
	// With no form of the diff, a merge shows one time for each parent
	// with a change, and a merge with a combined diff always shows.
	"log --diff-merges=separate -s --oneline --all", "log --diff-merges=m -s --all -n 6", "log --diff-merges=separate -s --graph --oneline --all",
	"log --diff-merges=on -s --format=%h%x20%p --all -- dir", "log -m --oneline -S evil --all", "log -m --all --graph -S line --oneline",
	"log -c --oneline -S evil --all", "log --cc --oneline -S nosuchtext --all", "log -c -p --oneline -S RESOLVED --all",
	"log --cc --stat --oneline -S line --all", "log -c --all --graph -S line --oneline",
	// A parent that is not on the ancestry path can make a merge the same
	// as its other parents for the paths.
	"log --all --ancestry-path cross-2~1..cross-3 --oneline -- cross-ren.txt", "log --ancestry-path base..cross-4 --oneline -m -- text.txt",
	"log --remerge-diff --ancestry-path cross-1..cross-3 --format=%h -- text.txt",
	// A diff from each parent keeps each merge in a walk with paths.
	"log -m --all --oneline -- gone.txt", "log --diff-merges=separate --all --oneline -- text.txt", "log --dd --all --oneline -- text.txt",
	"log --diff-merges=first-parent --all --format=%h -- dir", "log -m --all --name-status --format=%h -- r1.txt",
}

// gitRemergeRepo makes the commits of a repository for the cases of
// `--remerge-diff`. Each commit is one hour after the commit before it.
type gitRemergeRepo struct {
	t      *testing.T
	oracle gitTool
	dir    string
	when   int
}

// try runs git and gives its output and its exit status.
func (g *gitRemergeRepo) try(args ...string) (string, int) {
	g.t.Helper()
	cmd := g.oracle.cmd(args...)
	cmd.Dir = g.dir
	stamp := fmt.Sprintf("%d +0000", g.when)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "LC_ALL=C",
		"GIT_AUTHOR_NAME=A", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=C", "GIT_COMMITTER_EMAIL=c@example.com",
		"GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp, "GIT_MERGE_AUTOEDIT=no")
	out, err := cmd.CombinedOutput()
	if ee, ok := err.(*exec.ExitError); ok {
		return string(out), ee.ExitCode()
	}
	if err != nil {
		g.t.Fatalf("git %v: %v", args, err)
	}
	return string(out), 0
}

func (g *gitRemergeRepo) git(args ...string) string {
	g.t.Helper()
	out, code := g.try(args...)
	if code != 0 {
		g.t.Fatalf("git %v: exit %d\n%s", args, code, out)
	}
	return strings.TrimSpace(out)
}

func (g *gitRemergeRepo) write(name, text string) {
	g.t.Helper()
	path := filepath.Join(g.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		g.t.Fatal(err)
	}
	os.Remove(path)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		g.t.Fatal(err)
	}
}

func (g *gitRemergeRepo) link(name, target string) {
	g.t.Helper()
	path := filepath.Join(g.dir, name)
	os.RemoveAll(path)
	if err := os.Symlink(target, path); err != nil {
		g.t.Fatal(err)
	}
}

// move renames a file or a directory, as `git mv` does.
func (g *gitRemergeRepo) move(from, to string) {
	g.t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(g.dir, to)), 0o755); err != nil {
		g.t.Fatal(err)
	}
	g.git("mv", from, to)
}

func (g *gitRemergeRepo) mode(name string, mode os.FileMode) {
	g.t.Helper()
	if err := os.Chmod(filepath.Join(g.dir, name), mode); err != nil {
		g.t.Fatal(err)
	}
}

func (g *gitRemergeRepo) commit(msg string) {
	g.t.Helper()
	g.when += 3600
	g.git("add", "-A")
	g.git("commit", "-q", "--allow-empty", "-m", msg)
}

// merge merges the commits `others` into the current branch. A merge
// with conflicts keeps the files that git leaves in the worktree, and
// `resolve`, when it is not nil, then changes them.
func (g *gitRemergeRepo) merge(msg string, resolve func(), others ...string) {
	g.t.Helper()
	g.when += 3600
	g.try(append([]string{"merge", "-q", "--no-ff", "--no-commit"}, others...)...)
	if _, code := g.try("rev-parse", "-q", "--verify", "MERGE_HEAD"); code != 0 {
		g.t.Fatalf("git did not start the merge %q", msg)
	}
	if resolve != nil {
		resolve()
	}
	g.git("add", "-A")
	g.git("commit", "-q", "-m", msg)
}

// scenario makes the branches NAME-1 and NAME-2 from the commit `from`
// with the changes of `one` and of `two`, and merges NAME-2 into NAME-1.
func (g *gitRemergeRepo) scenario(name, from string, one, two, resolve func()) {
	g.t.Helper()
	g.git("checkout", "-q", "-b", name+"-1", from)
	one()
	g.commit(name + " one")
	g.git("checkout", "-q", "-b", name+"-2", from)
	two()
	g.commit(name + " two")
	g.git("checkout", "-q", name+"-1")
	g.merge("merge of "+name, resolve, name+"-2")
}

func gitRemergeLines(prefix string, n int, changed map[int]string) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		if text, ok := changed[i]; ok {
			b.WriteString(text + "\n")
		} else {
			fmt.Fprintf(&b, "%s %d\n", prefix, i)
		}
	}
	return b.String()
}

// gitRemergeFixture makes a repository with each kind of merge of two
// parents: a clean merge, conflicts of content that the merge resolved,
// a merge that changes a file that no parent changed, the conflicts of
// added, deleted and renamed files, of a binary file, of modes, of links
// and of kinds of entry, a file and a directory at one path, renamed
// directories with a file in the way of their new place, two merge bases,
// and an octopus merge. The branch `main`
// keeps the commit `base` and has the directory `sub`.
func gitRemergeFixture(t *testing.T, oracle gitTool, dir string, run gitRun) *gitRemergeRepo {
	t.Helper()
	g := &gitRemergeRepo{t: t, oracle: oracle, dir: dir, when: 1700000000}
	gitInit(t, oracle, dir, run)
	text := func(changed map[int]string) string { return gitRemergeLines("line", 20, changed) }
	other := func(changed map[int]string) string { return gitRemergeLines("row", 15, changed) }
	g.write("text.txt", text(nil))
	g.write("keep.txt", "keep\n")
	g.write("gone.txt", "one\ntwo\nthree\n")
	g.write("ren.txt", other(nil))
	g.write("bin.dat", "bin\x00ary\x01\x02")
	g.write("tool.sh", "#!/bin/sh\necho tool\n")
	g.link("link", "first")
	g.write("dir/a.txt", gitRemergeLines("a", 12, nil))
	g.write("dir/b.txt", gitRemergeLines("b", 12, nil))
	g.write("dir/c.txt", gitRemergeLines("c", 12, nil))
	g.write("sub/x.txt", "x\n")
	g.write("union.txt", "u1\nu2\nu3\n")
	g.write("plain.txt", "p1\np2\np3\n")
	g.write("wide.txt", "w1\nw2\nw3\n")
	g.write("noeol.txt", "n1\nn2\nn3")
	g.commit("base")
	g.git("tag", "base")

	g.scenario("clean", "base", func() { g.write("text.txt", text(map[int]string{2: "one top"})) },
		func() { g.write("text.txt", text(map[int]string{19: "two bottom"})) }, nil)
	g.scenario("content", "base", func() { g.write("text.txt", text(map[int]string{10: "one ten", 11: "same"})) },
		func() { g.write("text.txt", text(map[int]string{10: "two ten", 11: "same"})) },
		func() { g.write("text.txt", text(map[int]string{10: "RESOLVED", 11: "same"})) })
	g.scenario("markers", "base", func() { g.write("text.txt", text(map[int]string{5: "one five", 15: "one fifteen"})) },
		func() { g.write("text.txt", text(map[int]string{5: "two five", 16: "two sixteen"})) }, nil)
	g.scenario("evil", "base", func() { g.write("text.txt", text(map[int]string{3: "one three"})) },
		func() { g.write("dir/a.txt", gitRemergeLines("a", 12, map[int]string{6: "two six"})) },
		func() { g.write("keep.txt", "evil\n") })
	g.scenario("addadd", "base", func() { g.write("new.txt", "top\none\nend\n"); g.write("same.txt", "same\n") },
		func() { g.write("new.txt", "top\ntwo\nend\n"); g.write("same.txt", "same\n") }, nil)
	g.scenario("moddel", "base", func() { g.write("gone.txt", "one\ntwo\nthree\nfour\n") },
		func() { os.Remove(filepath.Join(dir, "gone.txt")) }, nil)
	g.scenario("delmod", "base", func() { os.Remove(filepath.Join(dir, "gone.txt")) },
		func() { g.write("gone.txt", "one\n2\nthree\n") }, func() { os.Remove(filepath.Join(dir, "gone.txt")) })
	g.scenario("rename", "base", func() { g.move("ren.txt", "moved.txt") },
		func() { g.write("ren.txt", other(map[int]string{4: "two four"})) }, nil)
	g.scenario("renamed-conflict", "base",
		func() { g.move("ren.txt", "moved.txt"); g.write("moved.txt", other(map[int]string{4: "one four"})) },
		func() { g.write("ren.txt", other(map[int]string{4: "two four"})) }, nil)
	g.scenario("rename12", "base", func() { g.move("ren.txt", "r1.txt") }, func() { g.move("ren.txt", "r2.txt") }, nil)
	g.scenario("rename12-content", "base",
		func() { g.move("ren.txt", "r1.txt"); g.write("r1.txt", other(map[int]string{7: "one seven"})) },
		func() { g.move("ren.txt", "r2.txt"); g.write("r2.txt", other(map[int]string{7: "two seven"})) }, nil)
	g.scenario("rename11", "base",
		func() { g.move("ren.txt", "r1.txt"); g.write("r1.txt", other(map[int]string{2: "one two"})) },
		func() { g.move("ren.txt", "r1.txt"); g.write("r1.txt", other(map[int]string{2: "two two"})) }, nil)
	g.scenario("rename-delete", "base", func() { g.move("ren.txt", "r3.txt") }, func() { os.Remove(filepath.Join(dir, "ren.txt")) }, nil)
	g.scenario("rename-add", "base", func() { g.move("ren.txt", "col.txt") },
		func() {
			g.write("col.txt", "another\nfile\n")
			g.write("ren.txt", other(map[int]string{9: "two nine"}))
		}, nil)
	g.scenario("rename-add-conflict", "base", func() { g.move("ren.txt", "col.txt"); g.write("col.txt", other(map[int]string{9: "one nine"})) },
		func() {
			g.write("col.txt", "another\nfile\n")
			g.write("ren.txt", other(map[int]string{9: "two nine"}))
		}, nil)
	g.scenario("rename21", "base", func() { g.move("ren.txt", "one-place.txt") }, func() { g.move("text.txt", "one-place.txt") }, nil)
	g.scenario("binary", "base", func() { g.write("bin.dat", "bin\x00one") }, func() { g.write("bin.dat", "bin\x00two") }, nil)
	g.scenario("mode", "base", func() { g.mode("tool.sh", 0o755) }, func() { g.write("tool.sh", "#!/bin/sh\necho tool two\n") }, nil)
	g.scenario("mode-content", "base", func() {
		g.mode("tool.sh", 0o755)
		g.write("tool.sh", "#!/bin/sh\necho one\n")
		g.mode("tool.sh", 0o755)
	},
		func() { g.write("tool.sh", "#!/bin/sh\necho two\n") }, nil)
	g.scenario("links", "base", func() { g.link("link", "one") }, func() { g.link("link", "two") }, nil)
	g.scenario("kinds", "base", func() { g.link("thing", "target") }, func() { g.write("thing", "a file\n") }, nil)
	g.scenario("link-file", "base", func() { g.link("text.txt", "elsewhere") }, func() { g.write("text.txt", text(map[int]string{8: "two eight"})) }, nil)
	g.scenario("file-dir", "base", func() { os.RemoveAll(filepath.Join(dir, "dir")); g.write("dir", "now a file\n") },
		func() { g.write("dir/a.txt", gitRemergeLines("a", 12, map[int]string{3: "two three"})) }, nil)
	g.scenario("dir-file", "base", func() { g.write("place/in.txt", "in\n") }, func() { g.write("place", "a file\n") }, nil)
	g.scenario("dir-gone", "base", func() { g.write("text.txt", text(map[int]string{1: "one one"})); g.write("keep.txt", "one\n") },
		func() {
			os.Remove(filepath.Join(dir, "text.txt"))
			os.Remove(filepath.Join(dir, "sub/x.txt"))
			g.write("sub/x.txt/deep", "deep\n")
		}, nil)
	g.scenario("dir-rename", "base", func() { g.move("dir", "moved-dir") }, func() { g.write("dir/new.txt", "new\n") }, nil)
	g.scenario("dir-rename-edit", "base",
		func() {
			g.move("dir", "moved-dir")
			g.write("moved-dir/a.txt", gitRemergeLines("a", 12, map[int]string{2: "one two"}))
		},
		func() {
			g.write("dir/b.txt", gitRemergeLines("b", 12, map[int]string{5: "two five"}))
			g.write("dir/deep/new.txt", "deep\n")
			g.move("dir/c.txt", "dir/d.txt")
		}, nil)
	g.scenario("dir-rename-way", "base", func() { g.move("dir", "moved-dir"); g.write("moved-dir/new.txt", "one\n") },
		func() { g.write("dir/new.txt", "two\n") }, nil)
	g.scenario("dir-rename-existing", "base", func() { g.move("dir", "moved-dir") },
		func() { g.write("dir/new.txt", "two\n"); g.write("moved-dir/new.txt", "also two\n") }, nil)
	g.scenario("dir-rename-collide", "base", func() { g.move("dir", "joined"); g.move("sub/x.txt", "joined/x.txt") },
		func() { g.write("dir/same.txt", "of dir\n"); g.write("sub/same.txt", "of sub\n") }, nil)
	g.scenario("dir-split", "base", func() {
		g.move("dir/a.txt", "left/a.txt")
		g.move("dir/b.txt", "right/b.txt")
		os.Remove(filepath.Join(dir, "dir/c.txt"))
	},
		func() { g.write("dir/new.txt", "new\n") }, nil)
	// Paths that git quotes, and a `/` in the name of a parent, which is
	// in the new path of a file that moves.
	g.scenario("with/slash", "base",
		func() {
			g.write("sp ace.txt", "top\none\n")
			g.write("caf\xc3\xa9", "top\none\n")
			g.link("t\tb", "target")
		},
		func() {
			g.write("sp ace.txt", "top\ntwo\n")
			g.write("caf\xc3\xa9", "top\ntwo\n")
			g.write("t\tb", "a file\n")
		}, nil)
	g.scenario("empty", "base", func() { g.write("empty-one", ""); os.Remove(filepath.Join(dir, "keep.txt")) },
		func() { g.write("empty-two", ""); g.write("keep.txt", "keep\nmore\n") }, nil)
	g.scenario("noeol", "base", func() { g.write("noeol.txt", "n1\nn2\none") }, func() { g.write("noeol.txt", "n1\nn2\ntwo") }, nil)
	g.scenario("attributes", "base",
		func() {
			g.write("union.txt", "u1\none\nu3\n")
			g.write("plain.txt", "p1\none\np3\n")
			g.write("wide.txt", "w1\none\nw3\n")
		},
		func() {
			g.write("union.txt", "u1\ntwo\nu3\n")
			g.write("plain.txt", "p1\ntwo\np3\n")
			g.write("wide.txt", "w1\ntwo\nw3\n")
		}, nil)

	// The source of a rename has the same score for two added files of
	// two directories that git walks after the others: the order of its
	// table of directories selects the rename.
	for _, pair := range [][2]string{{"aa", "zz"}, {"d1", "d2"}, {"lib", "src"}} {
		name := "tie-" + pair[0]
		g.git("checkout", "-q", "-b", name, "base")
		g.write(pair[0]+"/keep", "keep\n")
		g.write(pair[1]+"/keep", "keep\n")
		g.commit(name + " base")
		g.scenario(name, name, func() { g.write("ren.txt", other(map[int]string{3: "one three"})) },
			func() {
				os.Remove(filepath.Join(dir, "ren.txt"))
				g.write(pair[0]+"/new.txt", other(map[int]string{3: "two three"})+"more\n")
				g.write(pair[1]+"/new.txt", other(map[int]string{3: "two three"})+"more\n")
			}, nil)
	}
	// git does the merge of the trees a second time when the walk of the
	// deferred directories gives three times the paths.
	g.git("checkout", "-q", "-b", "again", "base")
	g.write("deep/x/in", "in\n")
	g.write("deep/x/e1", "1\n")
	g.write("deep/x/e2", "2\n")
	for _, name := range []string{"text.txt", "keep.txt", "ren.txt", "bin.dat", "tool.sh", "link", "union.txt", "plain.txt", "wide.txt", "noeol.txt"} {
		os.RemoveAll(filepath.Join(dir, name))
	}
	os.RemoveAll(filepath.Join(dir, "dir"))
	os.RemoveAll(filepath.Join(dir, "sub"))
	g.commit("again base")
	g.scenario("again", "again", func() { g.write("gone.txt", "one\nTWO\nthree\n") },
		func() {
			os.Remove(filepath.Join(dir, "gone.txt"))
			os.Remove(filepath.Join(dir, "deep/x/in"))
			g.write("deep/x/in/in", "deep\n")
		}, nil)

	// Two merge bases: each of two branches merges the other, and then
	// the two merges are merged. The merge of the two bases has a
	// conflict, and so the base of the last merge has conflict markers.
	g.git("checkout", "-q", "-b", "cross-1", "base")
	g.write("text.txt", text(map[int]string{12: "cross one"}))
	g.commit("cross one")
	g.git("checkout", "-q", "-b", "cross-2", "base")
	g.write("text.txt", text(map[int]string{12: "cross two"}))
	g.move("ren.txt", "cross-ren.txt")
	g.commit("cross two")
	g.git("checkout", "-q", "-b", "cross-3", "cross-1")
	g.merge("cross: two into one", func() { g.write("text.txt", text(map[int]string{12: "cross one wins"})) }, "cross-2")
	g.git("checkout", "-q", "cross-2")
	g.merge("cross: one into two", func() { g.write("text.txt", text(map[int]string{12: "cross two wins"})) }, "cross-1")
	g.git("checkout", "-q", "cross-3")
	g.merge("cross: the two merges", nil, "cross-2")
	g.git("checkout", "-q", "-b", "cross-4", "cross-1")
	g.write("text.txt", text(map[int]string{12: "cross one", 2: "later"}))
	g.commit("cross one later")
	g.merge("cross: clean with two bases", func() { g.write("text.txt", text(map[int]string{12: "cross done", 2: "later"})) }, "cross-2")

	// A merge of three parents has no such diff.
	g.git("checkout", "-q", "-b", "octopus", "base")
	for _, name := range []string{"o1", "o2"} {
		g.git("checkout", "-q", "-b", name, "base")
		g.write(name+".txt", name+"\n")
		g.commit(name)
	}
	g.git("checkout", "-q", "octopus")
	g.merge("octopus", nil, "o1", "o2")
	// A merge of a commit and one of its ancestors.
	g.git("checkout", "-q", "-b", "noff", "base")
	g.merge("no fast-forward", nil, "clean-2")
	g.git("checkout", "-q", "main")
	return g
}

// gitRemergeRandom makes a repository with a random history from `seed`:
// branches whose files change, go, move and change their kind, and merges
// of two branches, of which some resolve their conflicts and some change
// a file more. Each new line of a file is not in another place: a line
// that comes two times can give the histogram diff of git 2.43 other
// conflicts than that of git 2.56.1.
func gitRemergeRandom(t *testing.T, oracle gitTool, dir string, seed int64, n int, run gitRun) {
	t.Helper()
	g := &gitRemergeRepo{t: t, oracle: oracle, dir: dir, when: 1700000000}
	rnd := rand.New(rand.NewSource(seed))
	gitInit(t, oracle, dir, run)
	count := 0
	words := []string{"alpha", "beta", "gamma", "delta", "eps", "zeta", "eta", "theta"}
	line := func() string {
		count++
		return fmt.Sprintf("%s %d", words[rnd.Intn(len(words))], count)
	}
	lines := func(n int) []string {
		var out []string
		for i := 0; i < n; i++ {
			out = append(out, line())
		}
		return out
	}
	files := func() []string {
		var out []string
		filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if info.IsDir() && info.Name() == ".git" {
				return filepath.SkipDir
			}
			if !info.IsDir() {
				rel, _ := filepath.Rel(dir, path)
				out = append(out, rel)
			}
			return nil
		})
		sort.Strings(out)
		return out
	}
	// put writes a file when no file is in the way of its directory.
	put := func(name string, text []string, end bool) {
		path := filepath.Join(dir, name)
		if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
			return
		}
		if info, err := os.Lstat(path); err == nil && info.IsDir() {
			return
		}
		os.Remove(path)
		data := strings.Join(text, "\n")
		if end && len(text) > 0 {
			data += "\n"
		}
		os.WriteFile(path, []byte(data), 0o644)
	}
	read := func(name string) []string {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return []string{line()}
		}
		var out []string
		for _, l := range strings.Split(string(data), "\n") {
			if l != "" {
				out = append(out, l)
			}
		}
		return out
	}
	isLink := func(name string) bool {
		info, err := os.Lstat(filepath.Join(dir, name))
		return err == nil && info.Mode()&os.ModeSymlink != 0
	}
	dirs := []string{"", "", "a/", "a/b/", "c/", "lib/", "lib/sub/"}
	stems := []string{"f", "g", "h", "main", "util", "x", "data"}
	ends := []string{".txt", ".c", ""}
	newName := func() string {
		return dirs[rnd.Intn(len(dirs))] + stems[rnd.Intn(len(stems))] + fmt.Sprint(rnd.Intn(7)) + ends[rnd.Intn(len(ends))]
	}
	mutate := func() {
		fs := files()
		op := rnd.Intn(100)
		if len(fs) == 0 {
			op = 99
		}
		pick := func() string { return fs[rnd.Intn(len(fs))] }
		switch {
		case op < 34:
			f := pick()
			if isLink(f) {
				return
			}
			text := read(f)
			for k := rnd.Intn(4) + 1; k > 0; k-- {
				at := rnd.Intn(len(text) + 1)
				switch how := rnd.Intn(10); {
				case how < 4 && at < len(text):
					text[at] = line()
				case how < 7:
					text = append(text[:at], append([]string{line()}, text[at:]...)...)
				case at < len(text) && len(text) > 1:
					text = append(text[:at], text[at+1:]...)
				}
			}
			put(f, text, true)
		case op < 42:
			os.Remove(filepath.Join(dir, pick()))
		case op < 56:
			f, to := pick(), newName()
			if _, err := os.Lstat(filepath.Join(dir, to)); err == nil || os.MkdirAll(filepath.Dir(filepath.Join(dir, to)), 0o755) != nil {
				return
			}
			os.Rename(filepath.Join(dir, f), filepath.Join(dir, to))
		case op < 60:
			f := pick()
			if info, err := os.Stat(filepath.Join(dir, f)); err == nil && !isLink(f) {
				os.Chmod(filepath.Join(dir, f), info.Mode().Perm()^0o111)
			}
		case op < 64:
			name := newName()
			if rnd.Intn(2) == 0 {
				name = pick()
			}
			path := filepath.Join(dir, name)
			if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
				return
			}
			if info, err := os.Lstat(path); err == nil && info.IsDir() {
				return
			}
			os.Remove(path)
			os.Symlink(words[rnd.Intn(len(words))], path)
		case op < 68:
			name := newName()
			if rnd.Intn(5) < 3 {
				name = pick()
			}
			data := make([]byte, rnd.Intn(30)+4)
			rnd.Read(data)
			path := filepath.Join(dir, name)
			if info, err := os.Lstat(path); (err == nil && info.IsDir()) || os.MkdirAll(filepath.Dir(path), 0o755) != nil {
				return
			}
			os.Remove(path)
			os.WriteFile(path, append(data, 0), 0o644)
		case op < 74:
			// The files of one directory move to a new directory.
			from := filepath.Dir(pick())
			to := []string{"m", "a/n", "lib2", "c/d", "q/r"}[rnd.Intn(5)]
			if from == "." || strings.HasPrefix(to+"/", from+"/") || strings.HasPrefix(from+"/", to+"/") {
				return
			}
			if _, err := os.Lstat(filepath.Join(dir, to)); err == nil || os.MkdirAll(filepath.Dir(filepath.Join(dir, to)), 0o755) != nil {
				return
			}
			os.Rename(filepath.Join(dir, from), filepath.Join(dir, to))
		case op < 78:
			f, to := pick(), newName()
			if _, err := os.Lstat(filepath.Join(dir, to)); err == nil || isLink(f) {
				return
			}
			put(to, read(f), true)
		case op < 81:
			f := pick()
			if !isLink(f) {
				put(f, append(read(f), line()), false)
			}
		case op < 84:
			// A directory becomes a file.
			from := filepath.Dir(pick())
			if from != "." && os.RemoveAll(filepath.Join(dir, from)) == nil {
				put(from, lines(4), true)
			}
		case op < 87:
			// A file becomes a directory.
			f := pick()
			os.Remove(filepath.Join(dir, f))
			put(f+"/in", lines(5), true)
		case op < 89:
			put(newName(), nil, true)
		default:
			put(newName(), lines(rnd.Intn(28)+3), true)
		}
	}
	for i := rnd.Intn(7) + 4; i > 0; i-- {
		put(newName(), lines(rnd.Intn(32)+8), true)
	}
	g.commit("root")
	branches := []string{"main"}
	for i := 0; i < n; i++ {
		b := branches[rnd.Intn(len(branches))]
		g.git("checkout", "-q", b)
		switch r := rnd.Intn(100); {
		case r < 25 && len(branches) < 6:
			name := fmt.Sprintf("b%d", i)
			g.git("checkout", "-q", "-b", name)
			branches = append(branches, name)
			for k := rnd.Intn(3) + 1; k > 0; k-- {
				mutate()
			}
			g.commit(fmt.Sprintf("branch %s %d", name, i))
		case r < 60 && len(branches) > 1:
			other := branches[rnd.Intn(len(branches))]
			if other == b {
				continue
			}
			g.when += 3600
			g.try("merge", "-q", "--no-ff", "--no-commit", other)
			if _, code := g.try("rev-parse", "-q", "--verify", "MERGE_HEAD"); code != 0 {
				g.try("merge", "--abort")
				g.try("reset", "-q", "--hard")
				continue
			}
			switch how := rnd.Intn(100); {
			case how < 30:
				// The merge keeps the lines of the two sides.
				for _, f := range files() {
					if isLink(f) {
						continue
					}
					var kept []string
					marked := false
					for _, l := range read(f) {
						if strings.HasPrefix(l, "<<<<<<<") || strings.HasPrefix(l, "=======") || strings.HasPrefix(l, ">>>>>>>") || strings.HasPrefix(l, "|||||||") {
							marked = true
						} else {
							kept = append(kept, l)
						}
					}
					if marked {
						put(f, kept, true)
					}
				}
			case how < 45:
				mutate()
			}
			g.try("add", "-A")
			if _, code := g.try("commit", "-q", "-m", fmt.Sprintf("merge %s into %s (%d)", other, b, i)); code != 0 {
				g.try("merge", "--abort")
				g.try("reset", "-q", "--hard")
			}
		default:
			for k := rnd.Intn(3) + 1; k > 0; k-- {
				mutate()
			}
			g.commit(fmt.Sprintf("work on %s %d", b, i))
		}
	}
	g.git("checkout", "-q", "main")
}

// TestSelfHostExampleGitRemerge runs each form of `log --remerge-diff`
// with git and with the port: on each kind of merge, with each style of
// conflict and the other settings of a merge, and on random histories.
// It also runs the merges that the port refuses.
func TestSelfHostExampleGitRemerge(t *testing.T) {
	oracle := gitOracle(t)
	cli := buildSelfHostCLI(t)
	for i, run := range gitRuns() {
		port := gitPort(t, cli, run.target)
		t.Run(run.target+"-"+run.format, func(t *testing.T) {
			dir := t.TempDir()
			g := gitRemergeFixture(t, oracle, dir, run)
			for _, at := range []string{dir, filepath.Join(dir, "sub")} {
				for _, c := range gitRemergeCases {
					gitCompare(t, oracle, port, at, "", strings.Fields(c)...)
				}
			}
			for _, cols := range []string{"COLUMNS=60"} {
				gitCompareEnv(t, oracle, port, dir, []string{cols}, "log", "--remerge-diff", "--all", "--stat", "--graph")
			}
			gitCompareEnv(t, oracle, port, dir, []string{"GIT_MERGE_VERBOSITY=5"}, "log", "--remerge-diff", "--all", "--format=%h")
			short := []string{"log --remerge-diff --all", "log --remerge-diff --all --stat --oneline", "log --diff-merges=r --all --format=%h -- text.txt dir"}
			settings := [][]string{{"merge.conflictStyle", "diff3"}, {"merge.conflictStyle", "zdiff3"}, {"merge.conflictStyle", "merge"},
				{"merge.directoryRenames", "false"}, {"merge.directoryRenames", "true"}, {"merge.directoryRenames", "conflict"},
				{"merge.renameLimit", "0x10"}, {"merge.renameLimit", "1"}, {"merge.renameLimit", "0"}, {"merge.verbosity", "5"}, {"merge.verbosity", "2"},
				{"merge.default", "union"}, {"merge.default", "nosuch"}, {"merge.default", "text"}, {"diff.renames", "copies"}}
			for _, setting := range settings {
				g.git("config", setting[0], setting[1])
				for _, c := range short {
					gitCompare(t, oracle, port, dir, "", strings.Fields(c)...)
				}
			}
			// Renormalization compares the unchanged renamed blob by object ID.
			g.git("config", "merge.renormalize", "true")
			gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", "rename-delete-1")
			for _, ref := range []string{"markers-1", "moddel-1", "delmod-1"} {
				gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", ref)
			}
			g.git("config", "--unset", "merge.renormalize")
			// The value of `log.diffMerges` is the diff of `-m`.
			for _, value := range []string{"remerge", "r", "off", "combined", "first-parent"} {
				g.git("config", "log.diffMerges", value)
				for _, c := range []string{"log -m --all --format=%h", "log --diff-merges=on --all --format=%h", "log -m -p --all --format=%h -- text.txt", "log --all --format=%h",
					"log -m --all --oneline -S evil", "log -m -s --all --format=%h", "log -m --stat --all --format=%h"} {
					gitCompare(t, oracle, port, dir, "", strings.Fields(c)...)
				}
			}
			for _, setting := range [][]string{{"log.diffMerges", "bogus"}, {"merge.renameLimit", "abc"}, {"merge.renameLimit", "08"}, {"merge.renameLimit", "0x80000000"}, {"merge.renames", "maybe"}, {"merge.renormalize", "maybe"}, {"merge.verbosity", "x"}} {
				g.git("config", setting[0], setting[1])
				gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--all", "--format=%h")
				gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--format=%h", "base")
				g.git("config", "--unset", setting[0])
			}
			configPath := filepath.Join(dir, ".git", "config")
			configBytes, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range []string{"[diff]\nrenames", "[diff]\nrenames = maybe", "[merge]\nrenames", "[merge]\ndirectoryRenames", "[diff]\nalgorithm", "[diff]\nalgorithm = bogus", "[merge]\nrenormalize"} {
				g.write(".git/config", string(configBytes)+"\n"+entry+"\n")
				gitCompare(t, oracle, port, dir, "", "log", "-1", "base")
				gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "-1", "rename-delete-1")
			}
			for _, entry := range []string{"[merge]\ndefault", "[merge \"custom\"]\nname", "[merge \"custom\"]\ndriver", "[merge \"custom\"]\nrecursive", "[merge \"custom\"]\nunknown"} {
				g.write(".git/config", string(configBytes)+"\n"+entry+"\n")
				for _, ref := range []string{"content-1", "rename-delete-1"} {
					gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "-1", ref)
				}
			}
			g.write(".git/config", string(configBytes))
			// The attributes of a path select the driver of its merge and
			// the size of its conflict markers.
			attributes := []string{"union.txt merge=union\nplain.txt -merge\nwide.txt conflict-marker-size=12\n", "*.txt merge=binary\n",
				"union.txt merge\nplain.txt merge=nosuch\nwide.txt conflict-marker-size=0\n", "wide.txt conflict-marker-size=3\ntext.txt conflict-marker-size=9\nnew.txt merge=union\n"}
			os.MkdirAll(filepath.Join(dir, ".git", "info"), 0o755)
			for _, text := range attributes {
				if err := os.WriteFile(filepath.Join(dir, ".git", "info", "attributes"), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				for _, c := range []string{"log --remerge-diff --all --format=%h", "log --remerge-diff --format=%s attributes-1 addadd-1 content-1"} {
					gitCompare(t, oracle, port, dir, "", strings.Fields(c)...)
				}
			}
			os.Remove(filepath.Join(dir, ".git", "info", "attributes"))

			for _, seed := range []int64{1, 2, 3} {
				seed += int64(100 * i)
				random := t.TempDir()
				gitRemergeRandom(t, oracle, random, seed, 40, run)
				before := t.Failed()
				for _, c := range []string{"log --remerge-diff --all", "log --remerge-diff --all --stat --summary --raw", "log --diff-merges=remerge --all --oneline --graph",
					"log --remerge-diff --all --name-status --format=%h", "log --remerge-diff --all -U1 --no-renames", "log --remerge-diff --all --format=%h -- a lib"} {
					gitCompare(t, oracle, port, random, "", strings.Fields(c)...)
				}
				for _, setting := range [][]string{{"merge.conflictStyle", "zdiff3"}, {"merge.directoryRenames", "false"}, {"merge.directoryRenames", "true"}} {
					if _, stderr, code := oracle.run(t, random, "", "config", setting[0], setting[1]); code != 0 {
						t.Fatalf("git config %v: %s", setting, stderr)
					}
					gitCompare(t, oracle, port, random, "", "log", "--remerge-diff", "--all")
				}
				if t.Failed() && !before {
					t.Errorf("the random history of the seed %d differs", seed)
				}
			}
			gitRemergeGaps(t, oracle, port, run)
		})
	}
}

// Old trees can store extra permission bits. Git normalizes them before
// it compares the parents and before it compares the result of the merge.
func TestSelfHostExampleGitRemergeOldModes(t *testing.T) {
	oracle := gitOracle(t)
	cli := buildSelfHostCLI(t)
	for _, run := range gitRuns() {
		t.Run(run.target+"-"+run.format, func(t *testing.T) {
			port := gitPort(t, cli, run.target)
			dir := t.TempDir()
			gitInit(t, oracle, dir, run)
			g := &gitRemergeRepo{t: t, oracle: oracle, dir: dir, when: 1700000000}
			hash := func(kind, body string) string {
				t.Helper()
				out, errText, code := oracle.run(t, dir, body, "hash-object", "--literally", "-w", "-t", kind, "--stdin")
				if code != 0 {
					t.Fatalf("write %s: %s", kind, errText)
				}
				return strings.TrimSpace(out)
			}
			tree := func(mode, value string) string {
				t.Helper()
				id, err := hex.DecodeString(hash("blob", value))
				if err != nil {
					t.Fatal(err)
				}
				return hash("tree", mode+" file\x00"+string(id))
			}
			base := g.git("commit-tree", tree("100644", "base\n"), "-m", "base")
			left := g.git("commit-tree", tree("100664", "left\n"), "-p", base, "-m", "left")
			right := g.git("commit-tree", tree("100744", "right\n"), "-p", base, "-m", "right")
			merged := g.git("commit-tree", tree("100775", "resolved\n"), "-p", left, "-p", right, "-m", "merge")
			gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", merged)
		})
	}
}

// Compare missing submodules with Git and check the diagnostics for the
// parts of a merge that the port still cannot perform.
func gitRemergeGaps(t *testing.T, oracle, port gitTool, run gitRun) {
	t.Helper()
	dir := t.TempDir()
	g := &gitRemergeRepo{t: t, oracle: oracle, dir: dir, when: 1700000000}
	gitInit(t, oracle, dir, run)
	g.write("file.txt", "one\ntwo\nthree\n")
	g.commit("base")
	g.git("tag", "base")
	var links []string
	g.git("checkout", "-q", "-B", "module-history", "base")
	for _, name := range []string{"s0", "s1", "s2"} {
		g.write(name, name+"\n")
		g.commit("the commit of a submodule " + name)
		links = append(links, g.git("rev-parse", "HEAD"))
	}
	// Each side has another commit of one submodule.
	side := func(name, link, parent string) {
		g.git("checkout", "-q", "-B", name, parent)
		g.git("update-index", "--add", "--cacheinfo", "160000,"+link+",module")
		g.when += 3600
		g.git("commit", "-q", "-m", name)
	}
	side("module-base", links[0], "base")
	side("module-1", links[1], "module-base")
	side("module-2", links[2], "module-base")
	tree := g.git("rev-parse", "module-1^{tree}")
	g.git("update-ref", "refs/heads/module-merge", g.git("commit-tree", "-p", "module-1", "-p", "module-2", "-m", "merge of submodules", tree))
	g.scenario("driver", "base", func() { g.write("file.txt", "one\nONE\nthree\n") }, func() { g.write("file.txt", "one\nTWO\nthree\n") }, nil)
	g.git("checkout", "-q", "base")
	refuse := func(want string, args ...string) {
		t.Helper()
		stdout, stderr, code := port.run(t, dir, "", args...)
		if code != 128 || stderr != "fatal: the port does not have "+want+" in a merge (--remerge-diff)\n" || strings.Contains(stdout, "diff --git") {
			t.Errorf("git %q: got exit %d, stdout %q, stderr %q, want the refusal of %s", args, code, stdout, stderr, want)
		}
	}
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--format=%s", "-n", "1", "module-merge")
	rightTree := g.git("rev-parse", "module-2^{tree}")
	rightMerge := g.git("commit-tree", "-p", "module-1", "-p", "module-2", "-m", "take second parent", rightTree)
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", rightMerge)
	if err := os.Mkdir(filepath.Join(dir, ".git", "modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", rightMerge)
	if err := os.MkdirAll(filepath.Join(dir, "module", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", rightMerge)
	g.git("init", "-q", "--object-format="+run.format, "module")
	// The bare superproject has neither a checkout nor a module store.
	bare := filepath.Join(t.TempDir(), "bare.git")
	g.git("clone", "--bare", "-q", dir, bare)
	gitCompareEnv(t, oracle, port, dir, []string{"GIT_DIR=" + bare}, "log", "--remerge-diff", "--raw", "-p", "-1", "module-merge")
	// With an initialized checkout, two independent additions have no base
	// gitlink, even when the checkout lacks both commits.
	addLeft := g.git("commit-tree", "-p", "base", "-m", "add module on left", tree)
	addRight := g.git("commit-tree", "-p", "base", "-m", "add module on right", rightTree)
	addMerge := g.git("commit-tree", "-p", addLeft, "-p", addRight, "-m", "both add module", rightTree)
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", addMerge)

	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", rightMerge)
	// The checkout has s0 and s1, but the base gitlink points to s2.
	g.git("-C", "module", "-c", "fetch.unpackLimit=1000", "fetch", "-q", dir, links[1])
	s0Tree := g.git("rev-parse", "module-base^{tree}")
	toS0 := g.git("commit-tree", "-p", "module-2", "-m", "take s0", s0Tree)
	toS1 := g.git("commit-tree", "-p", "module-2", "-m", "take s1", tree)
	missingBase := g.git("commit-tree", "-p", toS0, "-p", toS1, "-m", "missing submodule base", tree)
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", missingBase)
	// With s0 as the base, the checkout lacks just the right side, s2.
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", rightMerge)
	for _, contents := range []string{"", "\n# no alternate object store\n\n# last comment"} {
		g.write("module/.git/objects/info/alternates", contents)
		gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", rightMerge)
	}
	// Resolve the gitlink through a chain of alternate object databases.
	// An exhausted chain still gives Git's missing-commit diagnostics.
	donor := t.TempDir()
	g.git("init", "--bare", "-q", "--object-format="+run.format, donor)
	bridge := t.TempDir()
	g.git("init", "--bare", "-q", "--object-format="+run.format, bridge)
	if err := os.WriteFile(filepath.Join(bridge, "objects", "info", "alternates"), []byte(filepath.Join(donor, "objects")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g.write("module/.git/objects/info/alternates", filepath.Join(bridge, "objects")+"\n")
	checkAlternate := func() {
		t.Helper()
		for _, revision := range []string{rightMerge, missingBase} {
			gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", revision)
		}
	}
	checkAlternate()
	g.git("-C", donor, "-c", "fetch.unpackLimit=1000", "fetch", "-q", dir, links[2]+":refs/heads/history")
	checkAlternate()
	g.git("-C", donor, "repack", "-ad")
	checkAlternate()
	if err := os.Remove(filepath.Join(dir, "module", ".git", "objects", "info", "alternates")); err != nil {
		t.Fatal(err)
	}
	// A gitlink can also name an available object of the wrong type.
	for _, object := range []string{"HEAD:file.txt", "HEAD^{tree}"} {
		hash := g.git("rev-parse", object)
		g.git("update-index", "--add", "--cacheinfo", "160000,"+hash+",module")
		badTree := g.git("write-tree")
		badSide := g.git("commit-tree", "-p", "module-base", "-m", "invalid gitlink", badTree)
		merged := g.git("commit-tree", "-p", "module-1", "-p", badSide, "-m", "take other side", tree)
		gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", merged)
	}
	g.git("read-tree", "HEAD")
	// With the commits available locally, either parent order picks s2.
	g.git("-C", "module", "fetch", "-q", dir, "module-history")
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", "module-merge")
	reversed := g.git("commit-tree", "-p", "module-2", "-p", "module-1", "-m", "swapped parents", rightTree)
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", reversed)
	// A deinitialized submodule can still resolve either parent order from
	// its module store. The subsection name differs from the checkout path.
	workGit := filepath.Join(dir, "module", ".git")
	storedGit := filepath.Join(dir, ".git", "modules", "Library")
	if err := os.Rename(workGit, storedGit); err != nil {
		t.Fatal(err)
	}
	g.write(".gitmodules", "[submodule \"Library\"]\n path = module\n url = ./remote\n")
	// A store belonging to another submodule does not supply this one.
	otherStore := filepath.Join(dir, ".git", "modules", "OtherLibrary")
	if err := os.Rename(storedGit, otherStore); err != nil {
		t.Fatal(err)
	}
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", reversed)
	// The extension chooses the configured gitdir even when the subsection
	// has a different name. A missing key and a missing store differ.
	version := g.git("config", "--get", "core.repositoryformatversion")
	g.git("config", "core.repositoryformatversion", "1")
	g.git("config", "extensions.submodulePathConfig", "true")
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", reversed)
	for _, store := range []string{".git/modules/OtherLibrary", otherStore, ".git/modules/Absent", "missing", ".git/modules/OtherLibrary/nested"} {
		g.git("config", "submodule.Library.gitdir", store)
		gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", reversed)
	}
	g.git("config", "--unset", "submodule.Library.gitdir")
	g.git("config", "--unset", "extensions.submodulePathConfig")
	g.git("config", "core.repositoryformatversion", version)
	if err := os.Rename(otherStore, storedGit); err != nil {
		t.Fatal(err)
	}
	for _, commit := range []string{"module-merge", reversed} {
		gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", commit)
	}
	g.git("add", ".gitmodules")
	if err := os.Remove(filepath.Join(dir, ".gitmodules")); err != nil {
		t.Fatal(err)
	}
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", reversed)
	g.git("commit", "-qm", "track module location")
	// Even with a valid module store and a mapping in both HEAD and the
	// index, Git skips the mapping when the superproject has no worktree.
	g.git("push", "-q", bare, "HEAD:refs/heads/mapping")
	g.git("-C", bare, "symbolic-ref", "HEAD", "refs/heads/mapping")
	g.git("-C", bare, "read-tree", "HEAD")
	bareStore := filepath.Join(bare, "modules", "Library")
	g.git("clone", "-q", "--bare", storedGit, bareStore)
	gitCompareEnv(t, oracle, port, dir, []string{"GIT_DIR=" + bare}, "log", "--remerge-diff", "--raw", "-p", "-1", "module-merge")
	g.git("-C", bare, "config", "core.repositoryformatversion", "1")
	g.git("-C", bare, "config", "extensions.submodulePathConfig", "true")
	g.git("-C", bare, "config", "submodule.Library.gitdir", bareStore)
	gitCompareEnv(t, oracle, port, dir, []string{"GIT_DIR=" + bare}, "log", "--remerge-diff", "--raw", "-p", "-1", "module-merge")

	g.git("update-index", "--force-remove", ".gitmodules")
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", reversed)
	// Each linked worktree has its own module stores. The same named
	// store in the primary worktree must not resolve this merge.
	linked := filepath.Join(t.TempDir(), "linked")
	g.git("worktree", "add", "-q", "--detach", linked, "HEAD")
	gitCompare(t, oracle, port, linked, "", "log", "--remerge-diff", "--raw", "-p", "-1", reversed)
	linkedModules := filepath.Join(g.git("-C", linked, "rev-parse", "--absolute-git-dir"), "modules")
	if err := os.MkdirAll(linkedModules, 0o755); err != nil {
		t.Fatal(err)
	}
	linkedStore := filepath.Join(linkedModules, "Library")
	if err := os.Rename(storedGit, linkedStore); err != nil {
		t.Fatal(err)
	}
	gitCompare(t, oracle, port, linked, "", "log", "--remerge-diff", "--raw", "-p", "-1", reversed)
	// Configured gitdirs can point into a linked worktree's private store.
	g.git("config", "core.repositoryformatversion", "1")
	g.git("config", "extensions.submodulePathConfig", "true")
	configuredStore := filepath.Join(linkedModules, "ConfiguredLibrary")
	if err := os.Rename(linkedStore, configuredStore); err != nil {
		t.Fatal(err)
	}
	relativeStore, err := filepath.Rel(linked, configuredStore)
	if err != nil {
		t.Fatal(err)
	}
	for _, store := range []string{configuredStore, relativeStore} {
		g.git("config", "submodule.Library.gitdir", store)
		gitCompare(t, oracle, port, linked, "", "log", "--remerge-diff", "--raw", "-p", "-1", reversed)
	}
	// A worktree-specific setting overrides the shared location.
	g.git("config", "extensions.worktreeConfig", "true")
	g.git("config", "submodule.Library.gitdir", ".git/modules/Absent")
	gitCompare(t, oracle, port, linked, "", "log", "--remerge-diff", "--raw", "-p", "-1", reversed)
	g.git("-C", linked, "config", "--worktree", "submodule.Library.gitdir", configuredStore)
	gitCompare(t, oracle, port, linked, "", "log", "--remerge-diff", "--raw", "-p", "-1", reversed)
	g.git("config", "--unset", "extensions.worktreeConfig")
	g.git("config", "--unset", "submodule.Library.gitdir")
	g.git("config", "--unset", "extensions.submodulePathConfig")
	g.git("config", "core.repositoryformatversion", version)
	if err := os.Rename(configuredStore, storedGit); err != nil {
		t.Fatal(err)
	}
	g.git("reset", "--soft", "HEAD^")
	if err := os.Rename(storedGit, workGit); err != nil {
		t.Fatal(err)
	}
	// A gitlink can name an annotated tag. Walk its target for ancestry,
	// and keep the original tag object in the fast-forwarded tree.
	// A tag pointing to a tree reports the peeled object's type.
	for _, target := range []string{links[2], links[2] + "^{tree}"} {
		g.git("-C", "module", "tag", "-f", "-a", "-m", "target", "target", target)
		tag := g.git("-C", "module", "rev-parse", "target")
		g.git("update-index", "--add", "--cacheinfo", "160000,"+tag+",module")
		tagTree := g.git("write-tree")
		tagSide := g.git("commit-tree", "-p", "module-base", "-m", "tagged gitlink", tagTree)
		tagMerge := g.git("commit-tree", "-p", "module-1", "-p", tagSide, "-m", "take untagged side", tree)
		gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", tagMerge)
	}
	// A dangling merge of the two sides cannot resolve their divergence.
	subTree := g.git("-C", "module", "rev-parse", links[1]+"^{tree}")
	other := g.git("-C", "module", "commit-tree", subTree, "-p", links[0], "-m", "other submodule side")
	solution := g.git("-C", "module", "commit-tree", subTree, "-p", links[1], "-p", other, "-m", "possible resolution")
	g.git("-C", "module", "update-ref", "refs/heads/other", other)
	g.git("update-index", "--add", "--cacheinfo", "160000,"+other+",module")
	otherTree := g.git("write-tree")
	otherSide := g.git("commit-tree", "-p", "module-base", "-m", "other gitlink", otherTree)
	diverged := g.git("commit-tree", "-p", "module-1", "-p", otherSide, "-m", "diverged", otherTree)
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", diverged)
	// A named ref whose object is absent stops the resolution search.
	badRef := "module/.git/refs/tags/absent"
	g.write(badRef, strings.Repeat("1", run.digits)+"\n")
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", diverged)
	// A local alternate supplies objects, but cannot repair an absent ref tip.
	g.write("module/.git/objects/info/alternates", filepath.Join(bridge, "objects")+"\n")
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", diverged)
	if err := os.Remove(filepath.Join(dir, "module", ".git", "objects", "info", "alternates")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, badRef)); err != nil {
		t.Fatal(err)
	}
	// A nested annotated tag instead reports the missing target's object ID.
	target := g.git("-C", "module", "commit-tree", subTree, "-m", "unreachable tag target")
	g.git("-C", "module", "tag", "-a", "-m", "inner", "inner", target)
	g.git("-C", "module", "tag", "-a", "-m", "outer", "outer", "inner")
	g.git("-C", "module", "tag", "-d", "inner")
	if err := os.Remove(filepath.Join(dir, "module", ".git", "objects", target[:2], target[2:])); err != nil {
		t.Fatal(err)
	}
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", diverged)
	for _, args := range [][]string{{"outer^{}"}, {"--verify", "refs/tags/outer^{}"}, {"--quiet", "--verify", "outer^{}^{}"}} {
		gitCompare(t, oracle, port, filepath.Join(dir, "module"), "", append([]string{"rev-parse"}, args...)...)
	}
	g.git("-C", "module", "tag", "-d", "outer")
	// Git 2.56.1 can overwrite bytes while folding multiline remerge
	// headers. Use the same merge engine's unfurled message as the oracle
	// and keep the rest of the patch from the no-candidate control.
	args := []string{"log", "--remerge-diff", "--raw", "-p", "-1", diverged}
	control, stderr, code := oracle.run(t, dir, "", args...)
	if code != 0 || stderr != "" {
		t.Fatalf("control patch: exit %d, %s", code, stderr)
	}
	checkResolution := func() {
		t.Helper()
		merged, status := g.try("merge-tree", "--write-tree", "module-1", otherSide)
		_, msg, found := strings.Cut(merged, "\n\nFailed to merge submodule module, but ")
		msg, _, end := strings.Cut(msg, "\n\nCONFLICT (submodule)")
		if status != 1 || !found || !end {
			t.Fatalf("missing candidate list in merge-tree output: %s", merged)
		}
		want := strings.Replace(control, "remerge Failed to merge submodule module\n",
			"remerge Failed to merge submodule module, but "+strings.ReplaceAll(msg, "\n", "\n ")+"\n", 1)
		got, stderr, code := port.run(t, dir, "", args...)
		if got != want || stderr != "" || code != 0 {
			t.Fatalf("resolution patch: exit %d, stderr %q\ngot:  %s\nwant: %s", code, stderr, got, want)
		}
	}
	g.git("-C", "module", "update-ref", "--no-deref", "HEAD", solution)
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-1", diverged)
	checkResolution()
	for _, format := range []string{"--stat", "--name-status", "--name-only", "--numstat"} {
		gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", format, "-1", diverged)
	}
	// A later merge that contains the solution is not a second possibility.
	later := g.git("-C", "module", "commit-tree", subTree, "-p", solution, "-p", links[2], "-m", "later merge")
	g.git("-C", "module", "update-ref", "refs/heads/later", later)
	checkResolution()
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-1", diverged)
	second := g.git("-C", "module", "commit-tree", subTree, "-p", other, "-p", links[1], "-m", "independent resolution")
	g.git("-C", "module", "update-ref", "refs/heads/resolution", second)
	checkResolution()
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-1", diverged)
	g.git("-C", "module", "update-ref", "-d", "refs/heads/later")
	g.git("-C", "module", "update-ref", "-d", "refs/heads/resolution")
	// Only the checked-out submodule worktree's detached HEAD participates.
	// The primary worktree holds a resolution that the linked one cannot see.
	primary := filepath.Join(t.TempDir(), "module-primary")
	module := filepath.Join(dir, "module")
	if err := os.Rename(module, primary); err != nil {
		t.Fatal(err)
	}
	g.git("-C", primary, "worktree", "add", "-q", "--detach", module, other)
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", diverged)
	// Each private namespace is visible only in the worktree that owns it.
	for _, ref := range []string{"refs/bisect/test", "refs/worktree/test", "refs/rewritten/test"} {
		g.git("-C", primary, "update-ref", ref, solution)
		gitCompare(t, oracle, port, dir, "", args...)
		g.git("-C", module, "update-ref", ref, other)
		gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", diverged)
		g.git("-C", module, "update-ref", ref, solution)
		checkResolution()
		g.git("-C", primary, "update-ref", "-d", ref)
		g.git("-C", module, "update-ref", "-d", ref)
	}
	g.git("-C", module, "update-ref", "--no-deref", "HEAD", solution)
	checkResolution()
	g.git("-C", primary, "worktree", "remove", module)
	if err := os.Rename(primary, module); err != nil {
		t.Fatal(err)
	}
	// From s1, one parent rewinds to s0 and the other advances to s2.
	rewind := g.git("commit-tree", "-p", "module-1", "-m", "rewind", s0Tree)
	advance := g.git("commit-tree", "-p", "module-1", "-m", "advance", rightTree)
	rewindMerge := g.git("commit-tree", "-p", rewind, "-p", advance, "-m", "take advance", rightTree)
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", rewindMerge)
	// Once the first parent rewinds, Git never walks the other side's history.
	middle := g.git("-C", "module", "commit-tree", subTree, "-p", links[1], "-m", "missing ancestor")
	tip := g.git("-C", "module", "commit-tree", subTree, "-p", middle, "-m", "incomplete history")
	g.git("update-index", "--add", "--cacheinfo", "160000,"+tip+",module")
	tipTree := g.git("write-tree")
	incomplete := g.git("commit-tree", tipTree, "-p", "module-1", "-m", "incomplete submodule")
	rewindFirst := g.git("commit-tree", tipTree, "-p", rewind, "-p", incomplete, "-m", "first parent rewound")
	if err := os.Remove(filepath.Join(module, ".git", "objects", middle[:2], middle[2:])); err != nil {
		t.Fatal(err)
	}
	// The first parent ID is available from the tip. A further step reads it.
	for _, suffix := range []string{"~0", "~1", "~2", "~3"} {
		gitCompare(t, oracle, port, module, "", "rev-parse", "--verify", tip+suffix)
	}
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", rewindFirst)
	// Reading s1 registers its parent s0. If that object is missing,
	// Git also emits a read error on stderr when it looks up s0.
	s0Object := filepath.Join(dir, "module", ".git", "objects", links[0][:2], links[0][2:])
	if err := os.Remove(s0Object); err != nil {
		t.Fatal(err)
	}
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", rewindMerge)
	// With no form of the diff, the port does not do the merge.
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "-s", "--format=%s", "module-merge")
	g.git("config", "merge.custom.name", "custom merge")
	if err := os.WriteFile(filepath.Join(dir, ".git", "info", "attributes"), []byte("file.txt merge=custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--format=%s", "-n", "1", "driver-1")
	g.git("config", "merge.custom.driver", "true")
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--format=%s", "-n", "1", "driver-1")
	os.Remove(filepath.Join(dir, ".git", "info", "attributes"))
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--format=%s", "-n", "1", "driver-1")
	g.git("config", "merge.renormalize", "true")
	// A gitlink merge never normalizes file content.
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", rightMerge)
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--format=%s", "-n", "1", "driver-1")
	g.git("config", "core.autocrlf", "input")
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--format=%s", "-n", "1", "driver-1")
	g.git("config", "core.autocrlf", "false")
	if err := os.WriteFile(filepath.Join(dir, ".git", "info", "attributes"), []byte("file.txt text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--format=%s", "-n", "1", "driver-1")
	g.write(".git/info/attributes", "file.txt text ident\n")
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--format=%s", "-n", "1", "driver-1")
	// A filter with no driver in the configuration is no filter.
	g.write(".git/info/attributes", "file.txt text filter=custom\n")
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--format=%s", "-n", "1", "driver-1")
	g.git("config", "filter.custom.clean", "cat")
	gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--format=%s", "-n", "1", "driver-1")
	g.git("config", "filter.custom.process", "cat")
	refuse("merge.renormalize", "log", "--remerge-diff", "--format=%s", "-n", "1", "driver-1")
}

// TestSelfHostExampleGitRemergeFilter compares `--remerge-diff` with
// `merge.renormalize` and the filter drivers of the configuration with
// git: the smudge and clean commands, the ends of lines before a smudge
// command, a command that fails or that is not there, a required driver,
// and the settings of a driver that git refuses.
func TestSelfHostExampleGitRemergeFilter(t *testing.T) {
	oracle := gitOracle(t)
	cli := buildSelfHostCLI(t)
	for _, run := range gitRuns() {
		t.Run(run.target+"-"+run.format, func(t *testing.T) {
			port := gitPort(t, cli, run.target)
			dir := t.TempDir()
			gitInit(t, oracle, dir, run)
			g := &gitRemergeRepo{t: t, oracle: oracle, dir: dir, when: 1700000000}
			g.write("case.txt", "a\nb\nc\n")
			g.write("md.txt", "x\ny\n")
			g.write("crlf.txt", "a\nb\nc\n")
			g.commit("base")
			g.git("tag", "base")
			// With a clean command that changes the case, the sides of
			// case.txt merge with no conflict, and the change of md.txt is
			// no change.
			g.scenario("mixed", "base", func() {
				g.write("case.txt", "left\nb\nc\n")
				g.write("md.txt", "X\nY\n")
				g.write("crlf.txt", "left\nb\nc\n")
			}, func() {
				g.write("case.txt", "A\nb\nright\n")
				g.git("rm", "-q", "md.txt")
				g.write("crlf.txt", "a\nb\nright\n")
			}, nil)
			// mark-cr shows each CR that the smudge command gets.
			g.write(".git/mark-cr", "#!/bin/sh\nsed 's/\\r$/ CR/'\n")
			g.mode(".git/mark-cr", 0o755)
			g.git("config", "merge.renormalize", "true")
			compare := func(attrs string) {
				t.Helper()
				g.write(".git/info/attributes", attrs)
				gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "-p", "-1", "mixed-1")
			}
			g.git("config", "filter.up.clean", "tr a-z A-Z")
			compare("*.txt filter=up\n")
			g.git("config", "filter.up.smudge", "tr A-Z a-z")
			compare("*.txt filter=up\n")
			compare("*.txt filter=nothing\n")
			g.git("config", "filter.mark.smudge", ".git/mark-cr")
			g.git("config", "filter.mark.clean", "cat")
			for _, attrs := range []string{"text eol=crlf", "text eol=lf", "text=auto eol=crlf", "text", "-text", ""} {
				compare("*.txt filter=mark " + attrs + "\n")
			}
			for _, eol := range []string{"core.autocrlf=true", "core.autocrlf=input", "core.eol=crlf"} {
				key, value, _ := strings.Cut(eol, "=")
				g.git("config", key, value)
				for _, attrs := range []string{"text", "text=auto", ""} {
					compare("*.txt filter=mark " + attrs + "\n")
				}
				g.git("config", "--unset", key)
			}
			g.git("config", "filter.accent.smudge", "sed 's/b/café/'")
			g.git("config", "filter.accent.clean", "cat")
			compare("*.txt text filter=accent working-tree-encoding=ASCII\n")
			compare("*.txt text filter=accent working-tree-encoding=latin1\n")
			compare("*.txt text filter=accent working-tree-encoding=8859_2\n")
			g.git("config", "filter.accent.smudge", "tr 'b' '\\233'")
			compare("*.txt text filter=accent working-tree-encoding=CP865\n")
			compare("*.txt text filter=accent working-tree-encoding=CP775\n")
			g.git("config", "filter.accent.smudge", "tr 'b' '\\200'")
			compare("*.txt text filter=accent working-tree-encoding=CP1252\n")
			compare("*.txt text filter=accent working-tree-encoding=WINDOWS-874\n")
			compare("*.txt text filter=accent working-tree-encoding=TIS-620\n")
			g.git("config", "filter.accent.smudge", "tr 'b' '\\201'")
			compare("*.txt text filter=accent working-tree-encoding=CP1252\n")
			compare("*.txt text filter=accent working-tree-encoding=WINDOWS-874\n")
			compare("*.txt text filter=accent working-tree-encoding=TIS-620\n")
			g.git("config", "filter.accent.smudge", "sed 's/b/café/'")
			g.git("config", "filter.accent.clean", "sed 's/café/b/'")
			compare("*.txt text filter=accent working-tree-encoding=ASCII\n")
			g.git("config", "filter.accent.smudge", "cat")
			g.git("config", "filter.accent.clean", "printf '\\330\\000'")
			compare("*.txt text filter=accent working-tree-encoding=UCS-2BE\n")
			compare("*.txt text filter=accent working-tree-encoding=UTF-16\n")
			g.git("config", "filter.accent.clean", "cat")
			compare("*.txt text eol=crlf filter=accent working-tree-encoding=UTF-16LE-BOM\n")
			compare("*.txt text eol=crlf filter=accent working-tree-encoding=UTF-16BE-BOM\n")
			compare("*.txt text eol=crlf filter=accent working-tree-encoding=UTF-32BE\n")
			compare("*.txt text eol=crlf filter=accent working-tree-encoding=UCS-4LE\n")
			compare("*.txt text eol=crlf filter=accent working-tree-encoding=WCHAR_T\n")
			g.git("config", "filter.accent.clean", "printf '\\177\\377\\377\\377'")
			compare("*.txt text filter=accent working-tree-encoding=CSUCS4\n")
			compare("*.txt text filter=accent working-tree-encoding=ISO-IR-193\n")
			// A command that fails, and a command that is not there.
			g.git("config", "filter.bad.clean", "echo oops %f >&2; exit 3")
			compare("*.txt filter=bad\n")
			g.git("config", "filter.gone.clean", "no-such-filter-command")
			compare("*.txt filter=gone\n")
			// A required driver stops at a command that fails, and at a
			// command that it does not have.
			g.git("config", "filter.bad.required", "true")
			compare("*.txt filter=bad\n")
			g.git("config", "filter.cat.clean", "cat")
			g.git("config", "filter.cat.required", "true")
			compare("*.txt filter=cat\n")
			g.git("config", "filter.cat.smudge", "cat")
			compare("*.txt filter=cat\n")
			// Git refuses a command with no value, and a required setting
			// that is no boolean, at the first conversion.
			config := filepath.Join(dir, ".git", "config")
			saved, err := os.ReadFile(config)
			if err != nil {
				t.Fatal(err)
			}
			for _, bad := range []string{"[filter \"broken\"]\n\tclean\n", "[filter \"broken\"]\n\trequired = maybe\n"} {
				if err := os.WriteFile(config, append(append([]byte{}, saved...), bad...), 0o644); err != nil {
					t.Fatal(err)
				}
				compare("*.txt filter=up\n")
				compare("other filter=up\n")
			}
			if err := os.WriteFile(config, saved, 0o644); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSelfHostExampleGitRemergeText(t *testing.T) {
	oracle := gitOracle(t)
	cli := buildSelfHostCLI(t)
	for _, run := range gitRuns() {
		t.Run(run.target+"-"+run.format, func(t *testing.T) {
			port := gitPort(t, cli, run.target)
			dir := t.TempDir()
			gitInit(t, oracle, dir, run)
			g := &gitRemergeRepo{t: t, oracle: oracle, dir: dir, when: 1700000000}
			g.write("content.txt", "a\r\ncafé\r\nc\r\n")
			g.write("ident.txt", "a\r\n$Id$\r\nc\r\n")
			g.write("overlap.txt", "a $Id: one two $Id$ $Id: incomplete\n")
			g.write("deleted.txt", "x\r\ny\r")
			g.write("ident-deleted.txt", "x\r\n$Id: binary\x00payload$ $Id$ $Id: broken\ny\r")
			g.write("text-deleted.txt", "x\r\ny\r\n")
			// For automatic conversion, a DEL or a control byte makes a file
			// binary, a final DOS EOF does not, and BS, HT, ESC and FF are text.
			g.write("control.txt", "\x01\x7fa\r\nb\r\nc\r\n")
			g.write("dos-eof.txt", "a\r\nb\r\nc\r\n\x1a")
			g.write("printable.txt", "\b\t\x1b\fa\r\nb\r\nc\r\n")
			g.commit("base")
			g.git("tag", "base")
			g.scenario("mixed", "base", func() {
				g.write("content.txt", "left\ncafé\nc\n")
				g.write("ident.txt", "left\n$Id: one two $\nc\n")
				g.write("overlap.txt", "left $Id: one two $Id$ $Id: incomplete\n")
				g.write("deleted.txt", "x\ny\r")
				g.write("ident-deleted.txt", "x\n$Id$ $Id: other $ $Id: broken\ny\r")
				g.write("text-deleted.txt", "x\ny\n")
				g.write("control.txt", "\x01\x7fleft\nb\nc\n")
				g.write("dos-eof.txt", "left\nb\nc\n\x1a")
				g.write("printable.txt", "\b\t\x1b\fleft\nb\nc\n")
			}, func() {
				g.write("content.txt", "a\r\ncafé €\r\nright\r\n")
				g.write("ident.txt", "a\r\n$Id: right $\r\nright\r\n")
				g.write("overlap.txt", "right $Id: one two $Id$ $Id: incomplete\n")
				g.git("rm", "deleted.txt", "ident-deleted.txt", "text-deleted.txt")
				g.write("control.txt", "\x01\x7fa\r\nb\r\nright\r\n")
				g.write("dos-eof.txt", "a\r\nb\r\nright\r\n\x1a")
				g.write("printable.txt", "\b\t\x1b\fa\r\nb\r\nright\r\n")
			}, func() {
				g.write("content.txt", "left\ncafé\nright\n")
				g.write("ident.txt", "left\n$Id$\nright\n")
				g.write("overlap.txt", "merged $Id: one two $Id$ $Id: incomplete\n")
				g.git("rm", "-f", "--ignore-unmatch", "deleted.txt", "ident-deleted.txt", "text-deleted.txt")
				g.write("control.txt", "\x01\x7fleft\nb\nright\n")
				g.write("dos-eof.txt", "left\nb\nright\n\x1a")
				g.write("printable.txt", "\b\t\x1b\fleft\nb\nright\n")
			})
			g.git("config", "merge.renormalize", "true")
			for _, attrs := range []string{"text", "eol=crlf", "crlf=input", "-text eol=lf", "ident", "text ident", "-text ident", "eol=crlf ident", "text ident=value", "text -ident", "text=auto", "text=auto eol=crlf", "text=auto ident", "-text text=auto", "text ident filter", "text ident filter=missing", "text ident -filter", "text ident !filter", "text=other", "text=other crlf=input", "text=other eol=crlf", "crlf=other", "eol=other", "text eol=other"} {
				g.write(".git/info/attributes", "*.txt "+attrs+"\n")
				gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", "mixed-1")
			}
			for _, attrs := range []string{"working-tree-encoding=UTF-8", "text working-tree-encoding=uTf8", "ident text working-tree-encoding=Utf-8", "text working-tree-encoding=", "working-tree-encoding=ASCII", "text ident working-tree-encoding=uS-aScIi", "text working-tree-encoding=ANSI_X3.4-1968", "working-tree-encoding=csASCII", "text working-tree-encoding=ISO-8859-1", "text ident working-tree-encoding=Latin1", "text working-tree-encoding=ISO88591", "text working-tree-encoding=8859_1", "text working-tree-encoding=OSF00010001", "text working-tree-encoding=CP1252", "text working-tree-encoding=KOI8-U", "text working-tree-encoding=ISO-8859-15", "text working-tree-encoding=UCS-2LE", "text working-tree-encoding=UNICODEBIG", "text working-tree-encoding=CSUNICODE", "text working-tree-encoding=OSF00010102"} {
				g.write(".git/info/attributes", "*.txt "+attrs+"\n")
				gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", "mixed-1")
			}
			// With no text attribute, core.autocrlf selects automatic conversion.
			for _, autocrlf := range []string{"true", "input"} {
				g.git("config", "core.autocrlf", autocrlf)
				for _, attrs := range []string{"", "*.txt ident", "*.txt -text", "*.txt text=other", "*.txt eol=other"} {
					g.write(".git/info/attributes", attrs+"\n")
					gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", "mixed-1")
				}
			}
			g.git("config", "--unset", "core.autocrlf")
		})
	}
}

// TestSelfHostExampleGitRemergeRootAttributes compares `merge.renormalize`
// with git when the merge has a root `.gitattributes`. git then reads the
// attributes from a temporary index of the merge before the worktree. Its
// check of the conversion reads that index when git adds the first entry,
// and its check of `merge` reads it when all entries are in. Each check
// keeps what it read until the merge of the two commits ends.
func TestSelfHostExampleGitRemergeRootAttributes(t *testing.T) {
	oracle := gitOracle(t)
	cli := buildSelfHostCLI(t)
	for _, run := range gitRuns() {
		t.Run(run.target+"-"+run.format, func(t *testing.T) {
			port := gitPort(t, cli, run.target)
			dir := t.TempDir()
			gitInit(t, oracle, dir, run)
			g := &gitRemergeRepo{t: t, oracle: oracle, dir: dir, when: 1700000000}
			// Keep the CR bytes in the commits.
			g.write(".git/info/attributes", "* -text\n")
			sides := func(attrs1, attrs2 string) (func(), func()) {
				set := func(attrs string) {
					if attrs == "" {
						os.Remove(filepath.Join(dir, ".gitattributes"))
					} else {
						g.write(".gitattributes", attrs)
					}
				}
				return func() {
						set(attrs1)
						g.write("f.txt", "left\nb\nc\n")
					}, func() {
						set(attrs2)
						g.write("f.txt", "a\r\nb\r\nright\r\n")
					}
			}
			resolve := func() {
				g.write(".gitattributes", "*.md text\n")
				g.write("f.txt", "left\nb\nright\n")
			}
			g.write("f.txt", "a\r\nb\r\nc\r\n")
			g.commit("base")
			g.git("tag", "base")
			g.write(".gitattributes", "*.txt text\n")
			g.commit("base with attributes")
			g.git("tag", "attrs")
			text, union := "*.txt text\n", "*.txt merge=union\n"
			merges := []string{}
			scenario := func(name, from, attrs1, attrs2 string) {
				one, two := sides(attrs1, attrs2)
				g.scenario(name, from, one, two, resolve)
				merges = append(merges, name+"-1")
			}
			// A clean root file: both sides add it, or one side adds it.
			scenario("same", "base", text, text)
			scenario("one", "base", "", text)
			// An add/add conflict: the conversion reads the worktree, and
			// `merge` reads side 2.
			scenario("add", "base", text+union, union+"#two\n")
			scenario("add-text", "base", union, text)
			// A content conflict: both checks read the base.
			scenario("content", "attrs", "*.txt -text\n", "*.md text\n")
			scenario("content-union", "attrs", union, "*.txt -text merge=union\n")
			// A clean deletion: both checks read the worktree.
			scenario("deleted", "attrs", "", text)
			// A deletion with a conflict: both checks read the base.
			scenario("modify-delete", "attrs", "*.txt -text\n", "")
			scenario("delete-modify", "attrs", "", "*.txt -text\n")
			scenario("delete-delete", "attrs", "", "")
			// Side 1 alone: the index has stage 1, which no check reads.
			scenario("first", "base", text, "")
			scenario("untouched", "attrs", text, text)
			scenario("macro", "base", "", "[attr]lf text\n*.txt lf\n")
			// "-x.txt" comes before ".gitattributes" in the order of the
			// paths. Git resolves the root file before the index exists, so
			// the index holds the file of side 1.
			g.scenario("before", "base", func() {
				g.write(".gitattributes", text)
				g.write("-x.txt", "left\nb\nc\n")
			}, func() {
				g.write("-x.txt", "a\r\nb\r\nright\r\n")
			}, func() {
				g.write("-x.txt", "left\nb\nright\n")
			})
			merges = append(merges, "before-1")
			// Two merge bases with an add/add conflict. The checks keep what
			// they read in the merge of the bases.
			g.git("checkout", "-q", "-b", "cross-1", "base")
			g.write(".gitattributes", text)
			g.write("f.txt", "left\nb\nc\n")
			g.commit("cross one")
			g.git("checkout", "-q", "-b", "cross-2", "base")
			g.write(".gitattributes", union)
			g.write("f.txt", "a\r\nb\r\nright\r\n")
			g.commit("cross two")
			g.git("checkout", "-q", "-b", "cross-3", "cross-1")
			g.merge("cross three", resolve, "cross-2")
			g.write("g.txt", "three\n")
			g.commit("cross three g")
			g.git("checkout", "-q", "-b", "cross-4", "cross-2")
			g.merge("cross four", resolve, "cross-1")
			g.write("f.txt", "left\nb\nright\r\nfour\r\n")
			g.commit("cross four f")
			g.git("checkout", "-q", "cross-3")
			g.merge("merge of cross", func() {
				g.write("f.txt", "left\nb\nright\nfour\n")
			}, "cross-4")
			merges = append(merges, "cross-3")
			g.git("config", "merge.renormalize", "true")
			os.Remove(filepath.Join(dir, ".git", "info", "attributes"))
			for _, worktree := range []string{"", "*.txt -text\n", text, union} {
				if worktree == "" {
					os.Remove(filepath.Join(dir, ".gitattributes"))
				} else {
					g.write(".gitattributes", worktree)
				}
				for _, m := range merges {
					gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", m)
				}
			}
			// `working-tree-encoding` with no value stops git, also when
			// only .gitattributes has it.
			os.Remove(filepath.Join(dir, ".gitattributes"))
			for _, attrs := range []string{".gitattributes working-tree-encoding\n", "f.txt working-tree-encoding\n", "* -working-tree-encoding\n"} {
				g.write(".git/info/attributes", attrs)
				for _, m := range []string{"same-1", "untouched-1", "first-1"} {
					gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", m)
				}
			}
			os.Remove(filepath.Join(dir, ".git", "info", "attributes"))
		})
	}
}

// TestSelfHostExampleGitRemergeRootAttributesOrder compares more merges
// with a root .gitattributes and merge.renormalize: a modify/delete, which
// reads the index first, conflict-marker-size, a file that only side 2
// adds, and a path that git merges after .gitattributes, when that file
// is already clean.
func TestSelfHostExampleGitRemergeRootAttributesOrder(t *testing.T) {
	oracle := gitOracle(t)
	cli := buildSelfHostCLI(t)
	for _, run := range gitRuns() {
		t.Run(run.target+"-"+run.format, func(t *testing.T) {
			port := gitPort(t, cli, run.target)
			dir := t.TempDir()
			gitInit(t, oracle, dir, run)
			g := &gitRemergeRepo{t: t, oracle: oracle, dir: dir, when: 1700000000}
			// The commits keep CR bytes because info/attributes comes last.
			g.write(".git/info/attributes", "* -text\n")
			g.write("content.txt", "a\r\nb\r\nc\r\n")
			g.write("deleted.txt", "x\r\ny\r\n")
			g.write("union.txt", "u\n")
			g.write("marker.txt", "m\n")
			g.write("-early.txt", "a\r\nb\r\nc\r\n")
			g.commit("no attributes")
			g.git("tag", "noattr")
			g.write(".gitattributes", "*.txt text\nunion.txt merge=union\nmarker.txt conflict-marker-size=10\n")
			g.commit("base")
			g.git("tag", "base")
			left := func(attrs string) func() {
				return func() {
					g.write("content.txt", "left\nb\nc\n")
					g.write("deleted.txt", "x\ny\n")
					g.write("union.txt", "left\n")
					g.write("marker.txt", "left\n")
					if attrs != "" {
						g.write(".gitattributes", attrs)
					}
				}
			}
			right := func(attrs string) func() {
				return func() {
					g.write("content.txt", "a\r\nb\r\nright\r\n")
					g.git("rm", "-q", "deleted.txt")
					g.write("union.txt", "right\n")
					g.write("marker.txt", "right\n")
					if attrs != "" {
						g.write(".gitattributes", attrs)
					}
				}
			}
			resolve := func(attrs string) func() {
				return func() {
					g.write("content.txt", "left\nb\nright\n")
					g.git("rm", "-q", "-f", "--ignore-unmatch", "deleted.txt")
					g.write("union.txt", "left\nright\n")
					g.write("marker.txt", "merged\n")
					if attrs != "" {
						g.write(".gitattributes", attrs)
					}
				}
			}
			g.scenario("clean", "base", left(""), right(""), resolve(""))
			g.scenario("conflict", "base", left("*.txt -text\nleft\n"), right("*.txt -text\nright\n"), resolve("*.txt -text\n"))
			g.scenario("added", "noattr", left("*.txt -text\n"), right("*.txt text\n"), resolve("*.txt text\n"))
			g.scenario("left-only", "noattr", left("*.txt text\n"), right(""), resolve("*.txt text\n"))
			g.scenario("right-only", "noattr", left(""), right("*.txt text\n"), resolve("*.txt text\n"))
			// -early.txt sorts before .gitattributes, so git merges it last.
			g.scenario("early", "noattr", func() {
				g.write("-early.txt", "left\nb\nc\n")
				g.write(".gitattributes", "*.txt text\n")
			}, func() {
				g.write("-early.txt", "a\r\nb\r\nright\r\n")
			}, func() {
				g.write("-early.txt", "left\nb\nright\n")
			})
			g.write(".git/info/attributes", "")
			g.git("config", "merge.renormalize", "true")
			root := filepath.Join(dir, ".gitattributes")
			for _, worktree := range []string{"missing", "*.txt -text\n", "*.txt text\n", ""} {
				os.Remove(root)
				if worktree != "missing" {
					g.write(".gitattributes", worktree)
				}
				for _, name := range []string{"clean", "conflict", "added", "left-only", "right-only", "early"} {
					gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "--raw", "-p", "-1", name+"-1")
				}
			}
		})
	}
}

// TestSelfHostExampleGitRemergeDriver compares the merge drivers of the
// configuration (`merge.NAME.driver`) with git. The names of the files of
// %O, %A and %B are random, so no driver shows them.
func TestSelfHostExampleGitRemergeDriver(t *testing.T) {
	oracle := gitOracle(t)
	cli := buildSelfHostCLI(t)
	for _, run := range gitRuns() {
		t.Run(run.target+"-"+run.format, func(t *testing.T) {
			port := gitPort(t, cli, run.target)
			dir := t.TempDir()
			gitInit(t, oracle, dir, run)
			g := &gitRemergeRepo{t: t, oracle: oracle, dir: dir, when: 1700000000}
			g.write("f.txt", "1\n2\n3\n4\n5\n")
			g.write("it's!.txt", "x\n")
			g.write("sub/keep", "")
			g.commit("base")
			g.git("tag", "base")
			// Each side of a criss-cross merges the other, so the last merge
			// has two merge bases and an inner merge.
			g.git("checkout", "-q", "-b", "left", "base")
			g.write("f.txt", "L1\n2\n3\n4\n5\n")
			g.write("it's!.txt", "left\n")
			g.commit("left")
			g.git("checkout", "-q", "-b", "right", "base")
			g.write("f.txt", "1\n2\n3\n4\nR5\n")
			g.write("it's!.txt", "right\n")
			g.commit("right")
			g.git("checkout", "-q", "-b", "left2", "left")
			g.merge("merge right", func() {
				g.write("f.txt", "A1\n2\n3\n4\nR5\n")
				g.write("it's!.txt", "both\n")
			}, "right")
			g.git("checkout", "-q", "-b", "right2", "right")
			g.merge("merge left", func() {
				g.write("f.txt", "L1\n2\n3\n4\nB5\n")
				g.write("it's!.txt", "both\n")
			}, "left")
			g.git("checkout", "-q", "left2")
			g.merge("criss-cross", func() {
				g.write("f.txt", "Z\n2\n3\n4\nZ\n")
				g.write("it's!.txt", "end\n")
			}, "right2")
			g.scenario("labels", "base", func() { g.write("f.txt", "1\nONE\n3\n4\n5\n") }, func() { g.write("f.txt", "1\nTWO\n3\n4\n5\n") },
				func() { g.write("f.txt", "1\nRESOLVED\n3\n4\n5\n") })
			g.git("checkout", "-q", "left2")
			g.write(".git/info/attributes", "* merge=custom\nsub/keep -merge\n")
			drivers := []string{"cat %B > %A", "echo out; echo err >&2; cat %O %A %B > %A.t && mv %A.t %A; exit 1",
				"echo L=%L P=%P %%Q %% > %A", "exit 128", "pwd > %A", "true", "nosuchprog", "./sub/keep", `echo "$0" >&2`}
			for _, driver := range drivers {
				g.git("config", "merge.custom.driver", driver)
				for _, at := range []string{dir, filepath.Join(dir, "sub")} {
					gitCompare(t, oracle, port, at, "", "log", "--remerge-diff", "-p", "-1")
				}
			}
			// The standard output of a driver comes before its commit.
			g.git("config", "merge.custom.driver", "echo driver %P; cat %B > %A")
			for _, c := range []string{"log --remerge-diff --all", "log --remerge-diff --all --graph --oneline --stat", "log --remerge-diff --all --oneline -S Z", "log --remerge-diff --all --oneline -S nosuchtext"} {
				gitCompare(t, oracle, port, dir, "", strings.Fields(c)...)
			}
			// An inner merge uses the driver of merge.NAME.recursive.
			g.git("config", "merge.inner.driver", "echo inner %P >&2; cat %O > %A")
			for _, recursive := range []string{"inner", "binary", "union", "nosuch", "custom"} {
				g.git("config", "merge.custom.recursive", recursive)
				gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "-p", "-1")
			}
			g.git("config", "--unset", "merge.inner.driver")
			g.git("config", "merge.inner.name", "no command")
			g.git("config", "merge.custom.recursive", "inner")
			gitCompare(t, oracle, port, dir, "", "log", "--remerge-diff", "-p", "-1")
			g.git("config", "--unset", "merge.custom.recursive")
			// %S, %X and %Y are the labels of the conflict markers. git 2.43
			// does not have them, so the port alone is checked.
			g.git("config", "merge.conflictStyle", "diff3")
			g.write(".git/info/attributes", "f.txt merge=text\n")
			text, _, code := oracle.run(t, dir, "", "log", "--remerge-diff", "-p", "-1", "labels-1")
			if code != 0 {
				t.Fatalf("git log: exit %d", code)
			}
			label := func(prefix string) string {
				for _, line := range strings.Split(text, "\n") {
					if strings.HasPrefix(line, "-"+prefix) {
						return strings.TrimPrefix(line, "-"+prefix)
					}
				}
				t.Fatalf("no conflict marker %q in\n%s", prefix, text)
				return ""
			}
			want := label("||||||| ") + "|" + label("<<<<<<< ") + "|" + label(">>>>>>> ") + "|f.txt\n"
			g.write(".git/info/attributes", "f.txt merge=custom\n")
			g.git("config", "merge.custom.driver", "printf '%s|%s|%s|%s\\n' %S %X %Y %P >&2")
			_, stderr, code := port.run(t, dir, "", "log", "--remerge-diff", "--format=%s", "-1", "labels-1")
			if code != 0 || stderr != want {
				t.Errorf("%%S %%X %%Y %%P: got exit %d, stderr %q, want %q", code, stderr, want)
			}
		})
	}
}
