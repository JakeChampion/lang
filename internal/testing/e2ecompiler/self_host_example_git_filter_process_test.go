package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gitFilterProcess is a long-running filter of git. Its arguments are a log
// file and a list of faults. It writes each handshake and each request to
// the log. A clean request gives the data in upper case, and a smudge
// request gives it as it is.
const gitFilterProcess = `#!/usr/bin/perl
use strict;
use warnings;
binmode STDIN;
binmode STDOUT;
$| = 1;
my ($logfile, $faults) = @ARGV;
my %f;
for (split /,/, $faults // '') { my ($k, $v) = split /=/, $_, 2; $f{$k} = $v // 1; }
open(my $log, '>>', $logfile) or die;
$log->autoflush(1);
sub rd { my $n = shift; my $b = ''; while (length($b) < $n) { my $r = sysread(STDIN, $b, $n - length($b), length($b)); return undef if !$r; } return $b; }
sub pkt { my $h = rd(4); return undef unless defined $h; my $l = hex($h); return '' if $l == 0; return rd($l - 4); }
sub out { my $d = shift; printf STDOUT "%04x%s", length($d) + 4, $d; }
sub flush { print STDOUT "0000"; }
sub idle { 1 while defined rd(1); exit 0; }
print $log "start\n";
my @hello; while (my $l = pkt()) { push @hello, $l; }
print $log "hello " . join('', @hello) =~ s/\n/ /gr . "\n";
out(($f{greeting} // "git-filter-server") . "\n");
out(($f{version} // "version=2") . "\n");
flush();
if ($f{badlen}) { print STDOUT "zz\x00z"; idle(); }
my @caps; while (my $l = pkt()) { push @caps, $l; }
print $log "caps " . join('', @caps) =~ s/\n/ /gr . "\n";
# One write, so that git, which stops at capability=foo, cannot close the
# pipe between two writes and stop the filter with SIGPIPE.
$| = 0;
out("capability=foo\n") if $f{unknowncap};
out("no capability\n");
for my $c (split /\+/, ($f{caps} // 'clean+smudge')) { out("capability=$c\n"); }
flush();
$| = 1;
while (1) {
  my %h;
  while (1) { my $l = pkt(); if (!defined $l) { print $log "eof\n"; exit 0; } last if $l eq ''; chomp $l; my ($k, $v) = split /=/, $l, 2; $h{$k} = $v; }
  my $data = '';
  while (1) { my $l = pkt(); last if !defined $l || $l eq ''; $data .= $l; }
  my $path = $h{pathname};
  print $log "$h{command} $path" . (defined $h{blob} ? " blob=$h{blob}" : "") . " " . length($data) . "\n";
  if (defined $f{die} && $f{die} eq $path) { exit 3; }
  if (defined $f{error} && $f{error} eq $path) { out("status=error\n"); flush(); next; }
  if (defined $f{abort} && $f{abort} eq $path) { out("status=abort\n"); flush(); next; }
  if (defined $f{late} && $f{late} eq $path) { out("status=success\n"); flush(); out("partial"); flush(); out("status=error\n"); flush(); next; }
  if (defined $f{short} && $f{short} eq $path) { out("status=success\n"); flush(); out("part"); exit 0; }
  my $res = $h{command} eq 'clean' ? uc($data) : $data;
  out("status=success\n"); flush();
  for (my $i = 0; $i < length($res); $i += 65516) { out(substr($res, $i, 65516)); }
  flush(); flush();
}
`

