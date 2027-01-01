package e2ecompiler

import "testing"

// A branch that is a literal, a read of literals or a generic call of literals
// takes the integer type of the typed branch (#22266).
func TestSelfHostCheckBranchLiteralsAgreeWithGo(t *testing.T) {
	before := "struct Box[T] { v: T }\nfunction id[T](v: T): T { v }\n" +
		"function main(): i32 {\n  let c = true;\n  let z: usize = 7;\n  let b: u8 = 7;\n  let n: i32 = 7;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let t = if c { z } else { Box { v: 3000000000 }.v }; let w: usize = t;",
		"let t = if c { [5][0] } else { z }; let w: i32 = t;",
		"let t = if c { n } else { Box { v: 3000000000 }.v };",
		"let t = if c { [3000000000][0] } else { n };",
		"let t = if c { b } else { [300][0] };",
		"let t = if c { (300, 1).0 + 1 } else { b };",
		"let t = Box { v: if c { [300][0] } else { b } };",
		"let t = Box { v: if c { id(300) } else { b } };",
		"let t = Box { v: if c { id(3000000000) } else { z } }; let w: bool = t;",
		"let t = Box { v: if c { 5 } else { z } }; let w: bool = t;",
		"let t = (if c { id(5) } else { z }, 1); let w: bool = t;",
		"let t = (if c { id(3000000000) } else { z }, 1); let w: bool = t;",
		"let t = [if c { id(5) } else { z }]; let w: bool = t;",
		"let t = Box { v: if c { id(5) } else { id(3000000000) } }; let w: bool = t;",
	})
}
