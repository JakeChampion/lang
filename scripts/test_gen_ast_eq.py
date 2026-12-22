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
        self.assertIn("a.line == b.line && ", text)
        with tempfile.TemporaryDirectory() as directory:
            target = os.path.join(directory, "asteq.fern")
            pathlib.Path(target).write_text(text.replace("a.line == b.line && ", "", 1), encoding="utf-8")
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
            "pub function same_expr_call(a: ast.ExprCall, b: ast.ExprCall): boolean {\n"
            "  return a.line == b.line && a.tags == b.tags && same_expr(a.callee, b.callee)"
            " && same_expr_list(a.args, b.args);\n}", out)
        self.assertIn("return a.name == b.name && same_type(a.of, b.of);", out)
        self.assertIn("pub function same_type(a: typeinfo.Type, b: typeinfo.Type): boolean {", out)

    def test_each_variant_is_compared(self):
        out = render()
        self.assertIn("    ast.ExprName(x) => {\n      if let ast.ExprName(y) = b {\n"
                      "        return same_expr_name(x, y);\n      }\n    },", out)
        self.assertIn("    ast.ExprNone => {\n      if let ast.ExprNone = b {\n        return true;\n      }\n"
                      "    }\n  }\n  return false;", out)

    def test_a_new_field_changes_the_output(self):
        grown = AST.replace("line: i32, tags", "line: i32, col: i32, tags")
        self.assertIn("a.col == b.col", render(ast=grown))
        self.assertNotEqual(render(), render(ast=grown))

    def test_a_type_that_no_call_holds_has_no_function(self):
        self.assertNotIn("same_unused", render())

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
