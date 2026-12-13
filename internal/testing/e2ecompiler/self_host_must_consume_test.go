package e2ecompiler

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

const ticketDecl = `@must_consume
struct Ticket { id: i32 }
function sink(t: Ticket): Ticket { return t; }
function spend(own t: Ticket): void {}
`

const pendingDecl = `@must_consume
enum Pending { Reply(string), Close }
`

const mustConsumeMain = "\nfunction main(): i32 { return 0; }"

func mustConsumeDiags(t *testing.T, checkerBin string, runner []string, name, src string) []driverDiag {
	t.Helper()
	var cmd *exec.Cmd
	if len(runner) == 0 {
		cmd = exec.Command(checkerBin)
	} else {
		cmd = exec.Command(runner[0], append(runner[1:], checkerBin)...)
	}
	cmd.Stdin = bytes.NewReader([]byte(src + mustConsumeMain))
	return driverDiags(runCheckerDriver(t, cmd, name))
}

func TestSelfHostMustConsumeCleanShapesX86_64(t *testing.T) {
	checkerBin, runner, _ := buildCheckerCodesBin(t)
	cases := []struct{ name, src string }{
		{"consumed_in_a_loop_with_no_condition", ticketDecl + `function f(): i32 {
    let t: Ticket = Ticket { id: 1 };
    loop {
        spend(t);
        return 1;
    }
}`},
		{"consumed_and_assigned_again_in_while_true", pendingDecl + `function next(n: i32): Pending { if (n > 2) { return Close; } return Reply("r"); }
function f(): i32 {
    let p: Pending = next(0);
    let n = 0;
    while (true) {
        match (p) {
            Close => { return n; },
            Reply(_) => { n += 1; p = next(n); }
        }
    }
    return 0;
}`},
		{"consumed_on_both_arms", ticketDecl + `function f(n: i32): void {
    let t: Ticket = Ticket { id: 1 };
    if (n > 0) { spend(t); } else { spend(t); }
}`},
		{"consumed_on_both_arms_of_an_if_let", ticketDecl + `function f(o: Option[i32]): void {
    let t: Ticket = Ticket { id: 1 };
    if let Some(n) = o { spend(t); } else { spend(t); }
    let u: Ticket = Ticket { id: 2 };
    if let None = o { spend(u); } else { spend(u); }
}`},
		{"consumed_after_a_let_else", ticketDecl + `function f(o: Option[i32]): i32 {
    let t: Ticket = Ticket { id: 1 };
    let Some(x) = o else {
        spend(t);
        return 0;
    };
    spend(t);
    return x;
}`},
		{"consumed_by_a_match_on_a_struct_pattern", ticketDecl + `function f(t: Ticket): i32 {
    let n = 0;
    match (t) {
        Ticket { id } => { n = id; }
    }
    return n;
}`},
		{"for_binding_consumed", ticketDecl + `function f(ts: Ticket[]): void {
    for t in ts { spend(t); }
}`},
		{"returned_in_a_tuple", ticketDecl + `function f(): (Ticket, i32) {
    let t: Ticket = Ticket { id: 1 };
    return (t, 3);
}`},
		{"returned", ticketDecl + `function f(): Ticket {
    let t: Ticket = Ticket { id: 1 };
    return t;
}`},
		{"consumed_inside_match_tag", ticketDecl + `function redeem(own t: Ticket): i32 { return t.id; }
function f(): i32 {
    let t: Ticket = Ticket { id: 1 };
    match (redeem(t)) { 1 => { return 1; }, _ => { return 0; } }
}`},
		{"consumed_inside_if_condition", ticketDecl + `function redeem(own t: Ticket): i32 { return t.id; }
function f(): i32 {
    let t: Ticket = Ticket { id: 1 };
    if (redeem(t) > 0) { return 1; }
    return 0;
}`},
		{"consumed_by_method_receiver", ticketDecl + `function (own t: Ticket) redeem(): i32 { return t.id; }
function f(): i32 {
    let t: Ticket = Ticket { id: 1 };
    return t.redeem();
}`},
		{"transferred_to_local", ticketDecl + `function f(): Ticket {
    let t: Ticket = Ticket { id: 1 };
    let u: Ticket = t;
    return u;
}`},
		{"own_param_is_the_sink", ticketDecl + `function take(own t: Ticket): void {
    print("this function owns and discharges t");
}
function f(): void {
    take(Ticket { id: 9 });
}`},
		{"non_own_param_passed_on", ticketDecl + `function f(t: Ticket): Ticket {
    return sink(t);
}`},
		{"match_consumes_enum", pendingDecl + `function f(p: Pending): i32 {
    match (p) {
        Reply(s) => { print(s); },
        Close => { print("closed"); }
    }
    return 0;
}`},
		{"consumed_before_early_return", ticketDecl + `function f(n: i32): i32 {
    let t: Ticket = Ticket { id: 1 };
    spend(t);
    if (n > 5) { return 1; }
    return 0;
}`},
		{"field_read_is_neutral", ticketDecl + `function f(): i32 {
    let t: Ticket = Ticket { id: 7 };
    let n: i32 = t.id;
    spend(t);
    return n;
}`},
		{"stored_into_marked_struct", ticketDecl + `@must_consume
struct Envelope { inner: Ticket }
function open_env(own e: Envelope): void {}
function f(): void {
    let t: Ticket = Ticket { id: 1 };
    let e: Envelope = Envelope { inner: t };
    open_env(e);
}`},
		{"unmarked_types_unaffected", `struct Plain { id: i32 }
function f(): void {
    let p: Plain = Plain { id: 1 };
}
`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if ds := mustConsumeDiags(t, checkerBin, runner, c.name, c.src); len(ds) != 0 {
				t.Errorf("want no diagnostic, got %v", ds)
			}
		})
	}
}

