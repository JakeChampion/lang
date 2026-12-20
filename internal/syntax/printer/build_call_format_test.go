package printer

import "testing"

func TestFormatKeepsABuildCall(t *testing.T) {
	const source = `import "core/map";

function main(): i32 {
  let xs: i32[] = Array.build((b: ArrayBuilder[i32]): void => {
    b.append(7);
    // The second element.
    b.append(8);
    if (true) {
      b.swap(0, 1);
    } else {
      b.append(9);
    }
    for i in 0..2 {
      b.append(i);
    }
    match (1) {
      1 => {
        b.append(1);
      },
      _ => {}
    }
  });
  let m: Map[string, i32] = Map.build((b: MapBuilder[string, i32]): void => { b.insert("a", 1); });
  if (Array.build((b: ArrayBuilder[i32]): void => { b.append(1); }).len() > 1) {
    return 1;
  }
  let ys = if (true) { Array.build((b: ArrayBuilder[i32]): void => { b.append(1); }) } else { xs };
  return xs[0] + ys[0] + m.len();
}
`
	if got := formatSrc(t, source); got != source {
		t.Fatalf("the format changed the source:\n%s", got)
	}
	mustCheck(t, source, "source")
}
