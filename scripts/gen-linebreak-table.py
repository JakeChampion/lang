#!/usr/bin/env python3
"""Write internal/stdlib/std/linebreak/table.fern: the tables of the Unicode
Line Breaking Algorithm (UAX #14) for std/linebreak.

Run:  python3 -I scripts/gen-linebreak-table.py 18.0.0 [--ucd DIR]

The files LineBreak.txt, EastAsianWidth.txt, emoji-data.txt,
DerivedGeneralCategory.txt and LineBreakTest.txt of the Unicode Character
Database are fetched from unicode.org, or read from DIR. DIR has the files
with no directory before their names.

`rule` has the rules of the standard in their order, for the Unicode
version of the usage line. A rule reads the units before a position and, in
some rules, one or two units after it. `summary` keeps all that a later rule
can read from the units before a position, and each different summary is a
state. The script finds each state that a text can reach. For each state
and each symbol it writes the next state and an action: no break, a break,
a mandatory break, or a row that gives the action from the next unit.

A symbol is the class of a code point with the two properties that the
rules read: an East Asian width, and a reserved code point that is a
picture. The script gives each code point its symbol in a table of two
levels.

Before it writes the file, the script compares the tables with `rule` on
random texts and on each case of LineBreakTest.txt. It stops when one
break is different.
"""

import os
import random
import re
import sys
import urllib.request
from collections import deque
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "internal" / "stdlib" / "std" / "linebreak" / "table.fern"
CHECKS = 400000

MAX = 0x110000


def ranges(text):
    """Each (first, last, value) of a UCD file, and its @missing lines first."""
    out = []
    for line in text.split('\n'):
        m = re.match(r'#\s*@missing:\s*([0-9A-Fa-f]+)\.\.([0-9A-Fa-f]+)\s*;\s*(\S+)', line)
        if m:
            out.append((int(m.group(1), 16), int(m.group(2), 16), m.group(3), True))
    for line in text.split('\n'):
        line = line.split('#')[0].strip()
        if not line:
            continue
        f = [x.strip() for x in line.split(';')]
        a, _, b = f[0].partition('..')
        out.append((int(a, 16), int(b or a, 16), f[1], False))
    return out


def table(text, default):
    t = [default] * MAX
    for a, b, v, _ in ranges(text):
        for cp in range(a, b + 1):
            t[cp] = v
    return t



class Data:
    def __init__(self, read):
        self.lb = table(read('LineBreak.txt'), 'XX')
        self.gc = table(read('extracted/DerivedGeneralCategory.txt'), 'Cn')
        ea = table(read('EastAsianWidth.txt'), 'N')
        self.ea = [v in ('F', 'W', 'H') for v in ea]
        self.pict = [False] * MAX
        for a, b, v, _ in ranges(read('emoji/emoji-data.txt')):
            if v == 'Extended_Pictographic':
                for cp in range(a, b + 1):
                    self.pict[cp] = True

    def resolved(self, cp):
        """The class of LB1, with the classes that the rules derive."""
        c = self.lb[cp]
        g = self.gc[cp]
        if c in ('AI', 'SG', 'XX'):
            c = 'AL'
        elif c == 'SA':
            c = 'CM' if g in ('Mn', 'Mc') else 'AL'
        elif c == 'CJ':
            c = 'NS'
        if c == 'QU':
            c = 'QU_PI' if g == 'Pi' else ('QU_PF' if g == 'Pf' else 'QU')
        elif cp == 0x25CC:
            c = 'DC'
        return c

    def symbol(self, cp):
        """The class of a code point, and the two properties that the rules
        read: an East Asian width, and a reserved picture. A mark has the
        properties of its base, or those of a letter."""
        c = self.resolved(cp)
        if c in ('CM', 'ZWJ'):
            return (c, False, False)
        return (c, self.ea[cp], self.reserved_picture(cp))

    def reserved_picture(self, cp):
        """The reserved code points with Extended_Pictographic, for LB30b."""
        return self.pict[cp] and self.gc[cp] == 'Cn'


