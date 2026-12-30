package checker

import (
	"strings"
	"testing"
)

func TestJumpOutOfDeferredActionRefused(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"return", `function f(): () {
	defer { print("a"); return; }
	print("b");
}`, "`return` is not allowed to leave a `defer` action"},
		{"return_in_errdefer", `function f(): () {
	errdefer { return; }
	print("b");
}`, "`return` is not allowed to leave an `errdefer` action"},
		{"return_in_value_block", `function f(k: i32): () {
	defer { let x: i32 = { if (k == 0) { return; } 3 }; print(x.to_string()); }
	print("b");
}`, "`return` is not allowed to leave a `defer` action"},
		{"break", `function f(): i32 {
	let n: i32 = 0;
	for i in 0..5 { defer { if (i == 1) { break; } } n = n + 1; }
	return n;
}`, "`break` is not allowed to leave a `defer` action"},
		{"continue", `function f(): i32 {
	let n: i32 = 0;
	for i in 0..5 { errdefer { if (i == 1) { continue; } } n = n + 1; }
	return n;
}`, "`continue` is not allowed to leave an `errdefer` action"},
		{"labelled_break_from_inner_loop", `function f(): i32 {
	let n: i32 = 0;
	outer: for i in 0..5 { defer { for j in 0..2 { if (j == i) { break outer; } } } n = n + 1; }
	return n;
}`, "`break` is not allowed to leave a `defer` action"},
		{"unknown_label_keeps_its_own_code", `function f(): () {
	defer { for j in 0..2 { break nowhere; } }
}`, "break label \"nowhere\" does not match any enclosing loop"},
		{"loop_inside_the_action", `function f(): () {
	defer { inner: for j in 0..4 { if (j == 1) { continue; } if (j == 2) { break inner; } } }
	print("b");
}`, ""},
		{"lambda_inside_the_action", `function run(h: (i32) => i32): () { print(h(1).to_string()); }
function f(): () {
	defer run((x: i32) => { if (x > 0) { return x; } return 0; });
	print("b");
}`, ""},
		{"jump_after_the_defer", `function f(): i32 {
	let n: i32 = 0;
	for i in 0..5 { defer n = n + 1; if (i == 3) { break; } }
	return n;
}`, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := checkSrc(t, c.body)
			if c.want == "" {
				if got != "" {
					t.Errorf("want no diagnostic, got:\n%s", got)
				}
				return
			}
			if !strings.Contains(got, c.want) {
				t.Errorf("want a diagnostic containing %q, got:\n%s", c.want, got)
			}
			if strings.Contains(got, "E011") {
				t.Errorf("a jump out of a deferred action drew E011:\n%s", got)
			}
		})
	}
}
