package e2ecompiler

import (
	"strconv"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// `first` is word 0 of the result of blob, and its slices are frame views, so
// main decodes its data and length. `end` and `last` are word 1 of that result.
const pairResultViewProgram = `
@noinline function blob(bytes: [u8], at: i32): (u8[], i32) {
  let size = bytes[at] as i32;
  let copied: u8[] = [];
  for i in 0..size {
    copied = copied.append(bytes[at + 1 + i]);
  }
  return (copied, at + 1 + size);
}
@noinline function total(bytes: [u8]): i32 {
  let sum = 0;
  for i in 0..bytes.len() {
    sum += bytes[i] as i32;
  }
  return sum;
}
function main(): i32 {
  let data: u8[] = [3u8, 10u8, 20u8, 30u8, 2u8, 5u8, 6u8];
  let (first, end) = blob(data, 0);
  print(total(first[1:3]).to_string());
  print(end.to_string());
  let (second, last) = blob(data, end);
  print(total(second[0:2]).to_string());
  print(last.to_string());
  return 0;
}
`

// The decode of a view must not run between a call and the read of word 1 of
// its result. Each mask leaves the allocator one integer register, so in one
// build that register is the register of word 1.
func TestSelfHostPairResultViewDecode(t *testing.T) {
	const want = "50\n4\n11\n7\n"
	registers := map[string]int{e2eharness.TargetX86_64Linux: 14, e2eharness.TargetArm64Linux: 23}
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux} {
		t.Run(target, func(t *testing.T) {
			all := int64(1)<<registers[target] - 1
			masks := []int64{0, all}
			for bit := 0; bit < registers[target]; bit++ {
				masks = append(masks, all&^(int64(1)<<bit))
			}
			for _, mask := range masks {
				deny := "FERN_DEBUG_SSA_DENY=" + strconv.FormatInt(mask, 10)
				bin := e2eharness.CompileSelfHostSource(t, target, pairResultViewProgram, []string{deny})
				out, err := runScaleTarget(t, target, bin).CombinedOutput()
				if err != nil {
					t.Errorf("%s: %v\n%s", deny, err, out)
				} else if string(out) != want {
					t.Errorf("%s: got %q, want %q", deny, out, want)
				}
			}
		})
	}
}
