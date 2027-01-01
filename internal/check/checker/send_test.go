package checker

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/pkg/modload"
)

const spawnDecl = `function spawn(send body: () => i32): i32 { return body(); }
function spawn_cell(send body: () => Cell[i32]): i32 { return body().get(); }
function post(send msg: [i32]): i32 { return msg.len(); }
struct Box { n: i32 }
struct Pair[T] { a: T, b: T }
struct Holder { c: Cell[i32] }
trait Shape { function (self: Self) area(): i32; }
impl Shape for Box { function (self: Self) area(): i32 { return self.n; } }
@must_consume
struct Ticket { id: i32 }
function redeem(own t: Ticket): i32 { return t.id; }
trait Drop { function (self: Self) drop(): (); }
struct Owner { id: i32 }
impl Drop for Owner { function (self: Self) drop(): () { print("owner"); } }
enum Slot { Full(i32), Empty }
impl Drop for Slot { function (self: Self) drop(): () { print("slot"); } }
`

func TestSendParameterRefusesWhatCannotCrossAWorkerBoundary(t *testing.T) {
	cases := []struct{ name, src, frag string }{
		{"cell", `function main(): i32 { let c: Cell[i32] = cell_new(1); return spawn((): i32 => c.get()); }`,
			`captures "c" of type Cell[i32], which cannot cross a worker boundary: a Cell is shared by aliasing`},
		{"handle", `function main(): i32 { let w: Writer = stdout(); return spawn((): i32 => w.fd); }`,
			`captures "w" of type Writer, which cannot cross a worker boundary: a built-in handle owns a descriptor`},
		{"function_value", `function main(): i32 { let f: () => i32 = (): i32 => 1; return spawn((): i32 => f()); }`,
			`captures "f" of type () => i32, which cannot cross a worker boundary: a function value carries its environment`},
		{"map_of_cell", `import "core/map"; function main(): i32 { let m: Map[string, Cell[i32]] = map_new(4); return spawn((): i32 => m.len()); }`,
			`captures "m" of type Map[string, Cell[i32]], which cannot cross a worker boundary: a Cell is shared by aliasing`},
		{"dyn", `function main(): i32 { let d: dyn Shape = Box { n: 1 }; return spawn((): i32 => d.area()); }`,
			`captures "d" of type dyn Shape, which cannot cross a worker boundary: a dyn value hides its concrete type`},
		{"must_consume", `function main(): i32 { let t: Ticket = Ticket { id: 1 }; return spawn((): i32 => t.id); }`,
			`captures "t" of type Ticket, which cannot cross a worker boundary: a @must_consume value carries an obligation that a copy would double`},
		{"finalizer", `function main(): i32 { let o: Owner = Owner { id: 1 }; return spawn((): i32 => o.id); }`,
			`captures "o" of type Owner, which cannot cross a worker boundary: ` + sendFinalizer},
		{"array_of_finalizer", `function main(): i32 { let os: Owner[] = [Owner { id: 1 }]; return spawn((): i32 => os.len()); }`,
			`captures "os" of type Owner[], which cannot cross a worker boundary: ` + sendFinalizer},
		{"enum_finalizer", `function main(): i32 { let s: Slot = Full(1); return spawn((): i32 => match (s) { Full(n) => n, Empty => 0 }); }`,
			`captures "s" of type Slot, which cannot cross a worker boundary: ` + sendFinalizer},
		{"send_copy_of_finalizer", `function main(): i32 { let o: Owner = __send_copy(Owner { id: 1 }); return o.id; }`,
			`has type Owner, which cannot cross a worker boundary: ` + sendFinalizer},
		{"struct_of_cell", `function main(): i32 { let h: Holder = Holder { c: cell_new(1) }; return spawn((): i32 => h.c.get()); }`,
			`captures "h" of type Holder, which cannot cross a worker boundary: a Cell is shared by aliasing`},
		{"function_in_nested_instance_of_enum", `struct Hook { f: Option[() => i32] }
function give(send v: Option[Hook]): i32 { return 0; }
function main(): i32 { return give(Some(Hook { f: Some((): i32 => 1) })); }`,
			`has type Option[Hook], which cannot cross a worker boundary: a function value carries its environment`},
		{"cell_in_nested_instance_of_struct", `struct Inner { p: Pair[Cell[i32]] }
function give(send v: Pair[Inner]): i32 { return 0; }
function main(): i32 { let i: Inner = Inner { p: Pair { a: cell_new(1), b: cell_new(2) } }; return give(Pair { a: i, b: i }); }`,
			`has type Pair[Inner], which cannot cross a worker boundary: a Cell is shared by aliasing`},
		{"type_parameter", `function g[T](x: T): i32 { return spawn((): i32 => { let y: T = x; return 0; }); }
function main(): i32 { return g(1); }`,
			`captures "x" of type T, which cannot cross a worker boundary: type parameter T is not known to be send-safe`},
		{"closure_value_argument", `function main(): i32 { let body: () => i32 = (): i32 => 1; return spawn(body); }`,
			`argument to ` + "`send`" + ` parameter "body" has type () => i32, which cannot cross a worker boundary: a function value carries its environment`},
		{"plain_parameter_forwarded", `function relay(body: () => i32): i32 { return spawn(body); }
function main(): i32 { return relay((): i32 => 1); }`,
			`argument to ` + "`send`" + ` parameter "body" has type () => i32, which cannot cross a worker boundary: a function value carries its environment`},
		{"plain_parameter_captured", `function relay(body: () => i32): i32 { return spawn((): i32 => body()); }
function main(): i32 { return relay((): i32 => 1); }`,
			`captures "body" of type () => i32, which cannot cross a worker boundary: a function value carries its environment`},
		{"send_parameter_shadowed", `function relay(send body: () => i32): i32 { let body: () => i32 = (): i32 => 1; return spawn(body); }
function main(): i32 { return relay((): i32 => 1); }`,
			`argument to ` + "`send`" + ` parameter "body" has type () => i32, which cannot cross a worker boundary: a function value carries its environment`},
		{"send_parameter_assigned", `function relay(send body: () => i32): i32 { body = (): i32 => 1; return spawn(body); }
function main(): i32 { return relay((): i32 => 1); }`,
			"cannot assign to `send` parameter \"body\": the call that gave its argument checked that argument"},
		{"view_argument", `function main(): i32 { let xs: i32[] = [1, 2]; return post(xs[0:1]); }`,
			`has type [i32], which cannot cross a worker boundary: a view borrows another value's storage`},
		{"send_copy_of_cell", `function main(): i32 { let c: Cell[i32] = cell_new(1); let d: Cell[i32] = __send_copy(c); return d.get(); }`,
			`argument to ` + "`send`" + ` parameter "value" has type Cell[i32], which cannot cross a worker boundary: a Cell is shared by aliasing`},
	}
	for _, tc := range cases {
		err := checkSource(t, spawnDecl+tc.src)
		if err == nil {
			t.Errorf("%s: expected E100, got none", tc.name)
			continue
		}
		if !strings.Contains(err.Error(), tc.frag) {
			t.Errorf("%s: expected E100 containing %q, got: %v", tc.name, tc.frag, err)
		}
	}
}

