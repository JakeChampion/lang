#!/usr/bin/env python3
"""Write tests/stdlib/vector_vectors.fern: paths and the coverage of their
pixels, for the tests of std/vector.

Run:  python3 -I scripts/gen-vector-vectors.py

The script needs no other program. It finds the coverage with a method
that is not the method of std/vector. It cuts each subpath to the square
of a pixel. The area of the result is the sum of the winding numbers of
the pixel. The rule of the fill then gives the coverage from that sum, as
the contract of the module says.

A case with lines only uses exact fractions. Its coordinates are counts
of 1/64 of a pixel, so std/vector reads the same numbers. `ties` has the
index of each pixel whose exact coverage is one half of a level: the test
permits the level below for it.

A case with curves cuts each curve into 2048 lines and uses floats. The
lines of std/vector stay within 1/16 of a pixel of a curve, so the test
permits a difference for such a case.

A path whose first verb is not a move starts at (0, 0), as a path that a
program makes without `Path.line_to` can.

A case starts with the rule (0 for NonZero, 1 for EvenOdd) and the
rectangle of the fill. The verbs and the points in 1/64 of a pixel come
next. The rectangle of the mask and its coverage, row after row, are
last.
"""
from fractions import Fraction
import os
import random

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'tests', 'stdlib', 'vector_vectors.fern')
SEED = 20261228
MOVE, LINE, QUAD, CUBIC, CLOSE = range(5)
POINTS = {MOVE: 1, LINE: 1, QUAD: 2, CUBIC: 3, CLOSE: 0}
CURVE_LINES = 2048


def subpaths(verbs, points, number):
    """The closed subpaths of a path, as lists of points. `number` makes a
    coordinate from a count of 1/64."""
    out, current, at, k = [], [], (number(0), number(0)), 0
    start = at
    for verb in verbs:
        own = [(number(points[k + 2 * i]), number(points[k + 2 * i + 1])) for i in range(POINTS[verb])]
        k += 2 * POINTS[verb]
        if verb in (MOVE, CLOSE):
            if len(current) > 1:
                out.append(current)
            at = own[0] if verb == MOVE else start
            start, current = at, [at]
            continue
        if not current:
            current = [at]
        if verb == LINE:
            current.append(own[0])
        else:
            control = [at] + own
            for i in range(1, CURVE_LINES + 1):
                current.append(bezier(control, i / CURVE_LINES))
        at = own[-1]
    if len(current) > 1:
        out.append(current)
    return out


def bezier(control, t):
    while len(control) > 1:
        control = [(a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t) for a, b in zip(control, control[1:])]
    return control[0]


def cut(polygon, axis, limit, keep_below):
    """The part of a polygon on one side of a line, by Sutherland and Hodgman."""
    out = []
    for a, b in zip(polygon, polygon[1:] + polygon[:1]):
        a_in = a[axis] <= limit if keep_below else a[axis] >= limit
        b_in = b[axis] <= limit if keep_below else b[axis] >= limit
        if a_in:
            out.append(a)
        if a_in != b_in:
            t = (limit - a[axis]) / (b[axis] - a[axis])
            out.append((a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t))
    return out


def signed_area(polygon):
    return sum(a[0] * b[1] - b[0] * a[1] for a, b in zip(polygon, polygon[1:] + polygon[:1])) / 2


def winding_sum(paths, x, y):
    total = 0
    for polygon in paths:
        for axis, limit, below in ((0, x, False), (0, x + 1, True), (1, y, False), (1, y + 1, True)):
            polygon = cut(polygon, axis, limit, below)
            if not polygon:
                break
        if polygon:
            total += signed_area(polygon)
    return total


