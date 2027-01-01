package e2eharness

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

const BytePipelineProgram = `import "std/io";
import "std/builder";
function main(): i32 {
  let r = io.stdin();
  let h = builder.new(8);
  while (true) {
    match (r.read_chunk_bytes(127)) {
      Err(_) => { return 1; },
      Ok(chunk) => {
        if (chunk.len() == 0) { break; }
        h.push_bytes_range(chunk, 0, chunk.len());
      }
    }
  }
  let result = h.take_bytes();
  let w = io.stdout();
  match (w.write_bytes(result)) {
    Err(_) => { return 2; },
    Ok(_) => {},
  }
  return 0;
}
`

func CheckBytePipeline(t *testing.T, cmd *exec.Cmd, input []byte) string {
	t.Helper()
	cmd.Stdin = bytes.NewReader(input)
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	if err := cmd.Run(); err != nil {
		t.Fatalf("byte pipeline: %v\n%s", err, diagnostic.String())
	}
	if !bytes.Equal(out.Bytes(), input) {
		t.Fatalf("byte pipeline changed data: got %d bytes, want %d", out.Len(), len(input))
	}
	if strings.Contains(diagnostic.String(), "fern-sanitizer:") {
		t.Fatal(diagnostic.String())
	}
	return diagnostic.String()
}
