#!/usr/bin/env python3
"""Write tests/stdlib/paragraph_vectors.fern: paragraphs and the lines that
TeX gives for them, for the tests of std/paragraph.

Run:  python3 -I scripts/gen-paragraph-vectors.py

It needs the program `tex` (TeX 3.14159265 of TeX Live). The script runs
INITEX with no format, so no macro package and no font takes part.

A paragraph is a list of boxes with no contents, glue, penalties and
discretionary breaks. The script writes it as a TeX file, and TeX breaks it
with \\tracingparagraphs=1. The log names each feasible break and its total
of demerits. The script follows the breaks that TeX chose from the end of the
paragraph, and it counts the boxes before each break to find the item.

A case is the 7 parameters, the widths of the lines, the items, and then the
pass that found the lines, the total of demerits and the item of each break.
An item is 4 numbers: its kind and 3 values. The kinds are 0 for a box, 1 for
glue, 2 for glue without a limit, 3 for a penalty, 4 for a hyphen of the
patterns, 5 for an explicit hyphen, and 6 for the end of the paragraph.

TeX tries a hyphen of the patterns only in its second pass, and a paragraph
in a file has no such hyphen. Thus a case with the kind 4 skips the first
pass, and its TeX file has a discretionary break in the place of each one.

TeX keeps a total of demerits in 30 bits and std/paragraph keeps it in 64.
The script drops a paragraph whose total is near that limit.
"""
import os
import random
import re
import subprocess
import sys
import tempfile

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'tests', 'stdlib', 'paragraph_vectors.fern')
CASES = 96
SEED = 20261227
KIND = {'b': 0, 'g': 1, 'f': 2, 'p': 3, 'h': 4, 'x': 5}


def paragraph(rng):
    o = dict(pre=rng.choice([-1, -1, 100, 100, 50, 300]), tol=rng.choice([200, 200, 100, 500, 1000, 9999, 10000, 50]),
             lp=rng.choice([10, 10, 0, 50, 200]), dh=rng.choice([10000, 0, 5000]), fh=rng.choice([5000, 0, 10000]),
             adj=rng.choice([10000, 0, 3000]), em=rng.choice([0, 0, 0, 65536, 655360]))
    hyc = rng.choice([50, 50, 0, 200, -50])
    exc = rng.choice([50, 0, 100])
    unit = rng.choice([65536, 65536, 1000, 100000])
    n = rng.randint(1, rng.choice([6, 20, 40]))
    space = (rng.randint(2, 5) * unit, rng.randint(0, 3) * unit, rng.randint(0, 2) * unit)
    hyphen = 'h' if o['pre'] < 0 and rng.random() < 0.5 else 'x'
    items = []
    for i in range(n):
        items.append(('b', rng.randint(1, 12) * unit))
        if i == n - 1:
            break
        k = rng.random()
        if k < 0.62:
            items.append(('g',) + space)
        elif k < 0.74:
            w = rng.choice([0, rng.randint(1, 4) * unit])
            items.append((hyphen, w, hyc if w > 0 else exc))
        elif k < 0.82:
            items.append(('p', rng.choice([0, 50, -50, 200, 9999, 10000, -10000, -9999, 500, -500, 20000])))
            items.append(('g',) + space)
        elif k < 0.88:
            items.append(('g',) + space)
            items.append(('p', rng.choice([0, 100, -100, 10000, -10000])))
        elif k < 0.92:
            items.append(('g', rng.randint(0, 8) * unit, rng.randint(0, 9) * unit, rng.randint(0, 3) * unit))
            items.append(('g',) + space)
        elif k < 0.95:
            items.append(('f', rng.randint(0, 3) * unit))
        elif k < 0.97:
            items.append(('p', rng.choice([0, 50, -200, -10000])))
        else:
            # A discretionary break next to glue or to a penalty.
            w = rng.choice([0, rng.randint(1, 4) * unit])
            disc = (hyphen, w, hyc if w > 0 else exc)
            cost = ('p', rng.choice([0, 50, -50, 10000, -10000]))
            items.extend(rng.choice([[cost, disc], [disc, ('g',) + space], [disc, cost, ('g',) + space], [('g',) + space, disc]]))
    if rng.random() < 0.3:
        items.append(('g',) + space)
    widths = [rng.randint(15, 60) * unit for _ in range(rng.choice([1, 1, 1, 2, 3, 5]))]
    return o, hyc, exc, widths, items