AL = ('AL', 'HL', 'DC')
ALNU = AL + ('NU',)
QU = ('QU', 'QU_PI', 'QU_PF')
ID = ('ID',)
HARD = ('BK', 'CR', 'LF', 'NL')
AKS = ('AK', 'DC', 'AS')
JAMO = ('JL', 'JV', 'JT', 'H2', 'H3')
NO_MARKS = HARD + ('SP', 'ZW')
BEFORE_INITIAL = ('sot', 'BK', 'CR', 'LF', 'NL', 'OP', 'GL', 'SP', 'ZW') + QU
AFTER_FINAL = ('SP', 'GL', 'WJ', 'CL', 'CP', 'EX', 'IS', 'SY', 'BK', 'CR', 'LF', 'NL', 'ZW', 'eot') + QU
BEFORE_HYPHEN = ('sot', 'BK', 'CR', 'LF', 'NL', 'SP', 'ZW', 'CB', 'GL')
LETTER = ('AL', False, False)


def units(syms):
    """LB9 and LB10: the units of a text, and the index of the first symbol
    of each unit."""
    out = []
    first = []
    for i, s in enumerate(syms):
        if s[0] in ('CM', 'ZWJ'):
            if out and out[-1][0] not in NO_MARKS:
                continue
            s = LETTER
        out.append(s)
        first.append(i)
    return out, first


def rule(k, at, east, picture):
    """The break before the unit k: '!', '÷' or '×'. at(j) gives the class
    of the unit j, 'sot' or 'eot'. east(j) and picture(j) give a property of
    the unit j. LB8a is not here, because it reads a symbol and not a unit."""
    a, b = at(k - 1), at(k)

    def before_spaces():
        j = k - 1
        while at(j) == 'SP':
            j -= 1
        return j

    def number_before(j):
        while at(j) in ('SY', 'IS'):
            j -= 1
        return at(j) == 'NU'

    if a == 'BK':
        return '!'
    if a == 'CR' and b == 'LF':
        return '×'
    if a in ('CR', 'LF', 'NL'):
        return '!'
    if b in HARD:
        return '×'
    if b in ('SP', 'ZW'):
        return '×'
    p = before_spaces()
    q = at(p)
    if q == 'ZW':
        return '÷'
    if b == 'WJ' or a == 'WJ':
        return '×'
    if a == 'GL':
        return '×'
    if a not in ('SP', 'HY', 'HH') and b == 'GL':
        return '×'
    if b in ('CL', 'CP', 'EX', 'SY'):
        return '×'
    if q == 'OP':
        return '×'
    if q == 'QU_PI' and at(p - 1) in BEFORE_INITIAL:
        return '×'
    if b == 'QU_PF' and at(k + 1) in AFTER_FINAL:
        return '×'
    if a == 'SP' and b == 'IS' and at(k + 1) == 'NU':
        return '÷'
    if b == 'IS':
        return '×'
    if b == 'NS' and q in ('CL', 'CP'):
        return '×'
    if b == 'B2' and q == 'B2':
        return '×'
    if a == 'SP':
        return '÷'
    if b in ('QU', 'QU_PF') or a in ('QU', 'QU_PI'):
        return '×'
    if b in QU and not east(k - 1):
        return '×'
    if b in QU and (at(k + 1) == 'eot' or not east(k + 1)):
        return '×'
    if a in QU and not east(k):
        return '×'
    if a in QU and (at(k - 2) == 'sot' or not east(k - 2)):
        return '×'
    if b == 'CB' or a == 'CB':
        return '÷'
    if a in ('HY', 'HH') and b in AL and at(k - 2) in BEFORE_HYPHEN:
        return '×'
    if b in ('BA', 'HH', 'HY', 'NS') or a == 'BB':
        return '×'
    if a in ('HY', 'HH') and at(k - 2) == 'HL' and b != 'HL':
        return '×'
    if a == 'SY' and b == 'HL':
        return '×'
    if b == 'IN':
        return '×'
    if a in AL and b == 'NU' or a == 'NU' and b in AL:
        return '×'
    if a == 'PR' and b in ID + ('EB', 'EM') or a in ID + ('EB', 'EM') and b == 'PO':
        return '×'
    if a in ('PR', 'PO') and b in AL or a in AL and b in ('PR', 'PO'):
        return '×'
    if b in ('PO', 'PR') and (number_before(k - 1) or a in ('CL', 'CP') and number_before(k - 2)):
        return '×'
    if a in ('PO', 'PR') and (b == 'NU' or b == 'OP' and (at(k + 1) == 'NU' or at(k + 1) == 'IS' and at(k + 2) == 'NU')):
        return '×'
    if a in ('HY', 'IS') and b == 'NU':
        return '×'
    if b == 'NU' and number_before(k - 1):
        return '×'
    if a == 'JL' and b in ('JL', 'JV', 'H2', 'H3') or a in ('JV', 'H2') and b in ('JV', 'JT') or a in ('JT', 'H3') and b == 'JT':
        return '×'
    if a in JAMO and b == 'PO' or a == 'PR' and b in JAMO:
        return '×'
    if a in AL and b in AL:
        return '×'
    if a == 'AP' and b in AKS:
        return '×'
    if a in AKS and b in ('VF', 'VI'):
        return '×'
    if a == 'VI' and at(k - 2) in AKS and b in ('AK', 'DC'):
        return '×'
    if a in AKS and b in AKS and at(k + 1) == 'VF':
        return '×'
    if a == 'IS' and b in AL:
        return '×'
    if a in ALNU and b == 'OP' and not east(k):
        return '×'
    if a == 'CP' and not east(k - 1) and b in ALNU:
        return '×'
    if a == 'RI' and b == 'RI':
        j = k - 1
        while at(j) == 'RI':
            j -= 1
        if (k - 1 - j) % 2 == 1:
            return '×'
    if a == 'EB' and b == 'EM':
        return '×'
    if picture(k - 1) and b == 'EM':
        return '×'
    return '÷'


