package e2ecompiler

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const selfHostClassifyDriver = `
function print_kind(kind: ImportKind): () {
    write(if kind == ReallocImport { "realloc" } else if kind == MemoryImport { "memory" } else { "other" });
}
function main(): i32 {
    let tbody: i32[] = wit_section_body(hex_to_bytes(proxy_world_payload()), 7);
    print_kind(wit_classify(tbody, "wasi:http/outgoing-handler@0.2.0", "handle"));
    write("\n");
    print_kind(wit_classify(tbody, "wasi:http/types@0.2.0", "[method]future-incoming-response.get"));
    write("\n");
    print_kind(wit_classify(tbody, "wasi:http/types@0.2.0", "[method]outgoing-request.set-method"));
    write("\n");
    return 0;
}
`

func TestSelfHostClassifyUsedTypeFromAnotherInterface(t *testing.T) {
	wasmtime, err := exec.LookPath("wasmtime")
	if err != nil {
		t.Skip("wasmtime not on PATH")
	}
	dir := t.TempDir()
	driverWat := witCompileToWat(t, dir, "classify", selfHostClassifyDriver)
	out, err := exec.Command(wasmtime, "run", "--dir", dir, driverWat).CombinedOutput()
	if err != nil {
		t.Fatalf("run driver: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != "realloc\nrealloc\nmemory" {
		t.Fatalf("kinds = %q; want handle realloc, get realloc, set-method memory (driver %s)", got, filepath.Base(driverWat))
	}
}
