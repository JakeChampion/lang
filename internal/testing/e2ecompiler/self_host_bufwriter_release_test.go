package e2ecompiler

import "testing"

const bufWriterReleaseSrc = `import "std/filesystem";
import "std/io" as stdio;
import "std/io_buffered" as io;

function more(b: io.BufWriter, s: string): Result[io.BufWriter, IoError] { return b.write_string(s); }

function run(): Result[i32, IoError] {
    let kept: io.BufWriter = io.buf_writer_new(stdio.stdout(), 8);
    kept = kept.write_string("one two three\n")?;
    kept = kept.write_string("four\n")?;
    kept = kept.flush()?;

    let b: io.BufWriter = io.buf_writer_new(stdio.stdout(), 64);
    let c: io.BufWriter = b;
    b = b.write_string("two\n")?;
    if (c.buffered() != 4) { return Ok(1); }
    c = more(c, "kept\n")?;
    if (c.buffered() != 9) { return Ok(2); }
    c = c.flush()?;
    if (c.buffered() != 0) { return Ok(3); }

    let path: string = "/tmp/fern_bufwriter_release_test.txt";
    match (filesystem.writer(path)) {
        Ok(w) => {
            let f: io.BufWriter = io.buf_writer_new(w, 4);
            f = f.write_string("abcdef")?;
            f = f.write_string("gh")?;
            match (f.close()) {
                Err(_) => { return Ok(4); },
                Ok(_) => {}
            }
        },
        Err(_) => { return Ok(5); }
    }
    match (filesystem.read(path)) {
        Ok(s) => {
            let _ = filesystem.remove(path);
            if (s != "abcdefgh") { return Ok(6); }
        },
        Err(_) => { return Ok(7); }
    }
    return Ok(42);
}

function main(): i32 {
  match (run()) {
    Ok(code) => { return code; },
    Err(_) => { return 99; }
  }
}`

func TestSelfHostBufWriterReleasesItsBuffer(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, bufWriterReleaseSrc, target, "FERN_LEAKCHECK=1")
			if code != 42 {
				t.Fatalf("exited %d, want 42 (1..3: the copies stopped sharing a buffer; 4..7: close lost bytes)\n%s", code, stderr)
			}
			allocs, frees, live := parseLeakcheck(t, target, stderr)
			if allocs != frees || live != 0 {
				t.Errorf("allocs=%d frees=%d live_bytes=%d: a writer's buffer outlived every copy of it", allocs, frees, live)
			}
		})
	}
}

func TestSelfHostBufWriterReleaseSanitized(t *testing.T) {
	cli := buildSelfHostCLI(t)
	stderr, code := cli.exitOf(t, bufWriterReleaseSrc, "x86-64-linux", "FERN_SANITIZE=1")
	if code != 42 {
		t.Fatalf("exited %d under FERN_SANITIZE=1, want 42\n%s", code, stderr)
	}
}