def breaks_of(syms):
    """For the position after each symbol: '!', '÷' or '×'."""
    n = len(syms)
    us, first = units(syms)
    m = len(us)
    out = ['×'] * n
    if n:
        out[n - 1] = '!'

    def at(j):
        return us[j][0] if 0 <= j < m else ('sot' if j < 0 else 'eot')

    for k in range(1, m):
        r = rule(k, at, lambda j: us[j][1], lambda j: us[j][2])
        # LB8a, after LB4 to LB8: those rules give the same result for a
        # unit that ends with a ZWJ.
        if syms[first[k] - 1][0] == 'ZWJ' and r == '÷':
            r = '×'
        out[first[k] - 1] = r
    return out


class Need(Exception):
    pass


def summary(hist):
    """All that a later rule reads from the units before a position."""
    if not hist:
        return ('sot',)
    c, east, picture = hist[-1]

    def at(j):
        j += len(hist)
        return hist[j][0] if j >= 0 else 'sot'

    def number_before(j):
        while at(j) in ('SY', 'IS'):
            j -= 1
        return at(j) == 'NU'

    if c == 'SP':
        j = -1
        while at(j) == 'SP':
            j -= 1
        q = at(j)
        if q == 'QU_PI':
            return ('SP', 'QU_PI' if at(j - 1) in BEFORE_INITIAL else 'o')
        if q in ('CL', 'CP'):
            return ('SP', 'CL')
        return ('SP', q if q in ('ZW', 'OP', 'B2') else 'o')
    if c in ('HY', 'HH'):
        return (c, east, picture, 'S' if at(-2) in BEFORE_HYPHEN else ('HL' if at(-2) == 'HL' else 'o'))
    if c == 'VI':
        return (c, east, picture, at(-2) in AKS)
    if c in QU:
        return (c, east, picture, len(hist) < 2 or not hist[-2][1], c == 'QU_PI' and at(-2) in BEFORE_INITIAL)
    if c in ('SY', 'IS'):
        return (c, east, picture, number_before(-1))
    if c in ('CL', 'CP'):
        return (c, east, picture, number_before(-2))
    if c == 'RI':
        j = -1
        while at(j) == 'RI':
            j -= 1
        return (c, east, picture, (-1 - j) % 2)
    return (c, east, picture)


