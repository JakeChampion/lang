package e2e

import (
	"fmt"
	"testing"
)

func fsHelperBundleSrc(rounds int) string {
	return fmt.Sprintf(`import "std/filemode";
import "std/filesystem";
function step(): i32 {
  match (filesystem.make_directories("/tmp/fern_fs_scratch_gate/d/sub")) { Ok(_) => {}, Err(_) => { return 10; } }
  match (filesystem.write("/tmp/fern_fs_scratch_gate/d/sub/f.txt", "hello")) { Ok(_) => {}, Err(_) => { return 11; } }
  match (filesystem.read("/tmp/fern_fs_scratch_gate/d/sub/f.txt")) { Ok(s) => { if (s.len() != 5) { return 12; } }, Err(_) => { return 13; } }
  match (filemode.check_access("/tmp/fern_fs_scratch_gate/d/sub/f.txt", 4)) { Ok(_) => {}, Err(_) => { return 14; } }
  match (filesystem.symlink("/tmp/fern_fs_scratch_gate/d/sub/f.txt", "/tmp/fern_fs_scratch_gate/d/lnk")) { Ok(_) => {}, Err(_) => { return 17; } }
  match (filesystem.link_target("/tmp/fern_fs_scratch_gate/d/lnk")) { Ok(t) => { if (t.len() == 0) { return 20; } }, Err(_) => { return 21; } }
  match (filesystem.hard_link("/tmp/fern_fs_scratch_gate/d/sub/f.txt", "/tmp/fern_fs_scratch_gate/d/hard")) { Ok(_) => {}, Err(_) => { return 22; } }
  match (filesystem.entries("/tmp/fern_fs_scratch_gate/d")) { Ok(names) => { if (names.len() != 3) { return 23; } }, Err(_) => { return 24; } }
  match (filesystem.remove("/tmp/fern_fs_scratch_gate/d/lnk")) { Ok(_) => {}, Err(_) => { return 25; } }
  match (filesystem.remove("/tmp/fern_fs_scratch_gate/d/hard")) { Ok(_) => {}, Err(_) => { return 26; } }
  match (filesystem.remove_tree("/tmp/fern_fs_scratch_gate/d")) { Ok(_) => {}, Err(_) => { return 27; } }
  match (filesystem.make_directory("/tmp/fern_fs_scratch_gate/d", 493)) { Ok(_) => {}, Err(_) => { return 28; } }
  match (filesystem.remove_directory("/tmp/fern_fs_scratch_gate/d")) { Ok(_) => {}, Err(_) => { return 29; } }
  return 0;
}
function main(): i32 {
  let i: i32 = 0;
  while (i < %d) {
    let r: i32 = step();
    if (r != 0) { return r; }
    i = i + 1;
  }
  match (filesystem.remove_tree("/tmp/fern_fs_scratch_gate")) { Ok(_) => {}, Err(_) => { return 8; } }
  return 0;
}`, rounds)
}

func checkFsHelperBundleCensus(t *testing.T, target string, rounds int, stderr string, exit int) {
	t.Helper()
	if exit != 0 {
		t.Fatalf("%s %d rounds: exit %d, want 0; stderr: %s", target, rounds, exit, stderr)
	}
	a, f, live := parseLeakCheckLine(t, stderr)
	t.Logf("%s %d rounds: allocs=%d frees=%d live_bytes=%d", target, rounds, a, f, live)
	if a != f || live != 0 {
		t.Errorf("%s %d rounds: allocs=%d frees=%d live_bytes=%d, want a balanced census: "+
			"an fs helper strands its path copy or a working buffer", target, rounds, a, f, live)
	}
}

func TestX86_64FsHelpersFreeTheirScratch(t *testing.T) {
	for _, rounds := range []int{20, 40} {
		_, stderr, exit := runLeakCheckX86_64(t, fsHelperBundleSrc(rounds))
		checkFsHelperBundleCensus(t, "x86-64", rounds, stderr, exit)
	}
}

func TestArm64FsHelpersFreeTheirScratch(t *testing.T) {
	for _, rounds := range []int{20, 40} {
		_, stderr, exit := runLeakCheckArm64(t, fsHelperBundleSrc(rounds))
		checkFsHelperBundleCensus(t, "arm64", rounds, stderr, exit)
	}
}
