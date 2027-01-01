package coreutils

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func init() {
	registerCorpus("ls", lsCases)
	registerCorpus("dir", dirCases)
	registerCorpus("vdir", vdirCases)
}

func lsTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	readPaths := []string{dir}
	j := func(parts ...string) string { return filepath.Join(append([]string{dir}, parts...)...) }
	write := func(path string, n int) {
		t.Helper()
		if err := os.WriteFile(path, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mkdir := func(path string, mode os.FileMode) {
		t.Helper()
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		readPaths = append(readPaths, path)
	}
	link := func(target, path string) {
		t.Helper()
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		readPaths = append(readPaths, path)
	}
	stamp := func(path string, sec int64) {
		t.Helper()
		tv := []syscall.Timespec{{Sec: sec, Nsec: 123456789}, {Sec: sec, Nsec: 123456789}}
		if err := syscall.UtimesNano(path, tv); err != nil {
			t.Fatal(err)
		}
	}

	write(j("plain"), 3)
	write(j("empty"), 0)
	write(j("big"), 100000)
	mkdir(j("adir"), 0o755)
	mkdir(j("bdir"), 0o755)
	mkdir(j("bdir", "nested"), 0o755)
	write(j("bdir", "nested", "deep"), 1)
	write(j("adir", "inner"), 2)
	link("plain", j("link_ok"))
	link("nosuch", j("link_broken"))
	link("adir", j("link_dir"))
	seedFifo(t, j("afifo"))
	if err := os.Link(j("plain"), j("hardlink")); err != nil {
		t.Fatal(err)
	}

	write(j("exe"), 0)
	write(j("setuid"), 0)
	write(j("setgid"), 0)
	write(j("nox-setuid"), 0)
	if err := os.Chmod(j("exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(j("setuid"), os.ModeSetuid|0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(j("setgid"), os.ModeSetgid|0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(j("nox-setuid"), os.ModeSetuid|0o644); err != nil {
		t.Fatal(err)
	}
	mkdir(j("d-sticky"), os.ModeSticky|0o755)
	mkdir(j("d-otherw"), 0o777)
	mkdir(j("d-sticky-otherw"), os.ModeSticky|0o777)

	write(j("a.c"), 1)
	write(j("b.h"), 1)
	write(j("c.txt"), 1)
	write(j("d.TXT"), 1)
	write(j("e.tar.gz"), 1)
	write(j("backup~"), 1)

	write(j("sp ace"), 1)
	write(j("quo'te"), 1)
	write(j("dq\"x"), 1)
	write(j("bs\\x"), 1)
	write(j("dollar$x"), 1)
	write(j("tab\tx"), 1)
	write(j("nl\nx"), 1)
	write(j("ctl\001x"), 1)
	write(j("utf8\303\251"), 1)

	write(j(".dotfile"), 1)
	write(j(".hidden"), 1)
	mkdir(j(".dotdir"), 0o755)

	for _, n := range []string{"Aa", "Bb", "aB", "a_b", "aa", "z1", "z9", "z10", "z100"} {
		write(j(n), 1)
	}

	write(j("s1"), 1)
	write(j("s5"), 5)
	write(j("s3a"), 3)
	write(j("s3b"), 3)

	now := time.Now().Unix()
	write(j("t-recent"), 0)
	write(j("t-older"), 0)
	write(j("t-epoch"), 0)
	write(j("t-y2020"), 0)
	write(j("t-future"), 0)
	stamp(j("t-recent"), now-3600)
	stamp(j("t-older"), now-183*86400)
	stamp(j("t-epoch"), 0)
	stamp(j("t-y2020"), 1577934245)
	stamp(j("t-future"), now+86400*30)
	write(j("t-split"), 0)
	if err := os.Chtimes(j("t-split"), time.Unix(now-200*86400, 0), time.Unix(now-190*86400, 0)); err != nil {
		t.Fatal(err)
	}

	mkdir(j("empty-dir"), 0o755)
	mkdir(j("one-dir"), 0o755)
	write(j("one-dir", "only"), 1)

	mkdir(j("colon:dir"), 0o755)
	write(j("colon:dir", "in"), 1)
	mkdir(j("sp dir"), 0o755)
	write(j("sp dir", "in"), 1)

	args := append([]string{"-h", "-a", "-d", "@" + strconv.FormatInt(now+30*86400, 10), "--"}, readPaths...)
	argv := crossArgv(referenceBin(t, "touch"), args...)
	if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
		t.Fatalf("pin listing fixture access times: %v\n%s", err, out)
	}

	return dir
}

func lsCases(t *testing.T) []invocation {
	cases := listingCases(t, "ls")
	if runtime.GOOS == "linux" {
		dir := t.TempDir()
		for _, name := range []string{"a\xff", "a\xff2", "a\xff10", ".hidden\x80", "backup\xfe~", "line\nend", "valid-é"} {
			if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, args := range [][]string{{"-v"}, {"-vr"}, {"-A"}, {"-B"}, {"--zero", "-v"}, {"-av"}, {"-arv", "-I", "a?2"}, {"-v", "--hide=a*"}, {"-Av", "--hide=a*"},
			{"-l"}, {"-la"}, {"-C"}, {"-x", "-w", "30"}, {"-m"}, {"-q"}, {"-F"}, {"-R"}, {"-U"}, {"-S"}, {"-b"},
			{"--quoting-style=c"}, {"--quoting-style=shell-escape"}, {"--quoting-style=locale"}, {"--hide=a*", "-C"},
			{"-f"}, {"-aU"}, {"-fi"}, {"-ai"},
		} {
			cases = append(cases, invocation{name: "raw-names" + strings.Join(args, ""), dir: dir, args: args})
		}
		// A single quote beside a control byte. The gnulib of findutils 4.9.0
		// writes these names in another way, which xargs follows and ls does not.
		quoted := t.TempDir()
		for _, name := range []string{"it's \x02", "\x02'\x01", "\x01'", "'\x01", "a'\x01b", "\x02'", "\x02'x\x01y", "a'b"} {
			if err := os.WriteFile(filepath.Join(quoted, name), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, style := range []string{"shell", "shell-always", "shell-escape", "shell-escape-always"} {
			cases = append(cases, invocation{name: "quoted-names-" + style, dir: quoted, args: []string{"--quoting-style=" + style}})
		}
		// Only the shell, shell-escape and c-maybe styles align a name
		// that has no quotes. A name can start with a quote character.
		quote1st := t.TempDir()
		for _, name := range []string{`"dq`, "'sq", "plain", "x"} {
			if err := os.WriteFile(filepath.Join(quote1st, name), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, args := range [][]string{{"-qC", "-w", "40"}, {"-qx", "-w", "40"}, {"-ql"}, {"-C", "-w", "40", "--quoting-style=shell"}} {
			cases = append(cases, invocation{name: "quote-first-byte" + strings.Join(args, ""), dir: quote1st, args: args})
		}
		cases = append(cases, utf8NameCases(t)...)
	}
	return cases
}

// In a UTF-8 locale, a character of the print class is not an escape, and
// the columns of a name are its character widths.
func utf8NameCases(t *testing.T) []invocation {
	dir := t.TempDir()
	for _, name := range []string{
		"é x", "a’b", "a‘b", "wide猫", "z​w", "é", "é\x01", "n\u0085l",
		`a\b`, "it’s ok", "it's é", "x y", "a:é", "emoji😀",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub:é’"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Names that are not UTF-8, as operands and as the entries of a directory.
	if err := os.Mkdir(filepath.Join(dir, "bad"), 0o755); err != nil {
		t.Fatal(err)
	}
	var invalid []string
	for _, name := range []string{"a\xe0\x80", "b\xe7\x8c", "c\xe7\x8cx", "d\xe0\x80\x80", "é\xff", "f\xf8\x80\x80", "g\xc0\x80"} {
		if err := os.WriteFile(filepath.Join(dir, "bad", name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		invalid = append(invalid, "bad/"+name)
	}
	utf8 := []string{"LC_ALL=C.UTF-8"}
	var cases []invocation
	add := func(name string, args ...string) {
		cases = append(cases, invocation{name: "utf8-names-" + name, args: args, dir: dir, env: utf8})
	}
	for _, style := range []string{
		"literal", "shell", "shell-always", "shell-escape",
		"shell-escape-always", "c", "c-maybe", "escape", "locale", "clocale",
	} {
		add(style, "--quoting-style="+style)
		add(style+"-header", "-R", "--quoting-style="+style, "sub:é’")
		add(style+"-invalid", append([]string{"-d", "--quoting-style=" + style, "--"}, invalid...)...)
		add(style+"-invalid-dir", "--quoting-style="+style, "bad")
	}
	for _, args := range [][]string{
		{"-q"}, {"-q", "--quoting-style=shell"}, {"-C", "-w", "40"}, {"-x", "-w", "40", "-q"},
		{"-C", "-w", "40", "--quoting-style=shell-escape"}, {"-m", "-w", "30"},
		{"--sort=width", "-1"}, {"--sort=width", "-1", "-q"},
	} {
		add("layout"+strings.Join(args, ""), args...)
		add("layout-invalid"+strings.Join(args, ""), append(append([]string{"-d"}, args...), append([]string{"--"}, invalid...)...)...)
		add("layout-invalid-dir"+strings.Join(args, ""), append(append([]string{}, args...), "bad")...)
	}
	return cases
}

func dirCases(t *testing.T) []invocation {
	return listingCases(t, "dir")
}

func vdirCases(t *testing.T) []invocation {
	return listingCases(t, "vdir")
}

func listingCases(t *testing.T, util string) []invocation {
	dir := lsTree(t)
	var cases []invocation
	add := func(name string, args ...string) {
		cases = append(cases, invocation{name: name, args: args, dir: dir})
	}
	env := func(name string, envs []string, args ...string) {
		cases = append(cases, invocation{name: name, args: args, dir: dir, env: envs})
	}

	add("bare")
	for _, flag := range []string{
		"-a", "-A", "-b", "-B", "-c", "-C", "-d", "-D", "-F", "-g",
		"-G", "-h", "-H", "-i", "-k", "-l", "-L", "-m", "-n", "-N", "-o",
		"-p", "-q", "-Q", "-r", "-R", "-s", "-S", "-t", "-u", "-U", "-v",
		"-x", "-X", "-Z", "-1",
	} {
		add("flag"+flag, flag)
	}
	for _, long := range []string{
		"--all", "--escape", "--directory", "--dired", "--full-time",
		"--group-directories-first", "--human-readable", "--inode",
		"--kibibytes", "--numeric-uid-gid", "--no-group",
		"--hide-control-chars", "--reverse", "--size", "--almost-all",
		"--ignore-backups", "--classify", "--file-type", "--si",
		"--dereference-command-line",
		"--dereference-command-line-symlink-to-dir", "--dereference",
		"--literal", "--quote-name", "--recursive", "--show-control-chars",
		"--zero", "--context", "--author",
	} {
		add("long"+long, long)
	}

	add("long-plain", "-l")
	add("long-all", "-la")
	add("long-numeric", "-ln")
	add("long-author", "-l", "--author")
	add("long-context", "-lZ")
	add("long-author-context", "-l", "--author", "-Z")
	add("long-no-owner", "-lg")
	add("long-no-group", "-lG")
	add("long-o", "-lo")
	add("long-inode", "-li")
	add("long-blocks", "-ls")
	add("long-inode-blocks", "-lis")
	add("long-everything", "-lisZ", "--author")
	add("long-one-file", "-l", "plain")
	add("long-dangling-link", "-l", "link_broken")
	add("long-dir-itself", "-ld", "adir")
	add("long-empty-dir", "-l", "empty-dir")

	add("long-dev-null", "-l", "--time-style=+%Y", "/dev/null")
	add("long-dev-pair", "-l", "--time-style=+%Y", "/dev/null", "/dev/zero")
	add("long-dev-and-file", "-l", "--time-style=+%Y", "/dev/null", "plain")
	add("long-dev-numeric", "-ln", "--time-style=+%Y", "/dev/null")

	add("size-k", "-lk")
	add("size-k-blocks", "-sk")
	add("size-human", "-lh")
	add("size-human-blocks", "-lsh")
	add("size-si", "-l", "--si")
	add("size-block-1", "-l", "--block-size=1")
	env("locale-grouped-block-count", []string{"LC_ALL=", "LANG=C", "LC_NUMERIC=fr_FR.UTF-8", "LC_CTYPE=fr_FR.UTF-8"}, "-s", "--block-size='1", "plain")
	add("explicit-block-size-beats-kibibytes", "-s", "--block-size=1", "-k", "plain")
	env("locale-human-block-count", []string{"LC_ALL=", "LANG=C", "LC_NUMERIC=de_DE.UTF-8"}, "-sh", "plain")
	add("size-block-512", "-l", "--block-size=512")
	add("size-block-1k", "-l", "--block-size=1K")
	add("size-block-suffix", "-l", "--block-size=K")
	add("size-block-kib", "-l", "--block-size=KiB")
	add("size-block-blocks", "-s", "--block-size=1")
	env("size-env-ls", []string{"LS_BLOCK_SIZE=K"}, "-s")
	env("size-env-block", []string{"BLOCK_SIZE=K"}, "-s")
	env("size-env-blocksize", []string{"BLOCKSIZE=K"}, "-s")
	env("size-env-unparsable", []string{"LS_BLOCK_SIZE=bogus"}, "-s")
	env("size-env-posix", []string{"POSIXLY_CORRECT=1"}, "-s")
	env("size-env-beaten-by-option", []string{"LS_BLOCK_SIZE=K"}, "-s", "-k")

	for _, key := range []string{"-t", "-S", "-U", "-v", "-X"} {
		add("sort"+key, key)
		add("sort"+key+"-reverse", key, "-r")
		add("sort"+key+"-long", "-l", key)
	}
	add("sort-name-reverse", "-r")
	for _, word := range []string{"none", "time", "size", "extension", "version", "width"} {
		add("sort-word-"+word, "--sort="+word)
		add("sort-word-"+word+"-reverse", "--sort="+word, "-r")
	}
	add("sort-size-tie", "-S", "s1", "s3a", "s3b", "s5")
	add("sort-size-tie-reverse", "-Sr", "s1", "s3a", "s3b", "s5")
	add("sort-time-atime", "-tu")
	add("sort-time-ctime", "-tc")
	add("sort-time-word-atime", "-t", "--time=atime")
	add("sort-time-word-ctime", "-t", "--time=ctime")
	add("sort-dirs-first", "--group-directories-first")
	add("sort-dirs-first-reverse", "--group-directories-first", "-r")
	add("sort-dirs-first-long", "-l", "--group-directories-first")
	add("sort-dirs-first-time", "-t", "--group-directories-first")

	for _, word := range []string{"atime", "access", "use", "ctime", "status", "mtime", "modification", "birth", "creation"} {
		add("time-word-"+word, "-l", "--time="+word)
	}
	add("time-birth-full", "-l", "--time=birth", "--full-time")
	add("sort-time-word-birth", "-t", "--time=birth")
	add("sort-time-word-birth-reverse", "-tr", "--time=birth")
	if runtime.GOOS == "linux" {
		add("time-birth-none", "-l", "--time=birth", "/proc/version", "a.c")
		add("sort-time-birth-none", "-t", "--time=birth", "/proc/version", "a.c")
	}
	for _, style := range []string{
		"full-iso", "long-iso", "iso", "locale", "posix-full-iso",
		"posix-long-iso", "posix-iso", "posix-locale",
	} {
		add("time-style-"+style, "-l", "--time-style="+style)
	}
	add("time-style-format", "-l", "--time-style=+%Y-%m-%d")
	add("time-style-two-lines", "-l", "--time-style=+NONRECENT\n+RECENT")
	add("time-style-empty", "-l", "--time-style=+")
	for _, format := range rawTimeFormats() {
		add("raw time format "+quote([]byte(format)), "-l", "--time-style=+"+format)
	}
	add("time-full-time", "--full-time")
	add("time-full-time-beats-style", "--full-time", "--time-style=iso")
	add("time-style-beats-full-time", "--time-style=iso", "--full-time")
	env("time-style-env", []string{"TIME_STYLE=long-iso"}, "-l")
	env("time-style-env-beaten", []string{"TIME_STYLE=long-iso"}, "-l", "--time-style=iso")
	env("time-style-env-format", []string{"TIME_STYLE=+%Y"}, "-l")
	add("time-recent-boundary", "-l", "t-recent", "t-older", "t-epoch", "t-future")
	add("time-recent-boundary-iso", "-l", "--time-style=iso", "t-recent", "t-older")
	add("time-split-mtime", "-l", "t-split")
	add("time-split-atime", "-lu", "t-split")
	add("time-split-ctime", "-lc", "t-split")

	for _, style := range []string{
		"literal", "shell", "shell-always", "shell-escape",
		"shell-escape-always", "c", "c-maybe", "escape", "locale", "clocale",
	} {
		add("quote-style-"+style, "--quoting-style="+style)
		add("quote-style-"+style+"-long", "-l", "--quoting-style="+style)
	}
	env("quote-env", []string{"QUOTING_STYLE=shell-escape"})
	env("quote-env-bogus", []string{"QUOTING_STYLE=bogus"})
	env("quote-env-beaten", []string{"QUOTING_STYLE=c"}, "--quoting-style=literal")
	add("quote-qmark", "-q")
	add("quote-qmark-escape", "-q", "-b")
	add("quote-qmark-c", "-q", "-Q")
	add("quote-qmark-shell", "-q", "--quoting-style=shell")
	add("quote-qmark-shell-always", "-q", "--quoting-style=shell-always")
	add("quote-qmark-shell-escape", "-q", "--quoting-style=shell-escape")
	add("link-quote-outside-C", "--hyperlink=always", "--quoting-style=shell-escape", "-C", "-w", "80")
	add("link-quote-outside-across", "--hyperlink=always", "--quoting-style=shell-escape", "-x", "-w", "80")
	add("link-quote-outside-long", "--hyperlink=always", "--quoting-style=shell-escape", "-l")
	add("link-quote-inside-commas", "--hyperlink=always", "--quoting-style=shell-escape", "-m", "-w", "80")
	add("link-quote-inside-one", "--hyperlink=always", "--quoting-style=shell-escape", "-1")
	add("link-quote-unlimited", "--hyperlink=always", "--quoting-style=shell-escape", "-C", "-w", "0")
	add("link-quote-coloured", "--hyperlink=always", "--quoting-style=shell-escape", "--color=always", "-C", "-w", "80")
	add("link-heading-recursive", "--hyperlink=always", "-R")
	add("link-heading-operands", "--hyperlink=always", "-f", ".", "..")
	add("link-heading-quoted", "--hyperlink=always", "--quoting-style=shell-always", "-lR")
	add("link-quote-dired", "--hyperlink=always", "--quoting-style=shell-escape", "-l", "--dired")
	add("link-quote-shell-always", "--hyperlink=always", "--quoting-style=shell-always", "-C", "-w", "80")
	add("quote-qmark-literal", "-q", "-N")
	add("quote-show-control", "--show-control-chars")
	add("quote-show-control-after-q", "-q", "--show-control-chars")
	add("quote-q-after-show-control", "--show-control-chars", "-q")
	add("quote-last-wins-b-then-N", "-b", "-N")
	add("quote-last-wins-N-then-b", "-N", "-b")
	add("quote-header-colon", "-R", "colon:dir")
	add("quote-header-colon-escape", "-bR", "colon:dir")
	add("quote-header-space", "-bR", "sp dir")
	add("quote-header-styles", "-R", "--quoting-style=shell-always", "colon:dir")
	add("quote-header-c-maybe", "-R", "--quoting-style=c-maybe", "colon:dir")

	for _, w := range []string{"1", "2", "3", "5", "8", "13", "20", "26", "40", "60", "79", "80", "81", "200"} {
		add("cols-C-w"+w, "-C", "-w", w)
		add("cols-x-w"+w, "-x", "-w", w)
		add("cols-m-w"+w, "-m", "-w", w)
	}
	for _, count := range []int{17, 67, 137} {
		fixture := t.TempDir()
		for i := 0; i < count; i++ {
			name := strconv.Itoa(1000+i) + strings.Repeat("x", (i*17)%29)
			if err := os.WriteFile(filepath.Join(fixture, name), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, width := range []string{"1", "3", "5", "13", "21", "39", "40", "41", "79", "80", "81", "199", "200", "201"} {
			for _, format := range []string{"-C", "-x"} {
				cases = append(cases, invocation{
					name: "cols-ragged-" + strconv.Itoa(count) + "-" + width + format,
					args: []string{format, "-w", width}, dir: fixture,
				})
			}
		}
	}
	for _, ts := range []string{"0", "1", "3", "4", "8", "16"} {
		add("cols-tab"+ts, "-C", "-w", "60", "-T", ts)
		add("cols-tab"+ts+"-across", "-x", "-w", "60", "-T", ts)
		add("cols-tab"+ts+"-tabsize", "-C", "-w", "60", "--tabsize="+ts)
	}
	add("cols-unlimited-C", "-C", "-w", "0")
	add("cols-unlimited-x", "-x", "-w", "0")
	add("cols-unlimited-m", "-m", "-w", "0")
	add("cols-unlimited-one", "-1", "-w", "0")
	env("cols-env-columns", []string{"COLUMNS=40"}, "-C")
	env("cols-env-columns-across", []string{"COLUMNS=40"}, "-x")
	env("cols-env-columns-beaten", []string{"COLUMNS=40"}, "-C", "-w", "80")
	env("cols-env-columns-bogus", []string{"COLUMNS=abc"}, "-C")
	env("cols-env-columns-empty", []string{"COLUMNS="}, "-C")
	env("cols-env-columns-zero", []string{"COLUMNS=0"}, "-C")
	add("cols-with-inode", "-iC", "-w", "60")
	add("cols-with-blocks", "-sC", "-w", "60")
	add("cols-with-indicator", "-FC", "-w", "60")
	add("cols-with-all-frills", "-isFC", "-w", "60")
	add("cols-qmark-width", "-qC", "-w", "40")
	add("cols-escape-width", "-bC", "-w", "40")
	for _, f := range []string{"-C", "-x", "-m", "-1", "-l"} {
		add("cols-empty"+f, f, "empty-dir")
		add("cols-single"+f, f, "one-dir")
	}
	for _, word := range []string{"verbose", "long", "commas", "horizontal", "across", "vertical", "single-column"} {
		add("format-"+word, "--format="+word, "-w", "60")
	}
	add("format-1-then-l", "-1", "-l")
	add("format-l-then-1", "-l", "-1")
	add("format-C-then-l", "-C", "-l")
	add("format-l-then-C", "-l", "-C")
	add("format-m-then-x", "-m", "-x", "-w", "60")

	add("zero-plain", "--zero")
	add("zero-long", "--zero", "-l")
	add("zero-long-before", "-l", "--zero")
	add("zero-columns-after", "--zero", "-C", "-w", "60")
	add("zero-columns-before", "-C", "--zero", "-w", "60")
	add("zero-recursive", "--zero", "-R", "bdir")
	add("zero-multi-dir", "--zero", "adir", "bdir")
	add("zero-cancels-q", "-q", "--zero")
	add("zero-then-q", "--zero", "-q")

	add("ind-classify", "-F")
	add("ind-classify-long", "-lF")
	add("ind-slash", "-p")
	add("ind-slash-long", "-lp")
	add("ind-file-type", "--file-type")
	add("ind-file-type-long", "-l", "--file-type")
	for _, word := range []string{"none", "slash", "file-type", "classify"} {
		add("ind-style-"+word, "--indicator-style="+word)
	}
	for _, when := range []string{"always", "yes", "force", "never", "no", "none", "auto", "tty", "if-tty"} {
		add("ind-classify-when-"+when, "--classify="+when)
	}
	add("ind-classify-short-takes-no-value", "-FC", "-w", "60")
	add("ind-last-wins", "-p", "-F")
	add("ind-style-beats-F", "-F", "--indicator-style=slash")

	add("deref-none", "-l", "link_ok", "link_dir", "link_broken")
	add("deref-all", "-lL", "link_ok", "link_dir", "link_broken")
	add("deref-all-short", "-L")
	add("deref-all-indicator", "-LF")
	add("deref-all-indicator-long", "-lLF")
	add("deref-command-line", "-lH", "link_dir", "link_ok")
	add("deref-command-line-dir", "-l", "--dereference-command-line-symlink-to-dir", "link_dir")
	add("deref-link-to-dir-listed", "link_dir")
	add("deref-link-to-dir-slash", "link_dir/")
	add("deref-link-itself", "-d", "link_dir")
	add("deref-link-itself-long", "-ld", "link_dir")

	add("hide-backups", "-B")
	add("hide-ignore", "-I", "a*")
	add("hide-ignore-twice", "-I", "a*", "-I", "b*")
	add("hide-ignore-bracket", "-I", "[ab]*")
	add("hide-ignore-question", "-I", "?dir")
	add("hide-ignore-escape", "-I", `a\.c`)
	add("hide-hide", "--hide=a*")
	add("hide-hide-cancelled-by-a", "-a", "--hide=a*")
	add("hide-hide-cancelled-by-A", "-A", "--hide=a*")
	add("hide-ignore-not-cancelled", "-a", "-I", "a*")
	add("hide-all-and-almost", "-a", "-A")
	add("hide-almost-and-all", "-A", "-a")

	add("operand-file", "plain")
	add("operand-two-files", "plain", "empty")
	add("operand-dir", "adir")
	add("operand-two-dirs", "adir", "bdir")
	add("operand-dirs-unsorted-typing", "bdir", "adir")
	add("operand-file-and-dir", "plain", "adir")
	add("operand-dir-and-file", "adir", "plain")
	add("operand-long-file-and-dir", "-l", "plain", "adir")
	add("operand-dot", ".")
	add("operand-dot-dot", "adir/..")
	add("operand-trailing-slash", "adir/")
	add("operand-double-slash", "adir//")
	add("operand-dash", "-")
	add("operand-dashdash", "--")
	add("operand-dashdash-then-flag", "--", "-l")
	add("operand-empty", "")
	add("operand-empty-long", "-l", "")
	add("operand-repeated", "plain", "plain")

	add("recursive-bare", "-R")
	add("recursive-dir", "-R", "bdir")
	add("recursive-long", "-lR", "bdir")
	add("recursive-all", "-aR", "bdir")
	add("recursive-two", "-R", "adir", "bdir")
	add("recursive-columns", "-RC", "-w", "60")
	add("recursive-reverse", "-Rr", "bdir")
	add("recursive-indicator", "-RF", "bdir")

	add("dired-long", "-l", "--dired", "adir")
	add("dired-long-inode", "-li", "--dired", "adir")
	add("dired-recursive", "-lR", "--dired", "bdir")
	add("dired-link", "-l", "--dired", "link_ok")
	add("dired-escape", "-lb", "--dired", "sp dir")
	add("dired-no-long", "--dired", "adir")
	add("dired-columns", "--dired", "-C", "-w", "60")
	add("dired-empty", "-l", "--dired", "empty-dir")

	for _, when := range []string{"always", "yes", "force", "never", "no", "none", "auto", "tty", "if-tty"} {
		env("color-when-"+when, []string{}, "--color="+when)
	}
	add("color-no-value", "--color")
	add("color-default-table", "--color=always")
	add("color-default-table-long", "--color=always", "-l")
	add("color-default-table-indicator", "--color=always", "-F")
	add("color-nothing-to-colour", "--color=always", "plain", "empty")
	for _, spec := range []string{
		"", "di=2", "di=", "fi=35", "no=4", "rs=7:di=2", "ec=END:di=2",
		"lc=<:rc=>:di=2", "ln=target:di=2", "or=42", "mi=41", "mh=33",
		"su=35:sg=36", "ex=32", "st=31:ow=32:tw=33",
		"*.txt=31", "*.TXT=31", "*.c=31:*.h=32", "*.gz=31", "*z=31:*.gz=32",
		"*.txt=31:*.txt=32", "di=2:di=3", "ca=30",
	} {
		env("color-spec-"+spec, []string{"LS_COLORS=" + spec}, "--color=always")
	}
	env("color-spec-escapes", []string{`LS_COLORS=di=\e[1m:ln=^[[2m`}, "--color=always")
	env("color-spec-octal", []string{`LS_COLORS=di=\061`}, "--color=always")
	env("color-spec-hex", []string{`LS_COLORS=di=\x31`}, "--color=always")
	env("color-spec-underscore", []string{`LS_COLORS=*sp\_ace=31`}, "--color=always")
	env("color-spec-unrecognized", []string{"LS_COLORS=zz=1:di=2"}, "--color=always")
	env("color-spec-no-equals", []string{"LS_COLORS=di"}, "--color=always")
	env("color-spec-leading-colon", []string{"LS_COLORS=:di=2"}, "--color=always")
	env("color-spec-trailing-colon", []string{"LS_COLORS=di=2:"}, "--color=always")
	env("color-spec-ignored-without-color", []string{"LS_COLORS=zz=1"})
	env("color-target-long", []string{"LS_COLORS=ln=36:di=2"}, "--color=always", "-l", "link_dir")
	env("color-target-missing", []string{"LS_COLORS=ln=36:mi=41"}, "--color=always", "-l", "link_broken")
	env("color-orphan", []string{"LS_COLORS=or=42"}, "--color=always", "-l", "link_broken")
	env("color-as-referent", []string{"LS_COLORS=ln=target:di=2"}, "--color=always", "-l", "link_dir", "link_broken")
	env("color-columns", []string{"LS_COLORS=di=2"}, "--color=always", "-C", "-w", "60")
	env("color-recursive", []string{"LS_COLORS=di=2"}, "--color=always", "-R", "bdir")
	env("color-after-f", []string{"LS_COLORS=di=2"}, "-f", "-t", "--color=always")
	env("color-f-unsorted", []string{"LS_COLORS=di=2"}, "-f", "--color=always")
	env("color-before-f", []string{"LS_COLORS=di=2"}, "--color=always", "-f", "-t")
	add("f-keeps-long", "-f", "-l")
	add("f-keeps-blocks", "-f", "-s")
	add("f-keeps-hyperlink", "-f", "--hyperlink=always")
	add("f-after-long", "-l", "-f")
	add("f-alone", "-f")

	add("hyperlink-always", "--hyperlink=always")
	add("hyperlink-no-value", "--hyperlink")
	add("hyperlink-never", "--hyperlink=never")
	add("hyperlink-auto", "--hyperlink=auto")
	add("hyperlink-long", "--hyperlink=always", "-l")
	add("hyperlink-links", "--hyperlink=always", "-l", "link_ok", "link_dir", "link_broken")
	add("hyperlink-quoted", "--hyperlink=always", "sp ace", "dollar$x", "utf8\303\251")
	add("hyperlink-dir", "--hyperlink=always", "adir")

	add("f", "-f")
	add("f-one-per-line", "-f", "-1")
	add("f-long", "-f", "-l")
	add("f-unsorted-all", "-a", "-U")
	add("f-then-sort", "-f", "-t")
	add("f-then-almost-all", "-f", "-A")
	add("f-unsorted-almost-all", "-A", "-U")
	add("f-then-sort-size", "-f", "-S")
	add("all-ignore-every-dotfile", "-a", "-I", ".*")
	add("all-ignore-dot", "-a", "-I", ".")
	add("all-ignore-backups", "-a", "-B")

	tty := func(name string, args ...string) {
		cases = append(cases, invocation{name: name, args: args, dir: dir, ttyOut: true})
	}
	ttyEnv := func(name string, envs []string, args ...string) {
		cases = append(cases, invocation{name: name, args: args, dir: dir, env: envs, ttyOut: true})
	}
	tty("tty-default")
	tty("tty-one-per-line", "-1")
	tty("tty-long", "-l")
	tty("tty-across", "-x")
	tty("tty-commas", "-m")
	tty("tty-width-beats-the-terminal", "-w", "40")
	ttyEnv("tty-columns-env-against-the-terminal", []string{"COLUMNS=40"})
	ttyEnv("tty-columns-env-zero", []string{"COLUMNS=0"})
	ttyEnv("tty-columns-env-bogus", []string{"COLUMNS=abc"})
	ttyEnv("tty-columns-env-empty", []string{"COLUMNS="})
	tty("tty-color-auto", "--color=auto")
	tty("tty-color-never", "--color=never")
	tty("tty-hyperlink-auto", "--hyperlink=auto")
	tty("tty-quoting-default", "-a")
	tty("tty-quoting-literal", "-a", "--quoting-style=literal")
	tty("tty-quoting-long", "-la")
	tty("tty-quoting-escape-flag", "-ab")
	tty("tty-one-entry", "plain")
	tty("tty-empty-dir", "empty-dir")

	add("err-missing", "nosuchfile")
	add("err-missing-long", "-l", "nosuchfile")
	add("err-missing-with-good", "nosuchfile", "plain")
	add("err-missing-with-dir", "nosuchfile", "adir")
	add("err-two-missing", "nosuchfile", "alsonot")
	add("err-missing-under-dir", "adir/nosuch")
	add("err-deref-dangling", "-lL", "link_broken")
	add("err-deref-dangling-under-dir", "-lL", ".")
	add("err-bad-option", "-z")
	add("err-bad-long-option", "--badopt")
	add("err-bad-long-option-with-value", "--badopt=1")
	add("err-ambiguous", "--=x")
	add("err-ambiguous-prefix", "--d")
	add("err-ambiguous-si", "--s")
	add("err-width-not-a-number", "-w", "abc")
	add("err-width-negative", "-w", "-1")
	add("err-width-empty", "--width=")
	add("err-tabsize-not-a-number", "-T", "abc")
	add("err-tabsize-empty", "--tabsize=")
	add("err-block-size-suffix", "--block-size=zz")
	add("err-block-size-huge", "--block-size=99999999999999999999999")
	add("err-block-size-empty", "--block-size=")
	add("err-width-requires-argument", "-w")
	add("err-ignore-requires-argument", "-I")
	add("err-hide-requires-argument", "--hide")
	add("err-sort-requires-argument", "--sort")
	add("err-sort-bogus", "--sort=bogus")
	add("sort-name", "--sort=name", "-U")
	add("sort-name-abbrev", "--sort=na", "-U")
	add("sort-n-is-ambiguous", "--sort=n")
	add("sort-name-beats-t", "-t", "--sort=name")
	add("err-sort-ambiguous", "--sort=t")
	add("err-format-bogus", "--format=bogus")
	add("err-format-ambiguous", "--format=ver")
	add("err-quoting-style-bogus", "--quoting-style=bogus")
	add("err-quoting-style-ambiguous", "--quoting-style=shell-e")
	add("err-indicator-style-bogus", "--indicator-style=bogus")
	add("err-time-bogus", "--time=bogus")
	add("err-time-ambiguous", "--time=c")
	add("err-color-bogus", "--color=bogus")
	add("err-color-ambiguous", "--color=a")
	add("err-hyperlink-bogus", "--hyperlink=bogus")
	add("err-classify-bogus", "--classify=bogus")
	add("err-time-style-bogus", "--time-style=bogus", "-l")
	add("err-time-style-three-lines", "--time-style=+a\n+b\n+c", "-l")
	add("err-dired-and-zero", "--dired", "--zero", "-l")
	add("err-zero-and-dired", "--zero", "--dired", "-l")
	add("err-no-option-after-dashdash", "--", "--all")

	versions := t.TempDir()
	for _, name := range []string{
		"a", "a0", "a00", "a01", "a1", "a9", "a10", "a999999999999999999999999999999",
		"a.tar", "a.tar.gz", "a1.tar.gz", "a01.tar.gz", "a1.0.tar.gz", "a1.0~rc1.tar.gz",
		"a.", "a..", "a.a.1", "a.a.1.tar", "a.~", "a.~x", "a.~x.0", "a.a-b", "a.a_b",
		".a", ".a0", ".a.tar.gz", "..a", "...", ".0", "0", "00", "~", "~~",
	} {
		if err := os.WriteFile(filepath.Join(versions, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"a2", "a2.tar.gz", ".dir1"} {
		if err := os.Mkdir(filepath.Join(versions, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for i, args := range [][]string{
		{"-v"}, {"-vr"}, {"-av"}, {"-avr"}, {"-lv"}, {"-lv", "--group-directories-first"},
		{"-avr", "--group-directories-first"}, {"-vC", "-w", "80"}, {"-vx", "-w", "39"},
		{"-vm", "-w", "80"}, {"-v", "--zero"}, {"-v", "a.tar.gz", "a1.tar.gz", "a01.tar.gz", "a"},
	} {
		cases = append(cases, invocation{name: "version-prefix-" + strconv.Itoa(i), args: args, dir: versions})
	}

	if os.Geteuid() != 0 {
		namesOnly := t.TempDir()
		if err := os.WriteFile(filepath.Join(namesOnly, "file"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("file", filepath.Join(namesOnly, "link")); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(namesOnly, 0o400); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(namesOnly, 0o700) })
		for _, flags := range [][]string{
			{"-i"}, {"-iU"}, {"-ai"}, {"-iL"}, {"-li"},
			{"-iC", "-w", "60"}, {"-ix", "-w", "60"},
			{"-iC", "-T", "0", "-w", "60"}, {"-iC", "-T", "4", "-w", "60"},
			{"-sC", "-w", "60"}, {"-siC", "-w", "60"},
			{"-im", "-w", "60"}, {"-smi", "-w", "60"}, {"-fi"},
		} {
			cases = append(cases, invocation{name: "inode-no-search-" + strings.Join(flags, ""), args: append(flags, namesOnly), dir: dir})
		}
	}

	// The inodes of these directories have different widths.
	if _, err := os.Stat("/usr/lib/os-release"); err == nil {
		mixed := []string{"/usr", "/usr/lib"}
		for _, flags := range [][]string{
			{"-fi"}, {"-Ui"}, {"-Ui", "-Q"}, {"-Uid"}, {"-Uis"}, {"-UiC", "-w", "60"},
			{"-im", "-w", "60"}, {"-ism", "-w", "60"}, {"-im", "-w", "0"},
		} {
			cases = append(cases, invocation{name: "inode-widths-" + strings.Join(flags, ""), args: append(flags, mixed...), dir: dir})
		}
	}

	cases = append(cases,
		invocation{name: "write-error-full", args: []string{"-l"}, dir: dir, stdout: stdoutFull},
		invocation{name: "write-error-closed", args: []string{"-l"}, dir: dir, stdout: stdoutClosed},
		invocation{name: "write-error-full-plain", args: []string{}, dir: dir, stdout: stdoutFull},
		invocation{name: "write-error-closed-usage", args: []string{"-z"}, dir: dir, stdout: stdoutClosed},
		invocation{name: "write-error-full-columns", args: []string{"-C", "-w", "60"}, dir: dir, stdout: stdoutFull},
	)
	return cases
}

func TestLs(t *testing.T) {
	requireParity(t, "ls", lsCases(t))
}

func TestDir(t *testing.T) {
	requireParity(t, "dir", dirCases(t))
}

func TestVdir(t *testing.T) {
	requireParity(t, "vdir", vdirCases(t))
}

func TestLsHelp(t *testing.T) {
	requireHelp(t, "ls", []string{"--help"}, 0)
	requireHelp(t, "ls", []string{"--hel"}, 0)
	requireHelp(t, "ls", []string{"plain", "--help"}, 0)
	requireHelp(t, "dir", []string{"--help"}, 0)
	requireHelp(t, "vdir", []string{"--help"}, 0)
}

func TestLsVersion(t *testing.T) {
	requireVersion(t, "ls", []string{"--version"}, 0)
	requireVersion(t, "ls", []string{"--vers"}, 0)
	requireVersion(t, "ls", []string{"-l", "--version"}, 0)
	requireVersion(t, "dir", []string{"--version"}, 0)
	requireVersion(t, "vdir", []string{"--version"}, 0)
}