def decide(hist, b, look):
    """The break between the units of hist and the unit b. look is the list
    of the units after b that are known; 'eot' ends it."""
    k = len(hist)

    def unit(j):
        if j < k:
            return hist[j] if j >= 0 else None
        if j == k:
            return b
        if j - k - 1 < len(look):
            return look[j - k - 1]
        if look and look[-1] == 'eot':
            return 'eot'
        raise Need()

    def at(j):
        u = unit(j)
        return 'sot' if u is None else ('eot' if u == 'eot' else u[0])

    def east(j):
        u = unit(j)
        return u not in (None, 'eot') and u[1]

    def picture(j):
        u = unit(j)
        return u not in (None, 'eot') and u[2]

    return rule(k, at, east, picture)


class Machine:
    def __init__(self, symbols):
        self.symbols = symbols
        self.index = {s: i for i, s in enumerate(symbols)}
        self.letter = self.index[LETTER]
        self.states = {}
        self.hist = []
        self.next = []
        self.act = []
        self.rows = {}
        self.row_list = []
        start = self.state_of([])
        queue = deque([start])
        done = set()
        while queue:
            s = queue.popleft()
            if s in done:
                continue
            done.add(s)
            hist = self.hist[s]
            nxt = []
            act = []
            for sym in symbols:
                if sym[0] in ('CM', 'ZWJ'):
                    if hist and hist[-1][0] not in NO_MARKS:
                        nxt.append(s)
                        act.append('×')
                        continue
                    sym = LETTER
                t = self.state_of(hist + [sym])
                nxt.append(t)
                act.append(self.action(hist, sym) if hist else '×')
                queue.append(t)
            self.next[s] = nxt
            self.act[s] = act

    def state_of(self, hist):
        key = summary(hist)
        if key not in self.states:
            self.states[key] = len(self.hist)
            self.hist.append(hist)
            self.next.append(None)
            self.act.append(None)
        return self.states[key]

    def action(self, hist, b, look=()):
        try:
            return decide(hist, b, list(look))
        except Need:
            pass
        row = []
        for sym in self.symbols + ['eot']:
            u = sym
            if sym != 'eot' and sym[0] in ('CM', 'ZWJ'):
                u = LETTER
            row.append(self.action(hist, b, tuple(look) + (u,)))
        row = tuple(row)
        if all(x == row[0] for x in row):
            return row[0]
        if row not in self.rows:
            self.rows[row] = len(self.row_list)
            self.row_list.append(row)
        return ('look', self.rows[row])

    def walk(self, syms):
        """The breaks of a text, as the module finds them."""
        n = len(syms)
        out = ['×'] * n
        s = 0
        zwj = False
        for i, sym in enumerate(syms):
            c = self.index[sym]
            a = self.act[s][c]
            t = self.next[s][c]
            if isinstance(a, tuple):
                a = self.looked(a, t, syms, i + 1)
            if i > 0:
                out[i - 1] = '×' if zwj and a == '÷' else a
            zwj = sym[0] == 'ZWJ'
            s = t
        if n:
            out[n - 1] = '!'
        return out

    def looked(self, a, t, syms, j):
        """The action of a row for the units after the unit that ends before
        the symbol j. t is the state after that unit."""
        while isinstance(a, tuple):
            while j < len(syms) and syms[j][0] in ('CM', 'ZWJ') and self.next[t][self.index[syms[j]]] == t:
                j += 1
            if j >= len(syms):
                a = self.row_list[a[1]][len(self.symbols)]
                break
            c = self.index[syms[j]]
            a = self.row_list[a[1]][c]
            t = self.next[t][c]
            j += 1
        return a