def tex_file(o, hyc, exc, widths, items):
    out = [r'\catcode`\{=1 \catcode`\}=2 \catcode`\#=6',
           r'\tracingparagraphs=1 \tracingonline=0',
           r'\parindent=0pt \leftskip=0pt \rightskip=0pt \parfillskip=0pt plus 1fil',
           r'\hbadness=10000 \hfuzz=16383pt \looseness=0 \parskip=0pt \baselineskip=12pt \lineskip=0pt',
           r'\pretolerance=%d \tolerance=%d \linepenalty=%d \hyphenpenalty=%d \exhyphenpenalty=%d' % (o['pre'], o['tol'], o['lp'], hyc, exc),
           r'\doublehyphendemerits=%d \finalhyphendemerits=%d \adjdemerits=%d \emergencystretch=%dsp' % (o['dh'], o['fh'], o['adj'], o['em']),
           r'\hsize=%dsp' % widths[-1]]
    body = []
    for t in items:
        if t[0] == 'b':
            body.append(r'\hbox to %dsp{}' % t[1])
        elif t[0] == 'g':
            body.append(r'\hskip %dsp plus %dsp minus %dsp\relax' % t[1:])
        elif t[0] == 'f':
            body.append(r'\hskip %dsp plus 1fil\relax' % t[1])
        elif t[0] == 'p':
            body.append(r'\penalty %d\relax' % t[1])
        elif t[1] > 0:
            # A rule and not a box, so that the log has no `[]` for it.
            body.append(r'\discretionary{\vrule width %dsp}{}{}' % t[1])
        else:
            body.append(r'\discretionary{}{}{}')
    shape = ''
    if len(widths) > 1:
        shape = r'\parshape %d %s ' % (len(widths), ' '.join('0sp %dsp' % w for w in widths))
    out.append(r'\setbox0\vbox{' + shape + r'\noindent' + '\n' + '%\n'.join(body) + r'\par}')
    out.append(r'\end')
    return '\n'.join(out) + '\n'


def tex_lines(items, log):
    """The pass, the total of demerits and the item of each break."""
    text = log.split('(./p.tex', 1)[1]
    number = 3 if '@emergencypass' in text else (2 if ('@secondpass' in text or '@firstpass' not in text) else 1)
    for mark in ('@emergencypass', '@secondpass', '@firstpass'):
        if mark in text:
            text = text.rsplit(mark, 1)[1]
            break
    boxes = 0
    nodes = {0: (None, 0, 0)}
    pending = None
    final = []
    for line in text.split('\n'):
        m = re.match(r'^@(\\par|\\penalty|\\discretionary)? via @@(\d+) b=(\S+) p=(-?\d+) d=(\S+)', line)
        if m:
            pending = (boxes, m.group(1) or '')
            continue
        m = re.match(r'^@@(\d+): line (\d+)\.(\d)(-?) t=(-?\d+) -> @@(\d+)', line)
        if m:
            nodes[int(m.group(1))] = (pending, int(m.group(5)), int(m.group(6)))
            if pending[1] == '\\par':
                final.append(int(m.group(1)))
            continue
        if not line.startswith('@'):
            boxes += line.count('[]')
    # TeX takes the first node with the least total.
    best = min(final, key=lambda k: (nodes[k][1], k))
    chain = []
    k = best
    while k != 0:
        chain.append(nodes[k][0])
        k = nodes[k][2]
    chain.reverse()
    index = {}
    count = 0
    for i, t in enumerate(items):
        if t[0] == 'b':
            count += 1
        elif t[0] in ('g', 'f'):
            if i > 0 and items[i - 1][0] in ('b', 'h', 'x'):
                index[(count, '')] = i
        elif t[0] == 'p':
            index[(count, '\\penalty')] = i
        else:
            index[(count, '\\discretionary')] = i
    # The end of the paragraph: glue at the end goes, and a penalty and the
    # glue of the last line come.
    end = len(items) - (1 if items[-1][0] in ('g', 'f') else 0) + 2
    return number, nodes[best][1], [end if kind == '\\par' else index[(count, kind)] for (count, kind) in chain]


def numbers(values):
    return '[' + ', '.join(str(v) for v in values) + ']'


def main():
    rng = random.Random(SEED)
    cases = []
    with tempfile.TemporaryDirectory() as work:
        while len(cases) < CASES:
            o, hyc, exc, widths, items = paragraph(rng)
            with open(os.path.join(work, 'p.tex'), 'w') as f:
                f.write(tex_file(o, hyc, exc, widths, items))
            env = dict(os.environ, max_print_line='100000')
            subprocess.run(['tex', '-ini', '-interaction=batchmode', 'p.tex'], cwd=work, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False)
            with open(os.path.join(work, 'p.log'), encoding='latin-1') as f:
                number, total, breaks = tex_lines(items, f.read())
            if abs(total) >= (1 << 30) - 200000000:
                continue
            flat = []
            for t in items:
                flat += [KIND[t[0]]] + list(t[1:]) + [0] * (4 - len(t))
            flat += [6, 0, 0, 0]
            options = [o[k] for k in ('pre', 'tol', 'lp', 'dh', 'fh', 'adj', 'em')]
            cases.append('    Case { options: %s, widths: %s, items: %s, pass: %d, demerits: %di64, breaks: %s },' % (numbers(options), numbers(widths), numbers(flat), number, total, numbers(breaks)))
    with open(OUT, 'w') as f:
        f.write('// Generated by scripts/gen-paragraph-vectors.py -- do not edit by hand.\n')
        f.write('// Paragraphs and the lines that TeX 3.141592653 gives for them. The\n// script tells the form of a case.\n\n')
        f.write('pub struct Case { options: i32[], widths: i32[], items: i32[], pass: i32, demerits: i64, breaks: i32[] }\n\n')
        f.write('pub function cases(): Case[] {\n  return [\n' + '\n'.join(cases) + '\n  ];\n}\n')


if __name__ == '__main__':
    sys.exit(main())
