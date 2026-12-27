#!/usr/bin/env python3
"""Compares the port in examples/rg with ripgrep on the cases of the benchmark
suite of ripgrep: the source tree of Linux, and English and Russian subtitles.
Prints Markdown tables of the least wall time and CPU time. The status is 1
when the two programs give different lines for a case.

    fern -O -target x86-64-linux -o rg-port examples/rg/rg.fern
    B=https://object.pouta.csc.fi/OPUS-OpenSubtitles/v2016/mono
    curl $B/en.txt.gz | gzip -dc | head -c 1000000000 > en.txt
    curl $B/ru.txt.gz | gzip -dc | head -c 1000000000 > ru.txt
    curl https://cdn.kernel.org/pub/linux/kernel/v6.x/linux-6.6.tar.xz | tar xJ
    bench/rg/run.py --port ./rg-port --tree linux-6.6 --english en.txt --russian ru.txt
"""
import argparse
import os
import resource
import subprocess
import sys
import time

WORDS = r"\w{5}\s+\w{5}\s+\w{5}\s+\w{5}\s+\w{5}"
EN = "Sherlock Holmes|John Watson|Irene Adler|Inspector Lestrade|Professor Moriarty"
RU = "Шерлок Холмс|Джон Уотсон|Ирен Адлер|инспектор Лестрейд|профессор Мориарти"
SYMBOLS = "ERR_SYS|PME_TURN_OFF|LINK_REQ_RST|CFG_BME_EVT"

TREE = [
    ["PM_RESUME"], ["-i", "PM_RESUME"], ["[A-Z]+_RESUME"], ["-w", "PM_RESUME"], [r"\p{Greek}"], ["-i", r"\p{Greek}"], [r"\wAh"],
    [SYMBOLS], ["-i", SYMBOLS], ["(?-u)" + WORDS], [WORDS],
]


def large_file(names, middle):
    first = names.split("|")[0]
    return [[first], ["-i", first], ["-w", first], [names], ["-i", names], [rf"\w+\s+{middle}\s+\w+"], ["(?-u)" + WORDS], [WORDS]]


def least_ms(commands, cwd, runs):
    """The least wall time and CPU time of each command. The commands take
    turns, so that a slow moment of the host does not fall on one of them."""
    least = [(float("inf"), float("inf"))] * len(commands)
    for _ in range(runs):
        for k, command in enumerate(commands):
            before = resource.getrusage(resource.RUSAGE_CHILDREN)
            start = time.perf_counter()
            subprocess.run(command, cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
            wall = time.perf_counter() - start
            after = resource.getrusage(resource.RUSAGE_CHILDREN)
            cpu = after.ru_utime + after.ru_stime - before.ru_utime - before.ru_stime
            least[k] = (min(least[k][0], wall * 1000), min(least[k][1], cpu * 1000))
    return least


def output(command, cwd):
    return subprocess.run(command, cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL).stdout


def table(title, cases, target, cwd, args):
    print(f"\n{title}\n\n| Command | ripgrep wall | Port wall | Ratio | ripgrep CPU | Port CPU | Ratio |")
    print("| --- | ---: | ---: | ---: | ---: | ---: | ---: |")
    same = True
    for case in cases:
        tail = ["-n", *case, target]
        old, new = ([os.path.abspath(p), *tail] for p in (args.rg, args.port))
        if sorted(output(old, cwd).splitlines()) != sorted(output(new, cwd).splitlines()):
            print(f"the outputs of {case} differ", file=sys.stderr)
            same = False
        (aw, ac), (bw, bc) = least_ms([old, new], cwd, args.runs)
        shown = " ".join(["rg", "-n", *(c if c.startswith("-") else f"'{c}'" for c in case)]).replace("|", "\\|")
        print(f"| `{shown}` | {aw:.0f} | {bw:.0f} | {bw / aw:.2f} | {ac:.0f} | {bc:.0f} | {bc / ac:.2f} |", flush=True)
    return same


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--rg", default="/usr/bin/rg")
    ap.add_argument("--port", required=True)
    ap.add_argument("--tree")
    ap.add_argument("--english")
    ap.add_argument("--russian")
    ap.add_argument("--runs", type=int, default=15)
    args = ap.parse_args()
    same = True
    if args.tree:
        same = table("The tree", TREE, "./", args.tree, args) and same
    if args.english:
        same = table("The English file", large_file(EN, "Holmes"), os.path.abspath(args.english), None, args) and same
    if args.russian:
        same = table("The Russian file", large_file(RU, "Холмс"), os.path.abspath(args.russian), None, args) and same
    return 0 if same else 1


if __name__ == "__main__":
    sys.exit(main())