func TestSendParameterAdmitsSendSafeValues(t *testing.T) {
	cases := []struct{ name, src string }{
		{"scalar_and_string", `function main(): i32 { let n: i32 = 1; let s: string = "x"; return spawn((): i32 => n + s.len()); }`},
		{"record_array_option", `function main(): i32 { let b: Box = Box { n: 1 }; let xs: i32[] = [1]; let o: Option[string] = Some("x"); return spawn((): i32 => { match (o) { Some(v) => { return b.n + xs.len() + v.len(); }, None => { return 0; } } }); }`},
		{"tuple", `function main(): i32 { let p: (i32, string) = (1, "x"); return spawn((): i32 => p.0); }`},
		{"generic_struct_of_scalars", `function main(): i32 { let p: Pair[i32] = Pair { a: 1, b: 2 }; return spawn((): i32 => p.a + p.b); }`},
		{"recursive_generic_types", `struct Tree[T] { v: T, kids: Tree[T][] }
enum Chain[T] { Stop, Link(T, Chain[T]) }
struct Swap[A, B] { a: Chain[A], b: Option[Swap[B, A]] }
function give(send v: Swap[Tree[i32], string]): i32 { return 0; }
function main(): i32 { return give(Swap { a: Link(Tree { v: 1, kids: [] }, Stop), b: None }); }`},
		{"no_captures", `function main(): i32 { return spawn((): i32 => 7); }`},
		{"result_that_stays", `function main(): i32 { return spawn_cell((): Cell[i32] => cell_new(1)); }`},
		{"send_parameter_forwarded", `function relay(send body: () => i32): i32 { return spawn(body); }
function main(): i32 { let n: i32 = 1; return relay((): i32 => n); }`},
		{"send_parameter_captured", `function relay(send body: () => i32): i32 { return spawn((): i32 => body() + 1); }
function main(): i32 { let n: i32 = 1; return relay((): i32 => n); }`},
		{"send_copy_of_record_and_option", `function main(): i32 { let b: Box = Box { n: 1 }; let c: Box = __send_copy(b); let o: Option[string] = __send_copy(Some("x")); return c.n + b.n; }`},
	}
	for _, tc := range cases {
		if err := checkSource(t, spawnDecl+tc.src); err != nil {
			t.Errorf("%s: unexpected error: %v", tc.name, err)
		}
	}
}

