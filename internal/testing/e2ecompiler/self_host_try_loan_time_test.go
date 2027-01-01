package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A loop that gives the payload of `?` back to the function that made it must
// not add a loan for each pair of fields of the record. With a source path
// that grows on each pass, the check of this program takes minutes.
func TestSelfHostTryPayloadLoansStayBounded(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	const fields = 16
	var decls, inits strings.Builder
	for i := range fields {
		fmt.Fprintf(&decls, ", f%d: i32[]", i)
		fmt.Fprintf(&inits, ", f%d: []", i)
	}
	src := "import \"std/filesystem\";\nstruct State { out: Writer, call: (i32) => i32" + decls.String() + " }\n" + `
function step(s: State): Result[State, IoError] {
  s.out.write("x")?;
  return Ok(State { ...s, f0: s.f0.append(1) });
}

function fill(s: State, n: i32): Result[State, IoError] {
  let cur = s;
  while (cur.f0.len() < n) {
    cur = step(cur)?;
  }
  return Ok(cur);
}

function refill(s: State): Result[State, IoError] {
  let cur = s;
  while (cur.f0.len() < 8) {
    cur = fill(cur, 4)?;
  }
  return Ok(cur);
}

function run(path: string): Result[i32, IoError] {
  let w: Writer = filesystem.writer(path)?;
  let s = State { out: w, call: (x: i32): i32 => x + 1` + inits.String() + ` };
  let done = refill(s)?;
  return Ok(done.f0.len());
}

function main(): i32 {
  return 0;
}
`
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	took := compilerTime(t, cli, "-check", path, stdlib)
	t.Logf("check of a record of %d fields: %v", fields, took)
	if took > 10*time.Second {
		t.Errorf("the check takes %v: the loans of the `?` payload grow with each pass of the loop", took)
	}
}

// The HTTP/3 client of TestSelfHostServeAllocsPerRequestH3Mux reads fields of
// records that tuple binders and `?` payloads give. A loan has no known place
// in such a value, so each field read extends its source path. A path that
// the lender's type does not have must widen the loan and not grow, or the
// check of this program takes minutes.
func TestSelfHostH3ClientLoansStayBounded(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(e2eharness.ServeAllocsH3MuxClientSource), 0o644); err != nil {
		t.Fatal(err)
	}
	took := compilerTime(t, cli, "-check", path, stdlib)
	t.Logf("check of the HTTP/3 client: %v", took)
	if took > 25*time.Second {
		t.Errorf("the check takes %v: the source paths of the loans grow past the lender's type", took)
	}
}
