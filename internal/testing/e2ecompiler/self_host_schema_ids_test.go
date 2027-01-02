package e2ecompiler

import (
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const schemaIdsSource = `struct Id { n: i64 }
struct Point { x: i32, name: string }
struct Line { from: Point, to: Point }
struct Row { id: Id, at: Point }
struct Pair[A, B] { a: A, b: B }
enum Shape { Dot(Point), Segment(Line), Empty }
@noinline function area(s: Shape): i32 { match (s) { Dot(p) => { return p.x; }, Segment(l) => { return l.to.x - l.from.x; }, Empty => { return 0; } } }
@noinline function dot(n: i32): Shape { return Dot(point(n)); }
@noinline function point(x: i32): Point { return Point { x: x, name: "p" }; }
@noinline function row(n: i64): Row { return Row { id: Id { n: n }, at: point(2) }; }
@noinline function wide(p: Pair[Id, Point]): i32 { return p.b.x; }
@noinline function narrow(p: Pair[i64, Point]): i32 { return p.b.x; }
function main(): i32 {
  let r = row(4i64);
  return area(Segment(Line { from: point(1), to: r.at })) + wide(Pair { a: r.id, b: r.at }) + narrow(Pair { a: 1i64, b: r.at }) + area(dot(3));
}
`

// schemaIdsProg builds a module and reads the schema tables of its functions.
// The types include a newtype, which a pass takes out of some of the tables.
const schemaIdsProg = `import "./lexer";
import "./parser";
import "./semrecords";
import "./semsource";
import "./semtypes";
import "./typeinfo";
import "std/process";

struct Met { ids: i32[], types: typeinfo.Type[], shared: i32 }

function with_id(own m: Met, id: i32, t: typeinfo.Type): Met {
  if id == 0 {
    return m;
  }
  for k in 0..m.ids.len() {
    if m.ids[k] == id {
      if !semtypes.equal(m.types[k], t) {
        print(f"id {id}: {typeinfo.spelling(m.types[k])} and {typeinfo.spelling(t)}");
      }
      return Met { ...m, shared: m.shared + 1 };
    }
  }
  Met { ...m, ids: m.ids.append(id), types: m.types.append(t) }
}

function held(t: typeinfo.Type, id: i32, field: typeinfo.Type): semrecords.Record {
  semrecords.Record { ty: t, fields: [semrecords.Field { name: "f", ty: field }], views: false, nests_func: false, declared: [], secret: false, flat: false, checked: false, id: id, needs: semrecords.unknown_needs() }
}

// The needs of a schema must be met by the table that holds it, and not only
// by the table that gave them.
function needs_faults(): string[] {
  let inner: typeinfo.Type = typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Inner", args: [] });
  let outer: typeinfo.Type = typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Outer", args: [] });
  let none = semrecords.no_enums();
  let part = held(inner, 1, typeinfo.t_bool());
  let whole = held(outer, 2, typeinfo.TypeArray(typeinfo.TypeArray { elem: inner, view: false }));
  let both = semrecords.records_of([whole, part]);
  let known = semrecords.with_needs(whole, both, none);
  let out: string[] = [];
  if semrecords.needs_known(whole.needs) || !semrecords.needs_known(known.needs) || known.needs.len() != 1 || known.needs[0] != 1 {
    out = out.append("needs of a schema");
  }
  if semrecords.needs_known(semrecords.with_needs(whole, semrecords.records_of([whole]), none).needs) {
    out = out.append("needs with no schema");
  }
  if semrecords.verify(semrecords.records_of([known, part]), none) != "" {
    out = out.append("needs that are met");
  }
  if semrecords.verify(semrecords.records_of([known]), none) != "missing nested record schema" {
    out = out.append("needs that are not met: " + semrecords.verify(semrecords.records_of([known]), none));
  }
  out
}

function main(): i32 {
  let built = semsource.build_module(parser.parse_module(lexer.tokenize(process.arguments()[1])));
  let records = Met { ids: [], types: [], shared: 0 };
  let enums = Met { ids: [], types: [], shared: 0 };
  for p in built.decls {
    if !p.ok {
      continue;
    }
    let f = p.func;
    for i in 0..f.records.list.len() {
      records = with_id(records, f.records.list[i].id, f.records.list[i].ty);
    }
    for i in 0..f.enums.list.len() {
      enums = with_id(enums, f.enums.list[i].id, f.enums.list[i].ty);
    }
  }
  if records.shared == 0 || enums.shared == 0 {
    print("no two functions share an id");
  }
  for n in needs_faults() {
    print(n);
  }
  let places = semrecords.with_place(semrecords.with_place([], 0, 5), 3, 7);
  if semrecords.place_of(places, 0) != -1 || semrecords.place_of(places, 2) != -1 || semrecords.place_of(places, 3) != 7 || semrecords.place_of(places, 9) != -1 {
    print("place_of");
  }
  0
}
`

func TestSelfHostSchemaIdsNameOneType(t *testing.T) {
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "semsource.fern")
	writeResolveProject(t, dir, map[string]string{"schema_ids_test.fern": schemaIdsProg})
	bin := buildSelfHostBinFor(t, dir, "schema_ids_test.fern", "schema_ids_test", e2eharness.TargetX86_64Linux)
	cmd := mvsDriverCommand(t, e2eharness.TargetX86_64Linux, bin)
	cmd.Args = append(cmd.Args, schemaIdsSource)
	out, err := cmd.CombinedOutput()
	if err != nil || len(out) != 0 {
		t.Fatalf("driver: %v\n%s", err, out)
	}
}
