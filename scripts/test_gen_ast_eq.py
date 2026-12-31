"""Exercise the gate of compiler/asteq.fern, including its refusal paths."""
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest

import gen_ast_eq

HERE = os.path.dirname(os.path.abspath(__file__))
SCRIPT = os.path.join(HERE, "gen_ast_eq.py")
COMMITTED = os.path.join(HERE, "..", "compiler", "asteq.fern")

AST = """
pub struct ExprCall { callee: Expr, args: Expr[], line: i32, tags: string[] }
pub struct ExprName { name: string, of: typeinfo.Type }
// A comment with a brace { that the reader skips.
pub enum Expr { ExprCall(ExprCall), ExprName(ExprName), ExprNone }
pub struct Unused { n: i32 }
"""
# A `match` with its lowered arms and its written arms.
MATCH = AST.replace("ExprNone }", "ExprNone, StmtMatch(StmtMatch) }") + """
pub struct MatchArm { pattern: Expr, body: Expr[], line: i32 }
pub struct StmtMatch { arms: MatchArm[], sugar: MatchArm[] }
"""
TYPEINFO = """
pub struct TypeInt { width: i32 }
pub enum Type { TypeInt(TypeInt) }
"""


def render(ast=AST, typeinfo=TYPEINFO):
    return gen_ast_eq.Generator((("ast", ast), ("typeinfo", typeinfo))).render()


class AstEqGateTest(unittest.TestCase):
    def check(self, target):
        before = pathlib.Path(target).read_bytes()
        result = subprocess.run(
            [sys.executable, SCRIPT, "--check", "--target", target],
            capture_output=True, text=True, check=False,
        )
        self.assertEqual(pathlib.Path(target).read_bytes(), before, "--check modified its input")
        return result

    def test_committed_file_passes(self):
        result = self.check(COMMITTED)
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_drifted_file_fails(self):
        text = pathlib.Path(COMMITTED).read_text(encoding="utf-8")
        self.assertIn(" || a.line != b.line", text)
        with tempfile.TemporaryDirectory() as directory:
            target = os.path.join(directory, "asteq.fern")
            pathlib.Path(target).write_text(text.replace(" || a.line != b.line", "", 1), encoding="utf-8")
            result = self.check(target)
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn("not current", result.stderr)

    def test_missing_file_fails(self):
        with tempfile.TemporaryDirectory() as directory:
            result = subprocess.run(
                [sys.executable, SCRIPT, "--check", "--target", os.path.join(directory, "none.fern")],
                capture_output=True, text=True, check=False,
            )
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)


