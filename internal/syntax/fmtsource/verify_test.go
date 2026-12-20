package fmtsource

import (
	"strings"
	"testing"
)

func TestVerifyAcceptsTheFormatOfAWrittenForm(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"build call", "function f(): i32[] {\n  return Array.build((b: ArrayBuilder[i32]): void => { b.append(7); if (true) { b.swap(0, 0); } });\n}\n"},
		{"parameter names of a function type", "struct Holder { cb: (x: i64, own y: string) => i64 }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := Format(tc.src)
			if err != nil {
				t.Fatal(err)
			}
			if err := Verify(tc.src, out); err != nil {
				t.Errorf("Verify refused the output: %v\n%s", err, out)
			}
		})
	}
}

func TestVerifyAcceptsWhatTheFormatterCanChange(t *testing.T) {
	for _, tc := range []struct{ name, src, out string }{
		{"layout", "function f(): i32 { return 1; }\n", "function f(): i32 {\n  return 1;\n}\n"},
		{"trailing comma", "function f(): i32[] { return [1, 2,]; }\n", "function f(): i32[] { return [1, 2]; }\n"},
		{"redundant parentheses", "function f(a: i32): i32 { return (a + 1); }\n", "function f(a: i32): i32 { return a + 1; }\n"},
		{"lambda with one return", "function f(): i32 { let g = (x: i32) => { return x; }; return g(1); }\n", "function f(): i32 { let g = (x: i32) => x; return g(1); }\n"},
		{"boolean alias", "function f(a: bool): boolean { return a; }\n", "function f(a: boolean): boolean { return a; }\n"},
		{"field shorthand", "struct P { x: i32 }\nfunction f(p: P): i32 { let P { x: x } = p; return x; }\n", "struct P { x: i32 }\nfunction f(p: P): i32 { let P { x } = p; return x; }\n"},
		{"comment after a block of one line", "function f(a: i32): i32 {\n  while (a > 9) { a = a - 1; } // shrink\n  return a;\n}\n",
			"function f(a: i32): i32 {\n  while (a > 9) { // shrink\n    a = a - 1;\n  }\n  return a;\n}\n"},
		{"comment after a block goes to its own line", "function f(a: i32): i32 {\n  if (a > 9) {\n    a = 1;\n  } // end if\n  return a;\n}\n",
			"function f(a: i32): i32 {\n  if (a > 9) {\n    a = 1;\n  }\n  // end if\n  return a;\n}\n"},
		{"comment between the modifiers of a declaration", "// doc\n@inline\n// why\npub\n// how\nunsafe function f(): i32 { unsafe { return 1; } }\n",
			"// doc\n// why\n// how\n@inline\npub unsafe function f(): i32 {\n  unsafe {\n    return 1;\n  }\n}\n"},
		{"comment stays", "// top\nfunction f(): i32 { return 1; } // end\n", "// top\nfunction f(): i32 {\n  return 1;\n} // end\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := Verify(tc.src, tc.out); err != nil {
				t.Errorf("Verify refused the output: %v", err)
			}
		})
	}
}