def level(total, rule, exact):
    a = abs(total)
    if rule == 1:
        a -= 2 * (a // 2)
        if a > 1:
            a = 2 - a
    a = min(a, 1) * 255 + (Fraction(1, 2) if exact else 0.5)
    whole = int(a // 1)
    return whole, exact and a == whole and 0 < whole


def mask_of(verbs, points, region):
    start = [0] if verbs and verbs[0] != MOVE else []
    xs, ys = points[0::2] + start, points[1::2] + start
    left, top, width, height = region
    if not points:
        return [left, top, 0, 0]
    x0, y0 = max(min(xs) // 64, left), max(min(ys) // 64, top)
    x1, y1 = min(-(-max(xs) // 64), left + width), min(-(-max(ys) // 64), top + height)
    if x1 <= x0 or y1 <= y0:
        return [left, top, 0, 0]
    return [x0, y0, x1 - x0, y1 - y0]


def case(rule, region, verbs, points):
    exact = all(verb in (MOVE, LINE, CLOSE) for verb in verbs)
    number = (lambda v: Fraction(v, 64)) if exact else (lambda v: v / 64)
    paths = subpaths(verbs, points, number)
    mask = mask_of(verbs, points, region)
    coverage, ties = [], []
    for y in range(mask[1], mask[1] + mask[3]):
        for x in range(mask[0], mask[0] + mask[2]):
            value, tie = level(winding_sum(paths, x, y), rule, exact)
            if tie:
                ties.append(len(coverage))
            coverage.append(value)
    return {'rule': rule, 'region': region, 'verbs': verbs, 'points': points, 'mask': mask, 'coverage': coverage,
            'ties': ties, 'curves': 0 if exact else 1}


def polygon(r, count, low, high):
    verbs, points = [MOVE], [r.randint(low, high), r.randint(low, high)]
    for _ in range(count - 1):
        verbs.append(LINE)
        points += [r.randint(low, high), r.randint(low, high)]
    return verbs, points


def rect(x, y, w, h, turn):
    corners = [(x, y), (x + w, y), (x + w, y + h), (x, y + h)]
    if turn:
        corners.reverse()
    return [MOVE, LINE, LINE, LINE, CLOSE], [v for corner in corners for v in corner]


def curved(r, low, high):
    verbs, points = [MOVE], [r.randint(low, high), r.randint(low, high)]
    for _ in range(r.randint(2, 5)):
        verb = r.choice((LINE, QUAD, CUBIC))
        verbs.append(verb)
        for _ in range(2 * POINTS[verb]):
            points.append(r.randint(low, high))
    return verbs, points


def circle(cx, cy, radius):
    k = round(radius * 0.5522847498)
    verbs = [MOVE, CUBIC, CUBIC, CUBIC, CUBIC, CLOSE]
    points = [cx + radius, cy,
              cx + radius, cy + k, cx + k, cy + radius, cx, cy + radius,
              cx - k, cy + radius, cx - radius, cy + k, cx - radius, cy,
              cx - radius, cy - k, cx - k, cy - radius, cx, cy - radius,
              cx + k, cy - radius, cx + radius, cy - k, cx + radius, cy]
    return verbs, points


def cases():
    r = random.Random(SEED)
    out = []
    # Rectangles at parts of a pixel, and one in the other direction.
    out.append(case(0, [0, 0, 8, 8], *rect(96, 64, 128, 128, False)))
    out.append(case(0, [0, 0, 8, 8], *rect(80, 48, 200, 168, True)))
    out.append(case(1, [0, 0, 8, 8], *rect(33, 17, 301, 77, False)))
    # A rectangle in a rectangle: one direction, and two directions.
    for turn in (False, True):
        outer, inner = rect(32, 32, 640, 640, False), rect(200, 160, 250, 310, turn)
        for rule in (0, 1):
            out.append(case(rule, [0, 0, 12, 12], outer[0] + inner[0], outer[1] + inner[1]))
    # Polygons in the pixels, with each rule.
    for count in (3, 3, 4, 5, 6, 8, 12):
        for rule in (0, 1):
            out.append(case(rule, [0, 0, 12, 10], *polygon(r, count, 0, 640)))
    # Polygons that go out of the rectangle of the fill on each side.
    for count in (3, 4, 5, 7):
        for region in ([0, 0, 10, 10], [3, 2, 5, 6], [-4, -6, 9, 9]):
            out.append(case(count % 2, region, *polygon(r, count, -400, 1040)))
    # A path with no move at its start, and subpaths that are not closed.
    out.append(case(0, [0, 0, 10, 10], [LINE, LINE, LINE], [520, 90, 300, 600, 40, 310]))
    first, second = polygon(r, 4, 0, 640), polygon(r, 3, 0, 640)
    out.append(case(1, [0, 0, 10, 10], first[0] + second[0], first[1] + second[1]))
    out.append(case(0, [0, 0, 10, 10], first[0] + [CLOSE, LINE, LINE], first[1] + [100, 500, 600, 420]))
    # A path that touches no pixel of the rectangle, and one with no area.
    out.append(case(0, [0, 0, 4, 4], *rect(640, 640, 64, 64, False)))
    out.append(case(0, [0, 0, 8, 8], [MOVE, LINE], [64, 64, 300, 400]))
    # Curves.
    out.append(case(0, [0, 0, 16, 16], *circle(512, 512, 448)))
    out.append(case(1, [0, 0, 16, 16], *circle(500, 530, 300)))
    for _ in range(6):
        out.append(case(r.randint(0, 1), [0, 0, 14, 14], *curved(r, 0, 896)))
    for _ in range(4):
        out.append(case(r.randint(0, 1), [2, 1, 9, 11], *curved(r, -500, 1400)))
    return out


def numbers(values):
    return '[' + ', '.join(str(v) for v in values) + ']'


def main():
    lines = ['// Generated by scripts/gen-vector-vectors.py -- do not edit by hand.',
             '// Paths and the coverage of their pixels. The script tells the form of',
             '// a case.',
             '',
             'pub struct Case { rule: i32, curves: i32, region: i32[], verbs: i32[], points: i32[], mask: i32[], coverage: i32[], ties: i32[] }',
             '',
             'pub function cases(): Case[] {',
             '  return [']
    for c in cases():
        lines.append('    Case { rule: %d, curves: %d, region: %s, verbs: %s, points: %s, mask: %s, coverage: %s, ties: %s },' % (
            c['rule'], c['curves'], numbers(c['region']), numbers(c['verbs']), numbers(c['points']), numbers(c['mask']),
            numbers(c['coverage']), numbers(c['ties'])))
    lines += ['  ];', '}', '']
    with open(OUT, 'w', encoding='utf-8') as out:
        out.write('\n'.join(lines))


if __name__ == '__main__':
    main()