func TestSelfHostMustConsumeLeaksX86_64(t *testing.T) {
	checkerBin, runner, _ := buildCheckerCodesBin(t)
	scopeMsg := "may go out of scope without being consumed"
	cases := []struct{ name, src, frag string }{
		{"plain_leak", ticketDecl + `function f(): void {
    let t: Ticket = Ticket { id: 1 };
}`, scopeMsg},
		{"call_result_not_used", ticketDecl + `function f(): void {
    let t: Ticket = Ticket { id: 1 };
    sink(t);
}`, "is the result of a call and is not used"},
		{"while_with_a_condition_can_run_no_times", ticketDecl + `function f(n: i32): void {
    let t: Ticket = Ticket { id: 1 };
    while (n > 0) { spend(t); return; }
}`, scopeMsg},
		{"break_before_the_consume_in_a_loop", ticketDecl + `function f(n: i32): void {
    let t: Ticket = Ticket { id: 1 };
    loop {
        if (n > 0) { break; }
        spend(t);
        return;
    }
}`, scopeMsg},
		{"one_arm_leaks", ticketDecl + `function f(n: i32): void {
    let t: Ticket = Ticket { id: 1 };
    if (n > 0) { spend(t); }
}`, scopeMsg},
		{"early_return_leaks", ticketDecl + `function f(n: i32): i32 {
    let t: Ticket = Ticket { id: 1 };
    if (n > 5) { return 1; }
    spend(t);
    return 0;
}`, scopeMsg},
		{"one_arm_of_an_if_let_leaks", ticketDecl + `function f(o: Option[i32]): void {
    let t: Ticket = Ticket { id: 1 };
    if let Some(n) = o { spend(t); }
}`, scopeMsg},
		{"let_else_returns_before_the_use", ticketDecl + `function f(o: Option[i32]): i32 {
    let t: Ticket = Ticket { id: 1 };
    let Some(x) = o else {
        return 0;
    };
    spend(t);
    return x;
}`, scopeMsg},
		{"for_binding_dropped", ticketDecl + `function f(ts: Ticket[]): void {
    for t in ts { print("skip"); }
}`, scopeMsg},
		{"non_own_param_dropped", ticketDecl + `function f(t: Ticket): void {
    print("ignored");
}`, scopeMsg},
		{"enum_leak", pendingDecl + `function f(): void {
    let p: Pending = Close;
}`, scopeMsg},
		{"loop_consume_does_not_discharge", ticketDecl + `function f(n: i32): void {
    let t: Ticket = Ticket { id: 1 };
    while (n > 0) {
        spend(t);
        n = n - 1;
    }
}`, scopeMsg},
		{"field_read_of_a_returned_value_drops_it", ticketDecl + `function f(): i32 {
    let t: Ticket = Ticket { id: 1 };
    if (sink(t).id > 0) { return 1; }
    return 0;
}`, "dropped after the read of its field"},
		{"array_that_holds_one_leaks", ticketDecl + `function f(): void {
    let t: Ticket = Ticket { id: 1 };
    let arr: Ticket[] = [t];
}`, `bound to "arr"`},
		{"laundered_into_unmarked_struct", ticketDecl + `struct Box { inner: Ticket }
function f(): void {
    let t: Ticket = Ticket { id: 1 };
    let b: Box = Box { inner: t };
}`, "stored into unmarked struct"},
		{"tuple_that_holds_one_leaks", ticketDecl + `function f(): void {
    let t: Ticket = Ticket { id: 1 };
    let p: (Ticket, i32) = (t, 3);
}`, `bound to "p"`},
		{"captured_by_closure", ticketDecl + `function f(): void {
    let t: Ticket = Ticket { id: 1 };
    let g = () => t.id;
    print("captured");
}`, "captured by a closure"},
		{"overwrite_unconsumed", pendingDecl + `function f(): void {
    let p: Pending = Close;
    p = Reply("again");
    match (p) { Reply(s) => {}, Close => {} }
}`, "overwriting"},
	}
	// A consume in a loop is also an owned argument that is not at its last use.
	alsoCode := map[string]string{"loop_consume_does_not_discharge": "E051"}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ds := mustConsumeDiags(t, checkerBin, runner, c.name, c.src)
			if len(ds) == 0 {
				t.Fatalf("want E067, got no diagnostic")
			}
			found := false
			for _, d := range ds {
				if d.code == "E067" {
					found = found || strings.Contains(d.msg, c.frag)
				} else if d.code != alsoCode[c.name] {
					t.Errorf("want only E067, got %s: %s", d.code, d.msg)
				}
			}
			if !found {
				t.Errorf("want an E067 message with %q, got %v", c.frag, ds)
			}
		})
	}
}