def walked_test(m, data, text):
    """The count of the cases of LineBreakTest.txt, and the count of those
    whose breaks are not those of the tables."""
    total = 0
    wrong = 0
    for line in text.split('\n'):
        body = line.split('#')[0].strip()
        if not body:
            continue
        parts = body.split()
        cps = [int(x, 16) for x in parts[1::2]]
        want = [x == '×' for x in parts[2::2]]
        got = [x == '×' for x in m.walk([data.symbol(cp) for cp in cps])]
        total += 1
        wrong += got != want
    return total, wrong


def checked(m, symbols):
    """The count of random texts whose breaks from the tables are not those
    of the rules."""
    rng = random.Random(7)
    often = ('SP', 'QU', 'QU_PI', 'QU_PF', 'NU', 'IS', 'SY', 'CL', 'CP', 'OP', 'HY', 'HH', 'PR', 'PO', 'CM', 'ZWJ', 'ZW', 'RI',
             'AK', 'AS', 'VI', 'VF', 'DC', 'AL', 'HL', 'B2', 'NS', 'GL', 'EM', 'EB', 'ID', 'CB', 'BK', 'CR', 'LF')
    common = [s for s in symbols if s[0] in often]
    bad = 0
    for it in range(CHECKS):
        pool = symbols if it % 3 == 0 else common
        syms = [rng.choice(pool) for _ in range(rng.randint(1, 12))]
        bad += breaks_of(syms) != m.walk(syms)
    return bad


def numbers(values, indent='  ', wide=24):
    lines = []
    for i in range(0, len(values), wide):
        lines.append(indent + ', '.join(str(v) for v in values[i:i + wide]) + ',')
    return '\n'.join(lines)


def code(action):
    if isinstance(action, tuple):
        return 3 + action[1]
    return {'×': 0, '÷': 1, '!': 2}[action]


def name_of(sym):
    return sym[0] + (' East Asian' if sym[1] else '') + (' reserved picture' if sym[2] else '')


