package coreutils

import (
	"bytes"
	"math/rand/v2"
	"os"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// A differential fuzz of the find port against GNU find: random start
// points, options and expressions over the shared tree of the corpus. A
// difference is shrunk to a short argument list before it is reported.

const (
	findFuzzSeed     = 0xf14d
	findFuzzCases    = 600
	findFuzzReports  = 5
	findFuzzRunLimit = 10 * time.Second
)

func TestFindExprDifferential(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the generated cases name Linux file types and GNU locale behaviour")
	}
	seed := uint64(findFuzzSeed)
	if s := os.Getenv("FERN_FIND_FUZZ_SEED"); s != "" {
		n, err := strconv.ParseUint(s, 0, 64)
		if err != nil {
			t.Fatalf("FERN_FIND_FUZZ_SEED=%q: %v", s, err)
		}
		seed = n
	}
	cases := findFuzzCases
	if s := os.Getenv("FERN_FIND_FUZZ_CASES"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			t.Fatalf("FERN_FIND_FUZZ_CASES=%q: want a positive count", s)
		}
		cases = n
	}
	ours := fernBin(t, "find")
	ref := referenceBin(t, "find")
	dir := findSharedTree(t)
	handOver(t, dir)
	t.Logf("reference: %s; seed %#x, %d cases", ref, seed, cases)

	run := func(bin string, args []string) outcome {
		inv := invocation{args: args, dir: dir, timeout: findFuzzRunLimit, unprivileged: true}
		return inv.run(t, bin, "find")
	}
	agree := func(args []string) bool {
		want, got := run(ref, args), run(ours, args)
		return bytes.Equal(want.stdout, got.stdout) && bytes.Equal(want.stderr, got.stderr) && want.how() == got.how()
	}

	r := rand.New(rand.NewPCG(seed, seed^0x2545f491))
	reported := 0
	for i := 0; i < cases; i++ {
		args := findFuzzArgs(r)
		if agree(args) {
			continue
		}
		args = shrinkFindArgs(args, agree)
		want, got := run(ref, args), run(ours, args)
		t.Errorf("find %s differs (case %d of seed %#x, shrunk)\n gnu: %s / %s / %s\nfern: %s / %s / %s",
			quoteArgs(args), i, seed,
			quote(want.stdout), quote(want.stderr), want.how(),
			quote(got.stdout), quote(got.stderr), got.how())
		reported++
		if reported == findFuzzReports {
			t.Fatalf("stopping after %d divergences", reported)
		}
	}
}

func pick[T any](r *rand.Rand, xs ...T) T {
	return xs[r.IntN(len(xs))]
}

func findFuzzArgs(r *rand.Rand) []string {
	args := pick(r, []string{}, []string{}, []string{"-O3"}, []string{"-D", "stat"}, []string{"-D", "search"}, []string{"-D", "rates"}, []string{"-D", "nosuch"})
	start := pick(r, []string{}, []string{"."}, []string{"sub"}, []string{".", "sub"}, []string{"lsub"}, []string{"nosuch"},
		[]string{"-L", "."}, []string{"-H", "lsub"}, []string{"-P"}, []string{"small"}, []string{"sub/"}, []string{"./sub//"},
		[]string{"lsub/"}, []string{""}, []string{"-"}, []string{"--", "."}, []string{"dangling"}, []string{"-L", "dangling"},
		[]string{"-H", "dangling", "lsub"}, []string{"sp ace", "sub/deep/"}, []string{".", "."}, []string{"sub", "", "emptydir"})
	args = append(append([]string{}, args...), start...)
	return append(args, findFuzzExpr(r, 0)...)
}

func findFuzzExpr(r *rand.Rand, depth int) []string {
	if depth > 3 || r.IntN(10) < 4 {
		return findFuzzPrimary(r)
	}
	a, b := findFuzzExpr(r, depth+1), findFuzzExpr(r, depth+1)
	switch r.IntN(5) {
	case 0:
		return append(append(a, "-o"), b...)
	case 1:
		return append(append(a, pick(r, "-a", "-and")), b...)
	case 2:
		return append([]string{pick(r, "!", "-not")}, a...)
	case 3:
		return append(append([]string{"("}, a...), ")")
	}
	return append(append(a, ","), b...)
}

