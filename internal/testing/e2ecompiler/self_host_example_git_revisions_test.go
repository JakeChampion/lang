package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gitHistoryFixture makes a repository with a history: commits on two
// branches and a merge, checkouts back and forth that the reflog of HEAD
// records, a remote with a branch that main follows, a branch that
// follows a local branch, an annotated and a light tag, packed refs and a
// directory. It also makes a second repository, `conflict`, whose index
// has the stages 1 to 3 of a conflict. The dates are fixed, so each run
// gives the same names.
func gitHistoryFixture(t *testing.T, oracle gitTool, dir string, hash gitRun) (string, string) {
	t.Helper()
	when := 1700000000
	run := func(at, stdin string, args ...string) {
		t.Helper()
		cmd := oracle.cmd(args...)
		cmd.Dir = at
		cmd.Stdin = strings.NewReader(stdin)
		stamp := fmt.Sprintf("%d +0100", when)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "LC_ALL=C",
			"GIT_AUTHOR_NAME=A", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=C", "GIT_COMMITTER_EMAIL=c@example.com",
			"GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp)
		if out, err := cmd.CombinedOutput(); err != nil && args[0] != "merge" {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(at, name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(at, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(at, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(at string, args ...string) {
		t.Helper()
		when += 3600
		run(at, "", append([]string{"commit", "-q"}, args...)...)
	}
	f := "--object-format=" + hash.format
	upstream := filepath.Join(dir, "upstream")
	repo := filepath.Join(dir, "revs")
	conflict := filepath.Join(dir, "conflict")
	for _, d := range []string{upstream, repo, conflict} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run(upstream, "", "init", "-q", "-b", "main", f, ".")
	write(upstream, "u", "u\n")
	run(upstream, "", "add", "u")
	commit(upstream, "-m", "upstream one")

	run(repo, "", "init", "-q", "-b", "main", f, ".")
	write(repo, "a", "1\n")
	run(repo, "", "add", "a")
	commit(repo, "-m", "first: fix the base")
	write(repo, "a", "2\n")
	commit(repo, "-am", "second line\nwith a body")
	run(repo, "", "checkout", "-q", "-b", "side")
	write(repo, "s", "s\n")
	run(repo, "", "add", "s")
	commit(repo, "-m", "side: add s")
	run(repo, "", "checkout", "-q", "main")
	write(repo, "a", "3\n")
	commit(repo, "-am", "third: fix again")
	run(repo, "", "checkout", "-q", "side")
	write(repo, "s", "t\n")
	commit(repo, "-am", "side two")
	run(repo, "", "checkout", "-q", "main")
	when += 3600
	run(repo, "", "merge", "-q", "--no-ff", "-m", "merge side", "side")
	run(repo, "", "tag", "-a", "v1", "-m", "tag v1", "HEAD~1")
	run(repo, "", "tag", "light", "HEAD^2")
	run(repo, "", "remote", "add", "origin", upstream)
	run(repo, "", "fetch", "-q", "origin")
	run(repo, "", "branch", "-q", "--set-upstream-to=origin/main", "main")
	run(repo, "", "config", "branch.side.remote", ".")
	run(repo, "", "config", "branch.side.merge", "refs/heads/main")
	run(repo, "", "branch", "-q", "nobase", "HEAD~2")
	run(repo, "", "branch", "-q", "--no-track", "other", "origin/main")
	run(repo, "", "checkout", "-q", "--detach", "HEAD~1")
	run(repo, "", "checkout", "-q", "main")
	write(repo, "sub/x", "x\n")
	run(repo, "", "add", "sub")
	commit(repo, "-m", "sub dir")
	run(repo, "", "pack-refs", "--all")

	run(conflict, "", "init", "-q", "-b", "main", f, ".")
	write(conflict, "f", "base\n")
	write(conflict, "k", "keep\n")
	run(conflict, "", "add", "f", "k")
	commit(conflict, "-m", "base")
	run(conflict, "", "checkout", "-q", "-b", "b")
	write(conflict, "f", "theirs\n")
	commit(conflict, "-am", "theirs")
	run(conflict, "", "checkout", "-q", "main")
	write(conflict, "f", "ours\n")
	commit(conflict, "-am", "ours")
	run(conflict, "", "merge", "-q", "b")
	return repo, conflict
}

// TestSelfHostExampleGitRevisions reads each form of a revision with git
// and with the port: the operators, the ranges and the shorthands for the
// parents, the reflog with `@{N}`, `@{-N}` and dates, the upstream, the
// searches of messages, and the paths of the index with their stages. A
// form that names nothing gives the messages of git, with the line that
// git prints for `^` or `~` after a tree.
func TestSelfHostExampleGitRevisions(t *testing.T) {
	oracle := gitOracle(t)
	cli := buildSelfHostCLI(t)
	cases := []string{
		"rev-parse --symbolic-full-name --branches --tags", "rev-parse --no-revs --branches --tags HEAD -- a",
		"rev-parse --all", "rev-parse --symbolic --branches --tags --remotes", "rev-parse --symbolic --glob=heads",
		"rev-parse --not --branches=* --tags=v*", "rev-parse --branches= --tags=no-ref", "rev-parse --short --tags",
		"rev-parse --symbolic --exclude=v* --tags --tags", "rev-parse --exclude=refs/tags/* --all",
		"rev-parse --sq --symbolic --tags=[[:alpha:]]*", "rev-parse --exclude=* HEAD --glob=refs/tags/* --tags",
		"rev-parse --flags --unknown --parents HEAD -- a", "rev-parse --no-flags --parents HEAD -- a",
		"rev-parse --revs-only --max-count=2 --unknown HEAD missing -later", "rev-parse --no-revs --max-count=2 --unknown HEAD -- a",
		"rev-parse --no-flags --no-revs -- a", "rev-parse --no-revs --verify HEAD", "rev-parse --flags --sq --default HEAD --",
		"rev-parse --flags missing --later", "rev-parse --no-flags --end-of-options --unknown", "rev-parse --revs-only -3extra --pretty --pretty=oneline",
		"rev-parse HEAD:a^", "rev-parse HEAD^{tree}^", "rev-parse HEAD^{tree}~2", "rev-parse --verify HEAD^{tree}^",
		"rev-parse v1^", "rev-parse v1^0 v1^{} v1~1 v1^^ light^", "rev-parse HEAD^{tree}^{commit}", "rev-parse HEAD:a^{tree}",
		"rev-parse --symbolic-full-name HEAD @ v1 HEAD^ HEAD^{tree}", "rev-parse --symbolic-full-name v1...HEAD",
		"rev-parse --verify --symbolic-full-name ^HEAD", "rev-parse --symbolic-full-name --default HEAD",
		"rev-parse --symbolic --symbolic-full-name v1", "rev-parse --symbolic-full-name --symbolic HEAD^",
		"rev-parse --symbolic v1 HEAD^ ^HEAD", "rev-parse --sq --symbolic HEAD^!", "rev-parse --symbolic HEAD^@",
		"rev-parse --symbolic HEAD...v1", "rev-parse --symbolic v1..", "rev-parse --symbolic ..v1",
		"rev-parse --symbolic --short HEAD", "rev-parse --verify ^HEAD --symbolic",
		"rev-parse --symbolic --default v1", "rev-parse --not --symbolic HEAD",
		"rev-parse --default HEAD", "rev-parse HEAD --default v1", "rev-parse --default v1 HEAD",
		"rev-parse --default HEAD --default v1", "rev-parse --default unknown", "rev-parse --default",
		"rev-parse --verify --default HEAD", "rev-parse --verify --default HEAD --", "rev-parse --short --default HEAD",
		"rev-parse --default HEAD -- a", "rev-parse --sq --default HEAD --end-of-options", "rev-parse --default HEAD v1..HEAD",
		"rev-parse --local-env-vars", "rev-parse HEAD --local-env-vars", "rev-parse --sq --local-env-vars --git-dir",
		"rev-parse --verify --local-env-vars HEAD", "rev-parse -- --local-env-vars",
		"rev-parse --sq HEAD ^HEAD", "rev-parse HEAD --sq HEAD", "rev-parse --sq --not HEAD", "rev-parse --sq --git-dir HEAD",
		"rev-parse --sq -- --head a'b!c --", "rev-parse --sq HEAD~1..HEAD", "rev-parse --sq --verify HEAD", "rev-parse --verify --sq --bogus HEAD",
		"rev-parse HEAD~1", "rev-parse HEAD^2", "rev-parse HEAD^3",
		"rev-parse main~1..side", "rev-parse main...side", "rev-parse side...main", "rev-parse nobase...side",
		"rev-parse ^HEAD", "rev-parse ^main~2", "rev-parse HEAD^@", "rev-parse HEAD~1^@", "rev-parse HEAD~1^!",
		"rev-parse HEAD~1^-", "rev-parse HEAD~1^-1", "rev-parse HEAD~1^-2", "rev-parse HEAD~1^-3", "rev-parse HEAD^!x",
		"rev-parse ..side", "rev-parse side..", "rev-parse ..", "rev-parse ...", "rev-parse HEAD..HEAD^{tree}", "rev-parse HEAD...HEAD^{tree}",
		"rev-parse --show-object-format", "rev-parse --show-object-format=storage --show-object-format=input --show-object-format=output",
		"rev-parse --output-object-format=storage HEAD", "rev-parse --verify --output-object-format=sha1 HEAD",
		"rev-parse --short --output-object-format=sha256 HEAD", "rev-parse HEAD --output-object-format=bad", "rev-parse --output-object-format HEAD",
		"rev-parse --show-object-format=bad", "rev-parse --show-object-format=", "rev-parse --verify --show-object-format HEAD",
		"rev-parse --short HEAD~1..side", "rev-parse --short HEAD", "rev-parse --verify HEAD~1..side", "rev-parse --verify -q nosuch",
		"rev-parse --verify --end-of-options HEAD", "rev-parse --end-of-options --short", "rev-parse --end-of-options -- HEAD",
		"rev-parse --verify HEAD -- ignored", "rev-parse --verify -- HEAD", "rev-parse --verify -q --end-of-options --short",
		"rev-parse -q --verify HEAD", "rev-parse --verify HEAD main",
		"rev-parse @", "rev-parse @^ @~2", "rev-parse @{0}", "rev-parse @{1}", "rev-parse @{2}", "rev-parse @{5}", "rev-parse @{99}",
		"rev-parse HEAD@{0} HEAD@{1} HEAD@{2} HEAD@{3}", "rev-parse HEAD@{20}", "rev-parse main@{0} main@{1}", "rev-parse side@{1}",
		"rev-parse side@{9}", "rev-parse nosuch@{1}", "rev-parse @{-1}", "rev-parse @{-2}", "rev-parse @{-3}", "rev-parse @{-99}",
		"rev-parse @{-1}^", "rev-parse @{-1}@{1}", "rev-parse @{u}", "rev-parse @{U}", "rev-parse @{upstream}", "rev-parse main@{u}",
		"rev-parse side@{u}", "rev-parse other@{u}", "rev-parse nosuch@{u}", "rev-parse origin/main", "rev-parse main@{u}~0",
		"rev-parse main@{1700000000}", "rev-parse main@{2023-11-15T03:00:00+0000}", "rev-parse HEAD@{2000-01-01T00:00:00+0000}", "rev-parse main@{2023-11-15T00:30:00+0000}", "rev-parse main@{bogus-date}",
		"rev-parse HEAD^{/fix}", "rev-parse HEAD^{/^side}", "rev-parse HEAD^{/body}", "rev-parse HEAD^{/nomatch}", "rev-parse HEAD^{/!-fix}",
		"rev-parse HEAD^{/!!x}", "rev-parse HEAD^{/!x}", "rev-parse HEAD^{/}", "rev-parse HEAD^{/fix}~1", "rev-parse v1^{/two}",
		"rev-parse :/fix", "rev-parse :/side", "rev-parse :/^merge", "rev-parse :/nomatch", "rev-parse :/!-fix",
		"rev-parse :a", "rev-parse :0:a", "rev-parse :1:a", "rev-parse :nosuch", "rev-parse :sub/x", "rev-parse :./a", "rev-parse HEAD:./a",
		"rev-parse HEAD:nosuch", "rev-parse HEAD:sub/nosuch", "rev-parse nosuch:a", "rev-parse a", "rev-parse a nosuch", "rev-parse -- a",
		"rev-parse HEAD -- a", "rev-parse nosuch -- a", "rev-parse HEAD --bogus", "rev-parse --bogus", "rev-parse x*",
		"rev-parse HEAD^^{tree}", "rev-parse HEAD^{commit}^{tree}", "rev-parse v1^{tag}^{}", "rev-parse v1^{object}", "rev-parse HEAD^{blob}",
		"cat-file -t HEAD^{tree}^", "cat-file -t main@{1}", "cat-file -p :a", "cat-file -t @{-1}", "cat-file -t :/fix",
		"ls-tree @{-1}", "ls-tree HEAD^{tree}^",
		"rev-parse HEAD:x", "rev-parse HEAD:./x", "rev-parse :./x", "rev-parse :x", "rev-parse HEAD:../a", "rev-parse x", "rev-parse ../a",
	}
	conflictCases := []string{
		"rev-parse :f", "rev-parse :1:f :2:f :3:f", "rev-parse :0:f", "rev-parse :0:k", "rev-parse :2:k", "rev-parse :4:f",
		"rev-parse :1:nosuch", "cat-file -p :3:f", "cat-file -p :0:f", "ls-tree :2:f",
	}
	for _, run := range gitRuns() {
		port := gitPort(t, cli, run.target)
		t.Run(run.target+"-"+run.format, func(t *testing.T) {
			repo, conflict := gitHistoryFixture(t, oracle, t.TempDir(), run)
			compare := func(dir string, line string) {
				t.Helper()
				args := strings.Fields(line)
				wantOut, wantErr, wantCode := oracle.run(t, dir, "", args...)
				gotOut, gotErr, gotCode := port.run(t, dir, "", args...)
				if gotOut != wantOut || gotErr != wantErr || gotCode != wantCode {
					t.Errorf("git %v in %s:\n got exit %d, stdout %q, stderr %q\nwant exit %d, stdout %q, stderr %q", args, filepath.Base(dir), gotCode, gotOut, gotErr, wantCode, wantOut, wantErr)
				}
			}
			t.Run("split index entries and conflict stages", func(t *testing.T) {
				data, err := os.ReadFile(filepath.Join(conflict, ".git", "index"))
				if err != nil {
					t.Fatal(err)
				}
				alternate := filepath.Join(t.TempDir(), "index")
				if err := os.WriteFile(alternate, data, 0o644); err != nil {
					t.Fatal(err)
				}
				t.Setenv("GIT_INDEX_FILE", alternate)
				g := &gitRemergeRepo{t: t, oracle: oracle, dir: conflict, when: 1700000000}
				g.git("update-index", "--split-index")
				compare(conflict, "rev-parse :1:f :2:f :3:f :k")
				g.git("-c", "splitIndex.maxPercentChange=100", "update-index", "--force-remove", "k")
				compare(conflict, "cat-file -p :3:f")
				compare(conflict, "rev-parse :k")
			})
			t.Run("superproject worktree", func(t *testing.T) {
				outer := t.TempDir()
				gitInit(t, oracle, outer, run)
				inner := filepath.Join(outer, "modules", "nested")
				if err := os.MkdirAll(inner, 0o755); err != nil {
					t.Fatal(err)
				}
				gitInit(t, oracle, inner, run)
				const option = "--show-superproject-working-tree"
				gitCompare(t, oracle, port, inner, "", "rev-parse", option)
				head, stderr, code := oracle.run(t, repo, "", "rev-parse", "HEAD")
				if code != 0 {
					t.Fatal(stderr)
				}
				if _, stderr, code := oracle.run(t, outer, "", "update-index", "--add", "--cacheinfo", "160000,"+strings.TrimSpace(head)+",modules/nested"); code != 0 {
					t.Fatal(stderr)
				}
				gitCompare(t, oracle, port, inner, "", "rev-parse", option, "--path-format=relative", option)
				if _, stderr, code := oracle.run(t, outer, "", "update-index", "--split-index"); code != 0 {
					t.Fatal(stderr)
				}
				gitCompare(t, oracle, port, inner, "", "rev-parse", option)
				t.Setenv("GIT_CEILING_DIRECTORIES", outer)
				gitCompare(t, oracle, port, inner, "", "rev-parse", option)
			})
			t.Run("relative alternate index from a subdirectory", func(t *testing.T) {
				t.Setenv("GIT_INDEX_FILE", ".git/index")
				sub := filepath.Join(repo, "sub")
				gitCompare(t, oracle, port, sub, "", "rev-parse", "--verify", ":a")
				gitCompare(t, oracle, port, sub, "", "cat-file", "-p", ":0:a")
			})
			t.Run("positional path prefix", func(t *testing.T) {
				for _, dir := range []string{repo, filepath.Join(repo, "sub")} {
					compare(dir, "rev-parse --prefix")
					compare(dir, "rev-parse --show-prefix --prefix other/ --show-prefix --show-cdup")
					compare(dir, "rev-parse --prefix sub/ --sq HEAD -- ./x /tmp/file -x")
					compare(dir, "rev-parse --prefix sub/ --prefix new/ -- ../x")
					compare(dir, "rev-parse --prefix sub/ --path-format=relative --git-dir --show-toplevel")
				}
			})
			t.Run("short help", func(t *testing.T) {
				for _, dir := range []string{repo, t.TempDir()} {
					for _, args := range []string{"-h", "-h extra", "-h --", "--sq-quote -h", "--local-env-vars -h"} {
						compare(dir, "rev-parse "+args)
					}
				}
			})
			t.Run("revision count option", func(t *testing.T) {
				for _, args := range []string{"-n", "-n 2 HEAD", "-n HEAD", "--sq -n --", "--revs-only -n3", "--no-revs -n 2", "--no-flags -n3"} {
					compare(repo, "rev-parse "+args)
				}
			})
			t.Run("deep annotated tags", func(t *testing.T) {
				g := &gitRemergeRepo{t: t, oracle: oracle, dir: repo, when: 1700000000}
				target := g.git("rev-parse", "HEAD")
				for i := 0; i < 70; i++ {
					g.git("tag", "-f", "-a", "-m", "nested", "deep", target)
					target = g.git("rev-parse", "refs/tags/deep")
				}
				for _, suffix := range []string{"^{}", "^{commit}", "^{tree}", "^0", "~0"} {
					gitCompare(t, oracle, port, repo, "", "rev-parse", "--verify", "deep"+suffix)
				}
				gitCompare(t, oracle, port, repo, "", "log", "-1", "--format=%H", "deep")
				g.git("tag", "-d", "deep")
			})
			t.Run("batch ambiguous object", func(t *testing.T) {
				dir := t.TempDir()
				gitInit(t, oracle, dir, run)
				// These blob contents have identical four-digit object prefixes.
				first, second := "142", "784"
				if run.format == "sha256" {
					first, second = "126", "337"
				}
				var prefix string
				for _, body := range []string{first, second} {
					out, stderr, code := oracle.run(t, dir, body, "hash-object", "-w", "--stdin")
					if code != 0 {
						t.Fatal(stderr)
					}
					if prefix != "" && !strings.HasPrefix(out, prefix) {
						t.Fatalf("%s does not start with %s", out, prefix)
					}
					prefix = out[:4]
				}
				input := strings.Join([]string{prefix, prefix + "^", prefix + "^{}", prefix + ":file", "absent", ""}, "\n")
				for _, mode := range []string{"--batch", "--batch-check"} {
					gitCompare(t, oracle, port, dir, input, "cat-file", mode)
				}
				gitCompare(t, oracle, port, dir, "info "+prefix+"\ncontents "+prefix+"\n", "cat-file", "--batch-command")
			})
			t.Run("object directory override", func(t *testing.T) {
				oid, stderr, code := oracle.run(t, conflict, "", "rev-parse", "HEAD")
				if code != 0 {
					t.Fatalf("rev-parse HEAD: %s", stderr)
				}
				oid = strings.TrimSpace(oid)
				sub := filepath.Join(repo, "sub")
				for _, tc := range []struct {
					dir string
					env []string
				}{
					{repo, []string{"GIT_OBJECT_DIRECTORY=../conflict/.git/objects"}},
					{sub, []string{"GIT_OBJECT_DIRECTORY=" + filepath.Join(conflict, ".git", "objects")}},
					{sub, []string{"GIT_DIR=../.git", "GIT_OBJECT_DIRECTORY=../../conflict/.git/objects"}},
				} {
					gitCompareEnv(t, oracle, port, tc.dir, tc.env, "cat-file", "-p", oid)
				}
			})
			t.Run("resolve git directory", func(t *testing.T) {
				outside := t.TempDir()
				dir := filepath.Join(repo, ".git")
				if err := os.WriteFile(filepath.Join(outside, "linked"), []byte("gitdir: "+dir+"\r\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(outside, "broken"), []byte("bad"), 0o644); err != nil {
					t.Fatal(err)
				}
				for _, command := range []string{"rev-parse --resolve-git-dir linked", "rev-parse --resolve-git-dir broken", "rev-parse --resolve-git-dir", "rev-parse --resolve-git-dir absent"} {
					compare(outside, command)
				}
				sub := filepath.Join(repo, "sub")
				compare(sub, "rev-parse --resolve-git-dir ../.git")
				compare(sub, "rev-parse --git-dir --resolve-git-dir .git")
				compare(repo, "rev-parse --sq --resolve-git-dir .git --resolve-git-dir ./.git")
			})
			t.Run("discovered gitfile", func(t *testing.T) {
				nested := filepath.Join(repo, "nested")
				sub := filepath.Join(nested, "sub")
				if err := os.MkdirAll(sub, 0o755); err != nil {
					t.Fatal(err)
				}
				entry := filepath.Join(nested, ".git")
				for _, contents := range []string{"invalid", "gitdir: missing\n", "gitdir: \n", "gitdir: ../.git\r\n"} {
					if err := os.WriteFile(entry, []byte(contents), 0o644); err != nil {
						t.Fatal(err)
					}
					for _, dir := range []string{nested, sub} {
						compare(dir, "rev-parse --git-dir --absolute-git-dir HEAD")
						compare(dir, "hash-object --stdin")
					}
				}
				if err := os.Remove(entry); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(entry, 0o755); err != nil {
					t.Fatal(err)
				}
				compare(sub, "rev-parse --git-dir HEAD")
			})
			t.Run("common directory and positional path format", func(t *testing.T) {
				linked := filepath.Join(t.TempDir(), "linked")
				if _, stderr, code := oracle.run(t, repo, "", "worktree", "add", "--detach", linked, "HEAD"); code != 0 {
					t.Fatal(stderr)
				}
				t.Cleanup(func() {
					if _, stderr, code := oracle.run(t, repo, "", "worktree", "remove", linked); code != 0 {
						t.Error(stderr)
					}
				})
				for _, dir := range []string{repo, filepath.Join(repo, "sub"), linked, filepath.Join(linked, "sub")} {
					compare(dir, "rev-parse --git-common-dir --path-format=relative --git-dir --git-common-dir --absolute-git-dir --path-format=absolute --git-common-dir")
				}
				query := "rev-parse --shared-index-path --path-format=absolute --shared-index-path --path-format=relative --shared-index-path"
				compare(linked, query)
				if _, stderr, code := oracle.run(t, linked, "", "update-index", "--split-index"); code != 0 {
					t.Fatal(stderr)
				}
				compare(linked, query)
				compare(filepath.Join(linked, "sub"), query)
				for _, dir := range []string{repo, filepath.Join(repo, "sub"), linked, filepath.Join(linked, "sub")} {
					compare(dir, "rev-parse --git-path")
					compare(dir, "rev-parse --git-path HEAD --git-path config.lock --git-path refs/heads/x --git-path refs/worktree/x")
					compare(dir, "rev-parse --git-path info/sparse-checkout --git-path logs/HEAD --git-path logs/refs/heads/x")
					compare(dir, "rev-parse --path-format=absolute --git-path missing/a --path-format=relative --git-path objects/pack")
				}
				compare(repo, "rev-parse --path-format")
				compare(repo, "rev-parse --path-format relative")
				compare(repo, "rev-parse --path-format=unexpected")
				t.Setenv("GIT_DIR", "./.git")
				t.Setenv("GIT_COMMON_DIR", "./.git")
				compare(repo, "rev-parse --git-common-dir --path-format=relative --git-common-dir")
			})
			t.Run("discovered repository with explicit worktree", func(t *testing.T) {
				repo := t.TempDir()
				gitInit(t, oracle, repo, run)
				worktree := filepath.Join(repo, "sub")
				nested := filepath.Join(worktree, "nested")
				if err := os.MkdirAll(nested, 0o755); err != nil {
					t.Fatal(err)
				}
				for _, cwd := range []string{repo, worktree, nested} {
					for _, format := range []string{"", "--path-format=relative", "--path-format=absolute"} {
						args := strings.Fields("rev-parse " + format + " --git-dir --git-common-dir --git-path HEAD --git-path index --show-prefix")
						gitCompareEnv(t, oracle, port, cwd, []string{"GIT_WORK_TREE=" + worktree}, args...)
					}
					gitCompareEnv(t, oracle, port, cwd, []string{"GIT_WORK_TREE=" + worktree}, "rev-parse", "--prefix", "sub/", "--resolve-git-dir", ".git")
				}
			})
			t.Run("absolute git directory", func(t *testing.T) {
				compare(repo, "rev-parse --git-dir --absolute-git-dir")
				compare(filepath.Join(repo, "sub"), "rev-parse --sq --absolute-git-dir")
				outside := t.TempDir()
				if err := os.Symlink(filepath.Join(repo, ".git"), filepath.Join(outside, "repo-link")); err != nil {
					t.Fatal(err)
				}
				t.Setenv("GIT_DIR", "repo-link")
				compare(outside, "rev-parse --git-dir --absolute-git-dir")
				t.Setenv("GIT_DIR", "link-file")
				for _, contents := range []string{"gitdir: repo-link\r\n", "invalid", "gitdir: missing\n", "gitdir: \n"} {
					if err := os.WriteFile(filepath.Join(outside, "link-file"), []byte(contents), 0o644); err != nil {
						t.Fatal(err)
					}
					compare(outside, "rev-parse --git-dir --absolute-git-dir HEAD")
				}
				t.Setenv("GIT_DIR", ".")
				compare(outside, "rev-parse --absolute-git-dir")
			})
			t.Run("byte-valued working directory", func(t *testing.T) {
				dir := filepath.Join(repo, "dir-\xff", "sub-\xfe")
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				for _, command := range []string{"rev-parse --git-dir", "rev-parse HEAD", "cat-file -t HEAD", "ls-tree --full-tree HEAD"} {
					compare(dir, command)
				}
			})
			t.Run("local environment before discovery", func(t *testing.T) {
				t.Setenv("GIT_DIR", "absent.git")
				out := t.TempDir()
				compare(out, "rev-parse --local-env-vars --local-env-vars")
				compare(out, "rev-parse --local-env-vars HEAD")
			})
			head, stderr, code := oracle.run(t, repo, "", "rev-parse", "HEAD")
			if code != 0 {
				t.Fatal(stderr)
			}
			prefix := strings.ToUpper(head[:5])
			for _, opts := range []string{"", "--verify ", "--not ", "--short=6 ", "--quiet --verify "} {
				compare(repo, "rev-parse "+opts+"--disambiguate="+prefix)
			}
			compare(repo, "rev-parse --not HEAD --not HEAD")
			compare(repo, "rev-parse --disambiguate=nonhex")
			for _, dir := range []string{repo, filepath.Join(repo, "sub")} {
				for _, c := range cases {
					compare(dir, c)
				}
			}
			if out, stderr, code := port.run(t, repo, "", "rev-parse", "--show-ref-format", "--show-object-format=compat"); out != "files\n\n" || stderr != "" || code != 0 {
				t.Errorf("repository formats: got %q, %q, exit %d", out, stderr, code)
			}
			for _, c := range conflictCases {
				compare(conflict, c)
			}
			if _, stderr, code := oracle.run(t, repo, "", "-c", "user.name=A", "-c", "user.email=a@example.com", "tag", "-a", "tree-tag", "-m", "a tree", "HEAD^{tree}"); code != 0 {
				t.Fatal(stderr)
			}
			compare(repo, "rev-parse --verify tree-tag^0")
			compare(repo, "rev-parse --verify tree-tag~1")
			t.Run("reflog records", func(t *testing.T) {
				head, _, _ := oracle.run(t, repo, "", "rev-parse", "HEAD")
				parent, _, _ := oracle.run(t, repo, "", "rev-parse", "HEAD^")
				head, parent = strings.TrimSpace(head), strings.TrimSpace(parent)
				path := filepath.Join(repo, ".git", "logs", "HEAD")
				for _, record := range []string{
					"",
					parent + " " + head + " C <c@example.com> 1700000040 +0100\told\n",
					head + " " + parent + " C <c@example.com> 1700000045 -0200\tstale tip\n",
					head + " " + parent + " C <c@example.com> 0 +0100\tbad time\n",
					head + " " + parent + " C <c@example.com> 1700000045 +01X0\tbad zone\n",
					head + " " + parent + " C <c@example.com> 1700000045 +0100\tno newline",
				} {
					if err := os.WriteFile(path, []byte(record), 0o644); err != nil {
						t.Fatal(err)
					}
					gitCompare(t, oracle, port, repo, "", "log", "-g", "--format=%gD|%gs")
					gitCompare(t, oracle, port, repo, "", "rev-parse", "HEAD@{0}")
					gitCompare(t, oracle, port, repo, "", "rev-parse", "HEAD@{1}")
				}
			})
			t.Run("bisect terms and exclusions", func(t *testing.T) {
				work := t.TempDir()
				gitFixture(t, oracle, work, run)
				for _, name := range []string{"bad", "bad-old", "good-1", "broken", "working-1", "skip-1"} {
					if _, stderr, code := oracle.run(t, work, "", "update-ref", "refs/bisect/"+name, "HEAD"); code != 0 {
						t.Fatal(stderr)
					}
				}
				check := func() {
					t.Helper()
					for _, opts := range []string{"--bisect", "--symbolic --bisect", "--not --bisect", "--symbolic --exclude=* --bisect --all"} {
						compare(work, "rev-parse "+opts)
					}
				}
				check()
				for _, terms := range []string{"broken\nworking", "good\ngood\n", "bad\n", ""} {
					if err := os.WriteFile(filepath.Join(work, ".git", "BISECT_TERMS"), []byte(terms), 0o644); err != nil {
						t.Fatal(err)
					}
					check()
				}
			})
			t.Run("hidden reference selectors", func(t *testing.T) {
				work := t.TempDir()
				gitFixture(t, oracle, work, run)
				for _, pair := range [][2]string{{"transfer.hideRefs", "refs/heads///"}, {"fetch.hideRefs", "!refs/heads/side"}, {"receive.hideRefs", "refs/tags"}} {
					if _, stderr, code := oracle.run(t, work, "", "config", "--add", pair[0], pair[1]); code != 0 {
						t.Fatal(stderr)
					}
				}
				for _, opts := range []string{
					"--exclude-hidden=fetch --all --all", "--exclude-hidden=receive --glob=tags/*",
					"--exclude-hidden=fetch --tags", "--exclude-hidden=uploadpack --branches=side",
					"--exclude-hidden=fetch --bisect --exclude-hidden=receive", "--exclude-hidden=unknown",
					"--exclude=refs/tags/* --exclude-hidden=fetch --glob=refs/* --all",
				} {
					compare(work, "rev-parse --symbolic "+opts)
				}
			})
			t.Run("short reference names", func(t *testing.T) {
				work := t.TempDir()
				gitFixture(t, oracle, work, run)
				if _, stderr, code := oracle.run(t, work, "", "update-ref", "refs/tags/side", "HEAD"); code != 0 {
					t.Fatal(stderr)
				}
				for _, opts := range []string{
					"--abbrev-ref HEAD", "--abbrev-ref=loose refs/tags/side", "--abbrev-ref=strict refs/tags/side",
					"--abbrev-ref refs/heads/side", "--symbolic --abbrev-ref side", "--abbrev-ref HEAD^0",
					"--abbrev-ref=strict --sq --not refs/heads/side", "--abbrev-ref=bad",
				} {
					compare(work, "rev-parse "+opts)
				}
				for _, value := range []string{"00", "bad", "false"} {
					if _, stderr, code := oracle.run(t, work, "", "config", "--add", "core.warnAmbiguousRefs", value); code != 0 {
						t.Fatal(stderr)
					}
					compare(work, "rev-parse --abbrev-ref side")
					compare(work, "rev-parse --abbrev-ref=unknown")
				}
			})
			t.Run("shallow boundaries", func(t *testing.T) {
				head, stderr, code := oracle.run(t, repo, "", "rev-parse", "HEAD")
				if code != 0 {
					t.Fatal(stderr)
				}
				path := filepath.Join(repo, ".git", "shallow")
				compare(repo, "rev-parse --is-shallow-repository")
				for _, line := range []string{"", strings.ToUpper(strings.TrimSpace(head)) + "\xff\n", "bad\x00ignored\n"} {
					if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
						t.Fatal(err)
					}
					compare(repo, "rev-parse --git-dir --is-shallow-repository")
					compare(repo, "rev-parse HEAD^")
					compare(repo, "log --format=%H -2")
				}
			})
		})
	}
}

func TestSelfHostExampleGitShellQuote(t *testing.T) {
	oracle := gitOracle(t)
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		port := gitPort(t, cli, target)
		for _, args := range [][]string{nil, {""}, {"a b", "a'!b", "'!", "\t\n", "--", "--verify", "\xff"}} {
			cmd := append([]string{"rev-parse", "--sq-quote"}, args...)
			want, wantErr, wantCode := oracle.run(t, dir, "", cmd...)
			got, gotErr, gotCode := port.run(t, dir, "", cmd...)
			if got != want || gotErr != wantErr || gotCode != wantCode {
				t.Errorf("%s %q: got (%q, %q, %d), want (%q, %q, %d)", target, args, got, gotErr, gotCode, want, wantErr, wantCode)
			}
		}
	}
}
