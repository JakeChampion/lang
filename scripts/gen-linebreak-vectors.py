#!/usr/bin/env python3
"""Write tests/stdlib/linebreak_vectors.fern: the conformance file of the
Unicode Line Breaking Algorithm, LineBreakTest.txt, with no comments,
compressed with xz and in base64.

Run:  python3 -I scripts/gen-linebreak-vectors.py 18.0.0 [--ucd DIR]

The file is fetched from unicode.org, or read from DIR. Use the Unicode
version of internal/stdlib/std/linebreak/table.fern.
"""

import base64
import lzma
import os
import sys
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def ucd_file(version: str, ucd_dir: str, name: str) -> str:
    if ucd_dir:
        return (Path(ucd_dir) / os.path.basename(name)).read_text(encoding="utf-8")
    url = "https://www.unicode.org/Public/%s/ucd/%s" % (version, name)
    with urllib.request.urlopen(url) as r:
        return r.read().decode("utf-8")


def packed(text: str) -> str:
    lines = [line.split("#")[0].strip() for line in text.splitlines()]
    data = ("\n".join(line for line in lines if line) + "\n").encode("utf-8")
    return base64.b64encode(lzma.compress(data, preset=9 | lzma.PRESET_EXTREME)).decode("ascii")


def main() -> None:
    args = sys.argv[1:]
    if not args or len(args) not in (1, 3) or len(args) == 3 and args[1] != "--ucd":
        sys.exit("usage: %s VERSION [--ucd DIR]" % os.path.basename(sys.argv[0]))
    version = args[0]
    ucd_dir = args[2] if len(args) == 3 else ""
    out = ["// The conformance file of UAX #14 of Unicode %s, with no comments," % version,
           "// compressed with xz and in base64. scripts/gen-linebreak-vectors.py",
           "// writes this file. Do not edit it.",
           "",
           "// LineBreakTest.txt.",
           "pub function line_break_test(): string {",
           '  return "%s";' % packed(ucd_file(version, ucd_dir, "auxiliary/LineBreakTest.txt")),
           "}"]
    (ROOT / "tests/stdlib/linebreak_vectors.fern").write_text("\n".join(out) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