class AstEqGeneratorTest(unittest.TestCase):
    def test_each_field_is_compared(self):
        out = render()
        self.assertIn(
            "function expr_call_left(a: ast.ExprCall, b: ast.ExprCall, left: i32): i32 {\n"
            "  if left <= 0 {\n    return RAN_OUT;\n  }\n"
            "  unsafe {\n    if a as usize == b as usize {\n      return left;\n    }\n  }\n"
            "  if a.line != b.line || a.tags != b.tags {\n    return -1;\n  }\n"
            "  left = expr_list_left(a.args, b.args, left - 1);\n  if left < 0 {\n    return left;\n  }\n"
            "  return expr_left(a.callee, b.callee, left);\n}", out)
        self.assertIn("  if a.name != b.name {\n    return -1;\n  }\n"
                      "  return type_left(a.of, b.of, left - 1);\n}", out)

    def test_a_comparison_has_a_limit(self):
        out = render()
        self.assertIn(f"const LIMIT: i32 = {gen_ast_eq.LIMIT};", out)
        self.assertIn("pub function same_expr_call(a: ast.ExprCall, b: ast.ExprCall): bool {\n"
                      "  return expr_call_left(a, b, LIMIT) >= 0;\n}", out)
        self.assertIn("pub function same_type(a: typeinfo.Type, b: typeinfo.Type): bool {\n"
                      "  return type_left(a, b, LIMIT) >= 0;\n}", out)
        # A struct with no node below it is one node.
        self.assertIn("  if left <= 0 {\n    return RAN_OUT;\n  }\n  if a.width != b.width {\n    return -1;\n  }\n  return left - 1;\n}", out)
        # Each element of a list takes from the same number.
        self.assertIn("    left = expr_left(a[i], b[i], left);\n    if left < 0 {\n      return left;\n    }", out)

    def test_a_comparison_that_ran_out_is_not_a_difference(self):
        out = render()
        self.assertIn("const RAN_OUT: i32 = -2;", out)
        self.assertIn("pub function too_large_expr_call(a: ast.ExprCall, b: ast.ExprCall): bool {\n"
                      "  return expr_call_left(a, b, LIMIT) == RAN_OUT;\n}", out)

    def test_each_variant_is_compared(self):
        out = render()
        self.assertIn("    ast.ExprName(x) => {\n      if let ast.ExprName(y) = b {\n"
                      "        return expr_name_left(x, y, left);\n      }\n    },", out)
        self.assertIn("    ast.ExprNone => {\n      if let ast.ExprNone = b {\n        return left;\n      }\n"
                      "    }\n  }\n  return -1;", out)

    def test_a_scalar_payload_is_compared(self):
        out = render(ast=AST.replace("ExprNone }", "ExprNone, ExprCount(i32) }"))
        self.assertIn("    ast.ExprCount(x) => {\n      if let ast.ExprCount(y) = b {\n"
                      "        if x == y {\n          return left;\n        }\n      }\n    }", out)

    def test_an_enum_of_one_word_is_compared_with_the_scalars(self):
        ast = AST.replace("line: i32,", "line: i32, kind: Kind,") + "@derive(cmp.Eq)\npub enum Kind { Even, Odd }\n"
        text = render(ast)
        self.assertIn(" || a.kind != b.kind", text)
        self.assertNotIn("kind_left", text)

    def test_an_enum_that_has_no_eq_has_its_own_comparison(self):
        ast = AST.replace("line: i32,", "line: i32, kind: Kind,") + "pub enum Kind { Even, Odd }\n"
        text = render(ast)
        self.assertNotIn("a.kind != b.kind", text)
        self.assertIn("if let ast.Odd = b", text)

    def test_an_option_is_compared_by_its_payload(self):
        out = render(ast=AST.replace("callee: Expr", "callee: Option[Expr]"))
        self.assertIn("  return expr_option_left(a.callee, b.callee, left);\n}", out)
        self.assertIn("function expr_option_left(a: Option[ast.Expr], b: Option[ast.Expr], left: i32): i32 {\n"
                      "  match (a, b) {\n"
                      "    (Some(x), Some(y)) => {\n      return expr_left(x, y, left);\n    },\n"
                      "    (None(), None()) => {\n      return left;\n    },\n"
                      "    (Some(_), None()) | (None(), Some(_)) => {\n      return -1;\n    }\n  }\n}\n", out)

    def test_a_written_arm_is_compared_without_its_body(self):
        out = render(ast=MATCH)
        self.assertIn("  left = match_arm_list_left(a.arms, b.arms, left - 1);\n  if left < 0 {\n    return left;\n  }\n"
                      "  return match_arm_written_list_left(a.sugar, b.sugar, left);\n}", out)
        self.assertIn("function match_arm_left(a: ast.MatchArm, b: ast.MatchArm, left: i32): i32 {\n"
                      "  if left <= 0 {\n    return RAN_OUT;\n  }\n"
                      "  unsafe {\n    if a as usize == b as usize {\n      return left;\n    }\n  }\n"
                      "  if a.line != b.line {\n    return -1;\n  }\n"
                      "  left = expr_left(a.pattern, b.pattern, left - 1);\n  if left < 0 {\n    return left;\n  }\n"
                      "  return expr_list_left(a.body, b.body, left);\n}", out)
        self.assertIn("function match_arm_written_left(a: ast.MatchArm, b: ast.MatchArm, left: i32): i32 {\n"
                      "  if left <= 0 {\n    return RAN_OUT;\n  }\n"
                      "  unsafe {\n    if a as usize == b as usize {\n      return left;\n    }\n  }\n"
                      "  if a.line != b.line {\n    return -1;\n  }\n"
                      "  return expr_left(a.pattern, b.pattern, left - 1);\n}", out)
        self.assertIn("    left = match_arm_written_left(a[i], b[i], left);", out)

    def test_a_written_arm_with_no_body_is_refused(self):
        with self.assertRaises(SystemExit) as raised:
            render(ast=MATCH.replace("body: Expr[], ", ""))
        self.assertIn("ast.MatchArm", str(raised.exception))

    def test_a_field_of_written_arms_that_is_gone_is_refused(self):
        with self.assertRaises(SystemExit) as raised:
            render(ast=MATCH.replace(", sugar: MatchArm[]", ""))
        self.assertIn("ast.StmtMatch has no field sugar", str(raised.exception))

    def test_a_new_field_changes_the_output(self):
        grown = AST.replace("line: i32, tags", "line: i32, col: i32, tags")
        self.assertIn("a.col != b.col", render(ast=grown))
        self.assertNotEqual(render(), render(ast=grown))

    def test_a_type_that_no_call_holds_has_no_function(self):
        self.assertNotIn("unused_left", render())

    def test_a_type_with_no_declaration_is_refused(self):
        with self.assertRaises(SystemExit) as raised:
            render(ast=AST.replace("callee: Expr", "callee: Missing"))
        self.assertIn("ast.Missing", str(raised.exception))

    def test_a_generic_type_is_refused(self):
        with self.assertRaises(SystemExit) as raised:
            render(ast=AST.replace("pub struct ExprName {", "pub struct ExprName[T] {"))
        self.assertIn("generic", str(raised.exception))

    def test_a_variant_with_two_payloads_is_refused(self):
        with self.assertRaises(SystemExit) as raised:
            render(ast=AST.replace("ExprName(ExprName)", "ExprName(ExprName, ExprName)"))
        self.assertIn("more than one payload", str(raised.exception))


if __name__ == "__main__":
    unittest.main()
