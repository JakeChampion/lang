package e2ecompiler

import "testing"

// A binder in a refutable pattern that has the form of a constant name, where
// the file declares no such constant, is E110 in the two checkers (#20660).
func TestSelfHostCheckConstShapedBinderAgreesWithGo(t *testing.T) {
	before := "const LIMIT: i32 = 5;\nconst LIMIT_B: i32 = 6;\nenum Colour { RED, GREEN }\nstruct P {\n  x: i32,\n  y: i32,\n}\nfunction main(): i32 {\n  let x = Some(3);\n  let t = (1, 2);\n  let p = P { x: 1, y: 2 };\n  let n = 4;\n  let c = Colour.RED;\n  let r: Result[i32, string] = Ok(1);\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"match (x) { Some(LIMTI) => {}, _ => {} }",
		"match (x) { Some(LIMIT) => {}, _ => {} }",
		"match (x) { Some(LIMIT_C) => {}, _ => {} }",
		"match (x) { Some(OTHER_NAME) => {}, _ => {} }",
		"match (x) { Some(v) => { print(v); }, None => {} }",
		"match (x) { Some(N) => { print(N); }, None => {} }",
		"match (x) { Some(Limit) => { print(Limit); }, None => {} }",
		"match (t) { (LIMTI, 2) => {}, _ => {} }",
		"match (t) { (LIMIT, 2) => {}, _ => {} }",
		"match (t) { (LIMTI, LIMTB) => {} }",
		"match (Some(t)) { Some((1, LIMTI)) => {}, _ => {} }",
		"match (p) { P { x: LIMTI, y: 2 } => {}, _ => {} }",
		"match (p) { P { x: LIMIT, y: 2 } => {}, _ => {} }",
		"match (r) { Ok(LIMTI) => {}, Err(MSG) => { print(MSG); } }",
		"match (r) { Ok(VV) | Err(_) => {} }",
		"if let Some(LIMTI) = x { print(\"a\"); }",
		"if let Some(LIMTI) = x { print(\"a\"); } else if let Some(LIMTB) = x { print(\"b\"); }",
		"let Some(LIMTI) = x else { return 1; };",
		"match (n) { 1 => {}, LIMTI => {} }",
		"match (n) { LIMTI => {}, 1 => {} }",
		"match (n) { LIMIT => {}, _ => {} }",
		"match (n) { LOW @ 1..=3 => { print(LOW); }, _ => {} }",
		"match (\"a\") { \"a\" => {}, SS => {} }",
		"match (true) { true => {}, BB => {} }",
		"match (c) { RED => {}, GREEN => {} }",
		"match (c) { REDD => {}, GREEN => {} }",
		"let v = match (x) { Some(LIMTI) => 1, _ => 2 };",
		"let v = match (n) { 1 => 1, LIMTI => LIMTI };",
		"let f = () => { return match (x) { Some(QQ) => QQ, None => 0 }; };",
		"let (AA, bb) = t; print(AA + bb);",
		"for (CC, dd) in [(1, 2)] { print(CC + dd); }",
	})
}
