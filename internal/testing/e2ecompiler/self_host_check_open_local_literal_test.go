package e2ecompiler

import "testing"

// A number literal below a local whose enum type has an open argument follows
// a later use of the payload (#20927).
func TestSelfHostCheckOpenLocalLiteralFollowsUseAgreesWithGo(t *testing.T) {
	before := "function pick[T](xs: T[], y: T): T {\n  return xs[0];\n}\nfunction one[T](x: T, y: T): T {\n  return x;\n}\nfunction main(): void {\n  "
	wide := " { Ok(v) => { print(v + 5000000000); }, Err(e) => { print(\"e\"); } }"
	linesAgreeWithGo(t, before, "\n}\n", []string{
		"let b = pick([Ok(4)], Err(\"x\")); match (b)" + wide,
		"let b = pick([Ok(4)], Err(\"x\")); match (b) { Ok(v) => { print(v); print(v + 5000000000); }, Err(e) => { print(e); } }",
		"let b = pick([Ok(4), Ok(5)], Ok(6)); match (b)" + wide,
		"let b = pick([Ok(4)], Err(\"x\")); if let Ok(v) = b { print(v + 5000000000); }",
		"let b = pick([Ok(4)], Err(\"x\")); if let Ok(v) = b { let w: i64 = v; print(w); }",
		"let b = pick([Ok(4)], Err(\"x\")); let c: Result[i64, string] = b; match (c)" + wide,
		"let b = one(Ok(4), Err(\"x\")); match (b)" + wide,
		"let b = one(Err(\"x\"), Ok(4)); match (b)" + wide,
		"let b = one(Ok(4), Ok(5)); match (b)" + wide,
		"match (one(Ok(4), Err(\"x\")))" + wide,
		"match (pick([Ok(4)], Err(\"x\")))" + wide,
		"let b = [Ok(4)]; match (b[0])" + wide,
		"let b = [Ok(4), Ok(5)]; match (b[1])" + wide,
		"let b = (Ok(4), 1); match (b.0)" + wide,
		"let b = [Ok(4)]; for r in b { match (r)" + wide + " }",
		"let b = [Ok(4)]; let c: Result[i64, string] = b[0];",
		"let b = [Ok(4)]; let c: Result[i64, string][] = b;",
		"let b = [Ok(4)]; let c: Result[i64, string][] = b; match (b[0])" + wide,
		// A typed local does not follow a later use.
		"let b: Result[i32, string] = Ok(4); match (b)" + wide,
		"let b: Result[i32, string][] = [Ok(4)]; match (b[0])" + wide,
		// The payload has one type for each use.
		"let b = [Ok(4)]; match (b[0]) { Ok(v) => { let n: u8 = v; print(v + 5000000000); }, Err(e) => { print(\"e\"); } }",
		"let b = pick([Ok(4)], Err(\"x\")); match (b) { Ok(v) => { let n: u8 = v; print(v + 5000000000); }, Err(e) => { print(e); } }",
		"let b = one(Ok(4), Err(\"x\")); match (b) { Ok(v) => { let s: string = v; }, Err(e) => { print(e); } }",
		"let b = one(Ok(4), Err(\"x\")); match (b) { Ok(v) => { print(v); }, Err(e) => { let n: i32 = e; } }",
	})
}