// A type parameter bounded by `worker.Send` crosses the worker boundary in a
// generic body; the bound holds for every send-safe type argument, and no
// impl declares the marker.
func TestSendBoundAdmitsATypeParameter(t *testing.T) {
	const twice = `import "std/worker";
struct Box { n: i32 }
function twice[T: worker.Send](x: T): (T, T) { let w = worker.spawn((): T => x); let y: T = w.join(); return (x, y); }
`
	cases := []struct{ name, src, frag string }{
		{"bounded_record", twice + `function main(): i32 { let p: (Box, Box) = twice(Box { n: 2 }); return p.0.n + p.1.n; }`, ""},
		{"bounded_string_array", twice + `function main(): i32 { let p: (string[], string[]) = twice(["a"]); return p.0.len() + p.1.len(); }`, ""},
		{"result_that_crosses", `import "std/worker";
function main(): i32 { let w = worker.spawn((): Cell[i32] => cell_new(1)); return 0; }`,
			`type argument T = Cell[i32] does not implement trait worker.Send required by worker.spawn`},
		{"service_state_stays", `import "std/worker";
struct Held { p: worker.Pool, n: i32 }
function main(): i32 { let s = worker.service((): own Held => Held { p: worker.pool(1, (b: u8[]): u8[] => b), n: 0 }, (own h: Held, request: u8[], out: worker.Outbox): own Held => h); return 0; }`, ""},
		{"bound_unsatisfied", twice + `function main(): i32 { let p: (Cell[i32], Cell[i32]) = twice(cell_new(1)); return p.0.get(); }`,
			`type argument T = Cell[i32] does not implement trait worker.Send required by twice`},
		{"impl_by_hand", `import "std/worker";
struct Box { n: i32 }
impl worker.Send for Box {}
function main(): i32 { return 0; }`,
			`impl worker.Send for Box: Send is not implemented by hand; every send-safe type satisfies it`},
		{"unbounded", `import "std/worker";
function once[T](x: T): T { let w = worker.spawn((): T => x); return w.join(); }
function main(): i32 { return once(1); }`,
			`captures "x" of type T, which cannot cross a worker boundary: type parameter T is not known to be send-safe`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog, _, err := modload.LoadSource(tc.src)
			if err == nil {
				_, err = Check(prog)
			}
			if tc.frag == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.frag) {
				t.Fatalf("got %v, want %q", err, tc.frag)
			}
		})
	}
}