def main():
    args = sys.argv[1:]
    if not args or len(args) not in (1, 3) or len(args) == 3 and args[1] != '--ucd':
        sys.exit('usage: %s VERSION [--ucd DIR]' % os.path.basename(sys.argv[0]))
    version = args[0]
    ucd_dir = args[2] if len(args) == 3 else ''

    def read(name):
        if ucd_dir:
            return (Path(ucd_dir) / os.path.basename(name)).read_text(encoding='utf-8')
        with urllib.request.urlopen('https://www.unicode.org/Public/%s/ucd/%s' % (version, name)) as r:
            return r.read().decode('utf-8')

    data = Data(read)
    of = [data.symbol(cp) for cp in range(MAX)]
    symbols = sorted(set(of))
    m = Machine(symbols)
    total, wrong = walked_test(m, data, read('auxiliary/LineBreakTest.txt'))
    bad = checked(m, symbols)
    if wrong or bad:
        sys.exit('%d of %d cases of LineBreakTest.txt and %d of %d random texts have a break that is not correct' % (wrong, total, bad, CHECKS))

    count = len(symbols)
    states = len(m.hist)
    mark, joiner = m.index[('CM', False, False)], m.index[('ZWJ', False, False)]
    # The states after a ZWJ: LB8a permits no break there.
    nxt = []
    act = []
    for s in range(states):
        for c in range(count):
            nxt.append(m.next[s][c] + (states if c == joiner else 0))
            act.append(code(m.act[s][c]))
    for s in range(states):
        for c in range(count):
            nxt.append(m.next[s][c] + (states if c == joiner else 0))
            act.append(0)
    # For an ASCII character, one byte gives the next state, and tells if
    # the action is not 0.
    ascii_next = []
    for s in range(states * 2):
        for c in range(128):
            sym = m.index[of[c]]
            ascii_next.append(nxt[s * count + sym] | (128 if act[s * count + sym] else 0))
    look = []
    for row in m.row_list:
        look.extend(code(a) for a in row)
    # The symbol of each code point: a block of 256 code points for each
    # different block, and the block of each page.
    blocks = {}
    block_list = []
    pages = []
    for page in range(MAX >> 8):
        block = tuple(m.index[s] for s in of[page << 8:(page + 1) << 8])
        if block not in blocks:
            blocks[block] = len(block_list)
            block_list.append(block)
        pages.append(blocks[block])
    assert states * 2 <= 256 and len(block_list) <= 256 and 3 + len(m.row_list) <= 256
    assert all(v & 127 < states for v in ascii_next) and states <= 128

    out = ['// Generated by scripts/gen-linebreak-table.py from the Unicode Character Database',
           '// %s -- do not edit by hand.' % version,
           '//',
           '// The tables of the Unicode Line Breaking Algorithm. The script has the rules',
           '// of the standard, and it tells how it makes the tables from them.',
           '',
           '// The count of the symbols. A symbol is the class of a code point with the',
           '// properties that the rules read:']
    line = '//'
    for i, sym in enumerate(symbols):
        word = ' %d %s%s' % (i, name_of(sym), '.' if i == count - 1 else ',')
        if len(line) + len(word) > 78:
            out.append(line)
            line = '//'
        line += word
    out.append(line)
    out += ['pub const SYMBOLS: i32 = %d;' % count,
            '',
            '// The count of the states. The state `s + STATES` is the state `s` after a',
            '// zero width joiner.',
            'pub const STATES: i32 = %d;' % states,
            '',
            '// The symbol of a combining mark.',
            'pub const MARK: i32 = %d;' % mark,
            '',
            '// The symbol of a zero width joiner.',
            'pub const JOINER: i32 = %d;' % joiner,
            '',
            '// The block of each page of 256 code points.',
            'pub const PAGES: u8[] = [', numbers(pages), '];',
            '',
            '// The symbol of each code point of each block. The block 0 is the page 0.',
            'pub const BLOCKS: u8[] = [', numbers([v for b in block_list for v in b]), '];',
            '',
            '// The state after the symbol `c` in the state `s`, at `s * SYMBOLS + c`.',
            'pub const NEXT: u8[] = [', numbers(nxt), '];',
            '',
            '// The action before the symbol `c` in the state `s`: 0 for no break, 1 for a',
            '// break, 2 for a mandatory break, and 3 plus a row of `LOOK` when the action',
            '// is different for different units after the symbol.',
            'pub const ACTION: u8[] = [', numbers(act), '];',
            '',
            '// The symbol of an ASCII character, and `SYMBOLS` for each other byte.',
            'pub const BYTES: u8[] = [', numbers([m.index[of[c]] if c < 128 else count for c in range(256)]), '];',
            '',
            '// For the ASCII character `c` in the state `s`, at `s * 128 + c`: the next',
            '// state, plus 128 when the action is not 0.',
            'pub const ASCII: u8[] = [', numbers(ascii_next), '];',
            '',
            '// The action for the symbol `c` of the next unit in the row `r`, at',
            '// `r * (SYMBOLS + 1) + c`. The symbol `SYMBOLS` is the end of the text. A',
            '// value from 3 is a row for the unit after the next unit.',
            'pub const LOOK: u8[] = [', numbers(look), '];',
            '']
    OUT.parent.mkdir(parents=True, exist_ok=True)
    OUT.write_text('\n'.join(out), encoding='utf-8')
    print('%d symbols, %d states, %d rows, %d blocks; %d cases and %d random texts agree with the rules' % (count, states, len(m.row_list), len(block_list), total, CHECKS))


if __name__ == '__main__':
    main()
