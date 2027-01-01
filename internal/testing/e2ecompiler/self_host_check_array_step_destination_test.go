package e2ecompiler

import "testing"

// A declared array type reaches the elements of an array literal through
// `append` and `with`. It refuses an array with a float at an integer part,
// and the argument then gets no second error (#22380, #22385).
func TestSelfHostCheckArrayStepDestinationAgreesWithGo(t *testing.T) {
	before := "struct Box[T] { v: T }\nfunction main(): i32 {\n  let q: i64 = 7;\n  let n: u8 = 4;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a: u8[] = [3.5].append(4);",
		"let a: u8[] = [3.5].with(0, 4);",
		"let a: u8[] = [3.5].append(4).append(5);",
		"let a: u8[] = [3.5, 4].append(4);",
		"let a: u8[] = [-3.5].append(1 + 3);",
		"let a: u8[] = [3.5].append(n);",
		"let a: i64[] = [3.5].append(5000000000);",
		"let a: u8[] = [3].append(4.5);",
		"let a: u8[][] = [[3.5]].append([4]);",
		"let a: (u8, i32)[] = [(3.5, 1)].append((4, 1));",
		"let a: f32[][] = [[3.5]].append([4]);",
		"let a: i64[][] = [[3]].append([4]);",
		"let a: i64[][] = [[3]].append([q]);",
		"let a: i64[][] = [[3]].with(0, [4]);",
		"let a: (u8, i32)[] = [(3, 1)].append((4, 1));",
		"let a: (f32, u8)[] = [(3.5, 1)].append((4, 1)).append((2.5, 3));",
		"let a: Box[u8][] = [Box { v: 3 }].append(Box { v: 4 });",
		"let a: Option[i64][] = [Some(3)].append(Some(4));",
		"let a: u8[][] = [[3]].append([300]);",
		"let a: u8[][] = [[3]].append([4.5]);",
		"let a = [[3.5]].append([4]);",
		"let a = [(3.5, 1)].append((4, 1));",
		"let a = [Some(3.5)].append(Some(4));",
	})
}
