package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// Each program function calls a checked reader of std/binary. The reader has a
// guard, and then calls a direct reader that the compiler puts inline.
const guardedReaderSrc = `import "std/binary";
@noinline function be16(b: [u8], n: i32): u16 { match binary.read_u16_be(b, n) { Ok(v) => v, Err(_) => 7 } }
@noinline function be32(b: [u8], n: i32): u32 { match binary.read_u32_be(b, n) { Ok(v) => v, Err(_) => 7 } }
@noinline function be64(b: [u8], n: i32): u64 { match binary.read_u64_be(b, n) { Ok(v) => v, Err(_) => 7 } }
@noinline function le16(b: [u8], n: i32): u16 { match binary.read_u16_le(b, n) { Ok(v) => v, Err(_) => 7 } }
@noinline function le32(b: [u8], n: i32): u32 { match binary.read_u32_le(b, n) { Ok(v) => v, Err(_) => 7 } }
@noinline function le64(b: [u8], n: i32): u64 { match binary.read_u64_le(b, n) { Ok(v) => v, Err(_) => 7 } }
@noinline function sum_be16(b: [u8], n: i32): u16 { match binary.read_u16_be(b, n + 1) { Ok(v) => v, Err(_) => 7 } }
@noinline function sum_be32(b: [u8], n: i32): u32 { match binary.read_u32_be(b, n + 1) { Ok(v) => v, Err(_) => 7 } }
@noinline function sum_be64(b: [u8], n: i32): u64 { match binary.read_u64_be(b, n + 1) { Ok(v) => v, Err(_) => 7 } }
@noinline function sum_le16(b: [u8], n: i32): u16 { match binary.read_u16_le(b, n + 1) { Ok(v) => v, Err(_) => 7 } }
@noinline function sum_le32(b: [u8], n: i32): u32 { match binary.read_u32_le(b, n + 1) { Ok(v) => v, Err(_) => 7 } }
@noinline function sum_le64(b: [u8], n: i32): u64 { match binary.read_u64_le(b, n + 1) { Ok(v) => v, Err(_) => 7 } }
@noinline function direct(b: [u8], n: i32): u32 { binary.u32_be_at(b, n) }
@noinline function short(b: [u8], n: i32): u32 {
  if n + 1 < 0 || b.len() < 4 || n + 1 > b.len() - 4 { return 7; }
  binary.u32_be_at(b, n + 2)
}
function main(): i32 {
  let b: u8[] = [1, 2, 3, 4, 5, 6, 7, 8, 9];
  let n = args().len() - 2;
  print(f"{be16(b, n)} {be32(b, n)} {be64(b, n)} {le16(b, n)} {le32(b, n)} {le64(b, n)} {direct(b, n + 2)} {short(b, n + 2)}");
  print(f"{sum_be16(b, n)} {sum_be32(b, n)} {sum_be64(b, n)} {sum_le16(b, n)} {sum_le32(b, n)} {sum_le64(b, n)}");
  0
}
`

// The guard of a checked reader removes the bounds check of the word load that
// comes from the inlined direct reader, also when the index is a sum (#22031).
func TestSelfHostGuardRemovesTheCheckOfAnInlinedReader(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(guardedReaderSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux} {
		t.Run(target, func(t *testing.T) {
			asm := e2eharness.EmitAsmWithSelfHost(t, e2eharness.SelfHostCLI(t), target, src)
			for _, name := range []string{
				"be16", "be32", "be64", "le16", "le32", "le64",
				"sum_be16", "sum_be32", "sum_be64", "sum_le16", "sum_le32", "sum_le64",
			} {
				body := fmaSection(t, asm, "__fn_"+name+":", ".cfi_endproc")
				if strings.Contains(body, "__fern_oob_abort") || strings.Contains(body, "_be_at") || strings.Contains(body, "_le_at") {
					t.Errorf("%s has a bounds check or a call of the direct reader:\n%s", name, body)
				}
			}
			// The check stays with no guard, and with a guard that is one byte short.
			for _, name := range []string{"direct", "short"} {
				if body := fmaSection(t, asm, "__fn_"+name+":", ".cfi_endproc"); !strings.Contains(body, "__fern_oob_abort") {
					t.Errorf("%s has no bounds check:\n%s", name, body)
				}
			}
		})
	}
}