func findFuzzPrimary(r *rand.Rand) []string {
	switch r.IntN(38) {
	case 0, 1, 2:
		return []string{pick(r, "-name", "-iname"), pick(r, "*", "*.c", "?", "s*", "*[ab]*", "[!a-z]*", "*e*", "sub", `\*`, "*.C", "[[:upper:]]*", "", ".*", "*/*")}
	case 3, 4:
		return []string{pick(r, "-path", "-ipath", "-wholename"), pick(r, "*/sub/*", "*deep*", "./sub", "*e?", "*/*/*")}
	case 5, 6:
		return []string{pick(r, "-regex", "-iregex"), pick(r, ".*", `.*\.c`, ".*/s.*", ".*[0-9]", ".*sub.*e.*", `\./[a-z]*`, `.*\(a\|b\)`)}
	case 7, 8, 9:
		return []string{pick(r, "-type", "-xtype"), pick(r, "f", "d", "l", "p", "f,d", "s", "b", "x", "")}
	case 10, 11, 12:
		return []string{"-size", pick(r, "", "+", "-") + pick(r, "0", "1", "2", "7", "100", "1024", "10") + pick(r, "", "c", "k", "M", "b", "w", "G")}
	case 13, 14:
		return []string{"-perm", pick(r, "", "-", "/") + pick(r, "644", "755", "u+x", "g=w", "4000", "u=rwx,g=rx", "a+r", "0", "222", "o+t")}
	case 15:
		return []string{pick(r, "-empty", "-true", "-false", "-readable", "-writable", "-executable", "-prune", "-nouser", "-nogroup")}
	case 16, 17:
		return []string{"-links", pick(r, "1", "+1", "-2", "2")}
	case 18:
		return []string{"-newer", pick(r, "small", "k1", "empty", "nosuch")}
	case 19:
		return []string{pick(r, "-lname", "-ilname"), pick(r, "*", "s*", "*UB", "..", "")}
	case 20:
		return []string{"-samefile", pick(r, "small", "lsmall", "sub", "dangling")}
	case 21, 22, 23:
		return []string{"-printf", pick(r, `%p\n`, `%f %s %y %Y\n`, `%h|%P|%d|%m\n`, `%-10s|%5d|\0`, `%l\n`, `%M %n %k\n`, `%%\c`,
			`[%.3f]\n`, `%Z`, `%z`, `\a\101\x41\n`, `%b %D\n`, `%10.3p\n`, `%t\n`, `%T+ %TY-%Tm %TS\n`, `%T@\n`, `%S\n`,
			`%u %g %U %G\n`, `%-5y%-+3d\n`, `%#m %04m\n`, `%`, `\`, `\q`, `%{`, `%5`, `%T`, `%Tq`)}
	case 24, 25:
		return []string{pick(r, "-print", "-print0", "-ls", "-quit")}
	case 26:
		return []string{pick(r, "-maxdepth", "-mindepth"), pick(r, "0", "1", "2", "-1", "x")}
	case 27:
		return []string{pick(r, "-depth", "-d", "-noleaf", "-xdev", "-ignore_readdir_race", "-mount")}
	case 28:
		return []string{pick(r, "-uid", "-gid", "-user", "-group"), pick(r, "0", "+0", "root", "nosuch", "-1")}
	case 29:
		return []string{pick(r, "-mtime", "-mmin", "-ctime", "-cmin"), pick(r, "+1", "-1", "0", "+100", "x", "1.5")}
	case 30:
		return []string{pick(r, "-fstype", "-inum", "-name", "-bogus", "(", ")", "!", "-o", "-a", ",")}
	case 31:
		return []string{"-regextype", pick(r, "posix-extended", "emacs", "posix-basic", "nosuch", "egrep")}
	case 32:
		return []string{"-newer" + pick(r, "mm", "cm", "Bm", "XY"), "small"}
	case 33:
		return []string{pick(r, "-newermt", "-newerct"), pick(r, "2001-09-09", "@1000000000", "2020-09-13 12:26:40", "garbage")}
	case 34, 35:
		return pick(r, []string{"-exec", "echo", "{}", ";"}, []string{"-exec", "echo", "x{}y", "+"}, []string{"-execdir", "echo", "{}", ";"},
			[]string{"-execdir", "printf", "%s,", "{}", "+"}, []string{"-exec", "false", ";"}, []string{"-exec", "test", "-d", "{}", ";"},
			[]string{"-exec", ";"}, []string{"-exec", "echo"}, []string{"-exec", "echo", "{}", "{}", "+"})
	case 36:
		// -fls to /dev/full waits for #18617.
		return []string{pick(r, "-fprint", "-fprint0", "-fls"), pick(r, "/dev/stdout", "/dev/stderr", "/dev/null")}
	}
	return []string{pick(r, "-fprint", "-fprint0"), "/dev/full"}
}

// shrinkFindArgs drops runs of one to three arguments while the two sides
// still differ. It keeps a command word after each -exec and -execdir, so a
// file of the tree is never run as a command.
func shrinkFindArgs(args []string, agree func([]string) bool) []string {
	for shrunk := true; shrunk; {
		shrunk = false
		for k := 3; k >= 1; k-- {
			for i := 0; i+k <= len(args); {
				cand := append(append([]string{}, args[:i]...), args[i+k:]...)
				if findRunsTreeFile(cand) || agree(cand) {
					i++
					continue
				}
				args, shrunk = cand, true
			}
		}
	}
	return args
}

func findRunsTreeFile(args []string) bool {
	for i, a := range args {
		if a != "-exec" && a != "-execdir" {
			continue
		}
		if i+1 == len(args) {
			return true
		}
		switch args[i+1] {
		case "echo", "printf", "false", "test", ";", "+":
		default:
			return true
		}
	}
	return false
}
