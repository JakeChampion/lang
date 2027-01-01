package e2ecompiler

import "testing"

// TestSelfHostCheckConstInInstanceAgreesWithGo has generic functions that
// read a const, so the pass over the instances needs the folded consts.
func TestSelfHostCheckConstInInstanceAgreesWithGo(t *testing.T) {
	after := "\n  return 0;\n}\n"
	for _, consts := range []string{
		"const N: i32 = 10;\nconst T: i32[] = [1, 2, 3];\n",
		"const N: i32 = 1 / 0;\nconst T: i32[] = [1, 2, 3];\n",
		"const N: i32 = M + 1;\nconst M: i32 = 2;\nconst T: i32[] = [N];\n",
		"const N: u8 = 300;\nconst T: u8[] = [N, 2];\n",
		"const N: i32 = 2147483647 + 1;\nconst T: i32[] = [N];\n",
	} {
		before := consts +
			"function g[A](v: A): i32 { return N as i32 + T.len(); }\n" +
			"function h[A](v: A): A { let n = T[0]; return v; }\n" +
			"function main(): i32 {\n  "
		linesAgreeWithGo(t, before, after, []string{
			"let r = g(1) + g(2.5);",
			"let r = h(N); let q = h(\"a\");",
			"let r = g(h(T));",
		})
	}
}