// TestSelfHostExampleGitFilterProcess compares the long-running filter
// processes of git with the port: the handshake, the requests of
// `--remerge-diff` with `merge.renormalize`, of `hash-object` and of
// `cat-file`, a filter that refuses a file or stops, and the errors of the
// protocol. The log of the requests to the filter must be the same for git
// and for the port, so the port starts one process for each command, sends
// the same requests in the same order, and waits for the process at its end.
func TestSelfHostExampleGitFilterProcess(t *testing.T) {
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
			g.write("big.txt", strings.Repeat("a line of a file that is larger than one packet\n", 3000))
			g.commit("base")
			g.git("tag", "base")
			g.scenario("mixed", "base", func() {
				g.write("case.txt", "left\nb\nc\n")
				g.write("md.txt", "X\nY\n")
				g.write("big.txt", "first\n"+strings.Repeat("a line of a file that is larger than one packet\n", 3000))
			}, func() {
				g.write("case.txt", "A\nb\nright\n")
				g.git("rm", "-q", "md.txt")
				g.write("big.txt", strings.Repeat("a line of a file that is larger than one packet\n", 3000)+"last\n")
			}, nil)
			g.write(".git/filter.pl", gitFilterProcess)
			g.mode(".git/filter.pl", 0o755)
			g.write(".git/filter-direct", "#!/bin/sh\nexec perl .git/filter.pl .git/filter.log greeting=hello\n")
			g.mode(".git/filter-direct", 0o755)
			g.git("config", "merge.renormalize", "true")
			logPath := filepath.Join(dir, ".git", "filter.log")
			compare := func(stdin string, args ...string) {
				t.Helper()
				var logs [2]string
				var outs [2][3]string
				for i, tool := range []gitTool{oracle, port} {
					os.Remove(logPath)
					stdout, stderr, code := tool.run(t, dir, stdin, args...)
					data, _ := os.ReadFile(logPath)
					logs[i] = string(data)
					outs[i] = [3]string{stdout, stderr, fmt.Sprint(code)}
				}
				if outs[0] != outs[1] || logs[0] != logs[1] {
					t.Errorf("git %q:\ngit: %q\nlog: %q\nport: %q\nlog: %q", args, outs[0], logs[0], outs[1], logs[1])
				}
			}
			// The shell runs perl as its child, so SIGTERM stops only the
			// shell. A command with faults runs perl in place of the shell,
			// so that a filter that git stops writes no more to the log.
			process := func(faults, attrs string) {
				command := "perl .git/filter.pl .git/filter.log"
				if faults != "" {
					g.write(".git/filter", "#!/bin/sh\nexec perl .git/filter.pl .git/filter.log '"+faults+"'\n")
					g.mode(".git/filter", 0o755)
					command = ".git/filter"
				}
				g.git("config", "filter.p.process", command)
				g.write(".git/info/attributes", attrs)
			}
			process("", "*.txt filter=p\n")
			compare("", "log", "--remerge-diff", "-p", "-1", "mixed-1")
			compare("", "log", "--remerge-diff", "--stat", "--all")
			for _, attrs := range []string{"*.txt filter=p text eol=crlf\n", "*.txt filter=p text\nbig.txt -filter\n", "*.txt filter=p working-tree-encoding=latin1\n"} {
				g.write(".git/info/attributes", attrs)
				compare("", "log", "--remerge-diff", "-p", "-1", "mixed-1")
			}
			// The faults of a filter: a capability that it does not have, a
			// file that it refuses or that stops it, and a handshake or a
			// packet that git does not take.
			faults := []string{"caps=clean", "caps=smudge", "caps=", "caps=clean+delay", "error=case.txt", "abort=case.txt", "abort=md.txt",
				"die=case.txt", "die=big.txt", "late=case.txt", "short=md.txt", "greeting=hello", "version=version=3", "version=version=x",
				"version=version=+2", "version= 2", "version=version=2x", "badlen", "unknowncap"}
			for _, fault := range faults {
				process(fault, "*.txt filter=p\n")
				compare("", "log", "--remerge-diff", "-p", "-1", "mixed-1")
			}
			// A required filter stops at a request that it cannot do.
			g.git("config", "filter.p.required", "true")
			for _, fault := range []string{"caps=clean", "caps=smudge", "error=md.txt"} {
				process(fault, "*.txt filter=p\n")
				compare("", "log", "--remerge-diff", "-p", "-1", "mixed-1")
				compare("", "hash-object", "case.txt")
				compare("", "cat-file", "--filters", "HEAD:case.txt")
			}
			g.git("config", "--unset", "filter.p.required")
			// The clean requests of hash-object and the smudge requests of
			// cat-file, which give the name of the blob.
			process("", "*.txt filter=p\n")
			compare("", "hash-object", "case.txt", "big.txt")
			compare("case.txt\nbig.txt\nmd.txt\n", "hash-object", "--stdin-paths")
			compare("", "hash-object", "-w", "--path=case.txt", "--stdin")
			compare("", "cat-file", "--filters", "HEAD:case.txt")
			compare("", "cat-file", "--filters", "mixed-1:big.txt")
			compare("HEAD:case.txt\nHEAD:big.txt\n", "cat-file", "--batch", "--filters")
			g.git("config", "diff.up.textconv", "tr a-z A-Z <")
			g.write(".git/info/attributes", "*.txt filter=p diff=up\n")
			compare("", "cat-file", "--textconv", "HEAD:case.txt")
			// A command with no character special to the shell runs with no
			// shell. A command that is not there is no filter.
			for _, command := range []string{".git/filter-direct", "no-such-filter-process", ".git/no-such-filter-process", ""} {
				g.git("config", "filter.p.process", command)
				g.write(".git/info/attributes", "*.txt filter=p\n")
				compare("", "log", "--remerge-diff", "-p", "-1", "mixed-1")
				compare("", "hash-object", "case.txt")
			}
		})
	}
}