func TestVerifyRefusesAFormatterFault(t *testing.T) {
	const twoBranches = "function f(a: i32): i32 {\n  if (a > 0) {\n    // positive\n    return 1;\n  } else {\n    return 2;\n  }\n}\n"
	for _, tc := range []struct{ name, src, out, want string }{
		{"a comment is lost", "// keep\nfunction f(): i32 { return 1; }\n", "function f(): i32 { return 1; }\n",
			"line 1: the output loses the comment `// keep`"},
		{"all comments are lost", "function f(): i32 {\n  // a\n  return 1; // b\n}\n", "function f(): i32 {\n  return 1;\n}\n",
			"line 2: the output loses the comment `// a`"},
		{"a comment moves to a different statement", "function f(): i32 {\n  // first\n  let a = 1;\n  let b = 2;\n  return a + b;\n}\n",
			"function f(): i32 {\n  let a = 1;\n  // first\n  let b = 2;\n  return a + b;\n}\n",
			"line 2: the output loses the comment `// first`"},
		{"a comment moves to a different branch", twoBranches,
			"function f(a: i32): i32 {\n  if (a > 0) {\n    return 1;\n  } else {\n    // positive\n    return 2;\n  }\n}\n",
			"the comment `// positive`"},
		{"a comment moves before a word that is not a modifier", "function f(): i32 {\n  let\n  // note\n  a = 1;\n  return a;\n}\n", "function f(): i32 {\n  // note\n  let a = 1;\n  return a;\n}\n",
			"the comment `// note`"},
		{"a comment moves across a brace", "function f(): i32 {\n  return 1;\n  // last\n}\n", "function f(): i32 {\n  return 1;\n}\n// last\n",
			"the output moves the comment `// last` across a brace"},
		{"a comment moves to the end of a line of code", "function f(): i32 {\n  let a = 1;\n  // two\n  return a;\n}\n",
			"function f(): i32 {\n  let a = 1; // two\n  return a;\n}\n",
			"the output moves the comment `// two` to the end of a line of code"},
		{"a comment moves into a block", "function f(a: i32): i32 {\n  while (a > 9) { a = a - 1; }\n  // done\n  return a;\n}\n",
			"function f(a: i32): i32 {\n  while (a > 9) { // done\n    a = a - 1;\n  }\n  return a;\n}\n",
			"line 2: the output adds the comment `// done`"},
		{"unsafe is lost", "function f(p: usize): u8 { return unsafe { load_u8(p) }; }\n", "function f(p: usize): u8 { return { load_u8(p) }; }\n",
			"the input has `unsafe` where the output has `load_u8`"},
		{"own is lost", "function f(own a: i32[]): i32[] { return a; }\n", "function f(a: i32[]): i32[] { return a; }\n",
			"the input has `own` where the output has `a`"},
		{"a declaration is lost", "function f(): i32 { return 1; }\nfunction g(): i32 { return 2; }\n", "function f(): i32 { return 1; }\n",
			"line 2: the output loses `function`"},
		{"the output is empty", "function f(): i32 { return 1; }\n", "", "line 1: the output loses `function`"},
		{"parentheses that change the tree", "function f(a: i32): i32 { return (a + 1) * 2; }\n", "function f(a: i32): i32 { return a + 1 * 2; }\n",
			"the syntax tree of the output differs"},
		{"a return that changes the tree", "function f(a: i32): i32 {\n  if (a > 0) { g(a); }\n  return 0;\n}\nfunction g(a: i32): i32 { return a; }\n",
			"function f(a: i32): i32 {\n  if (a > 0) { return g(a); }\n  return 0;\n}\nfunction g(a: i32): i32 { return a; }\n",
			"the syntax tree of the output differs"},
		{"the output does not parse", "function f(): i32 { return 1; }\n", "function f(): i32 { return 1;\n", "the output does not parse"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Verify(tc.src, tc.out)
			if err == nil {
				t.Fatal("Verify accepted the output")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Verify reported\n%v\nwant a report with\n%s", err, tc.want)
			}
		})
	}
}

func TestVerifyLiterate(t *testing.T) {
	const doc = "# Title\n\nSome prose.\n\n```fern file=main.fern\n// Returns 1.\nfunction   f( ):i32{return 1;}\n```\n\nMore prose.\n"
	formatted := FormatLiterate(doc)
	if formatted == doc {
		t.Fatal("the formatter left the document as it was")
	}
	if err := VerifyLiterate(doc, formatted); err != nil {
		t.Fatalf("VerifyLiterate refused the formatted document: %v", err)
	}
	for _, tc := range []struct{ name, out, want string }{
		{"the document is empty", "", "the output changes a line that is not code"},
		{"prose changes", strings.Replace(formatted, "More prose.", "Less prose.", 1), "line 10: the output changes a line that is not code"},
		{"a comment of a chunk is lost", strings.Replace(formatted, "// Returns 1.\n", "", 1), "line 6: the output loses the comment `// Returns 1.`"},
		{"a chunk is lost", strings.Replace(formatted, "function f(): i32 {\n  return 1;\n}\n", "", 1), "line 7: the output loses `function`"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := VerifyLiterate(doc, tc.out)
			if err == nil {
				t.Fatal("VerifyLiterate accepted the output")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("VerifyLiterate reported\n%v\nwant a report with\n%s", err, tc.want)
			}
		})
	}
}
