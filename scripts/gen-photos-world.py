#!/usr/bin/env python3
"""Writes examples/android/photos/assets/world.bin, the map of the gallery.

Usage: gen-photos-world.py DIR

DIR has these files of Natural Earth (public domain), from
https://naciscdn.org/naturalearth/:

    50m/physical/ne_50m_land.zip
    50m/physical/ne_50m_lakes.zip
    50m/cultural/ne_50m_admin_0_boundary_lines_land.zip
    10m/cultural/ne_10m_populated_places_simple.zip

The file has the letters FWM1 and then integers of 7 bits a byte, the lowest
first. A signed integer n is 2n, or -2n - 1 when it is negative. An angle is in
hundredths of a degree. The parts are the outlines of the land, the outlines
of the lakes, the borders, the countries and the cities:

    lines:     their count, and for each one the count of its points and the
               steps from point to point, the first from (0, 0)
    countries: their count and their names
    cities:    their count, the largest first, and for each one its longitude,
               its latitude, the rank of its population from 0 to 14, the
               number of its country and its name

A name is the count of its bytes and its UTF-8 bytes.
"""

from pathlib import Path
import struct
import sys
import zipfile

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "examples" / "android" / "photos" / "assets" / "world.bin"

# The largest distance in degrees of a point that goes from its line.
TOLERANCE = 0.015
# The smallest side in degrees of an outline that stays.
SMALLEST = 0.03
# The largest rank of a lake that stays.
LAKES = 2


def number(n):
    out = bytearray()
    while n > 127:
        out.append(n & 127 | 128)
        n >>= 7
    out.append(n)
    return bytes(out)


def signed(n):
    return number(2 * n if n >= 0 else -2 * n - 1)


def text(s):
    raw = s.encode()
    return number(len(raw)) + raw


def member(directory, name, kind):
    with zipfile.ZipFile(Path(directory, name + ".zip")) as z:
        return z.read(f"{name}.{kind}")


def shapes(data):
    """The parts of each shape of a .shp file: lists of points."""
    at = 100
    while at < len(data):
        size = 2 * struct.unpack_from(">i", data, at + 4)[0]
        at += 8
        kind = struct.unpack_from("<i", data, at)[0]
        parts = []
        if kind == 1:
            parts = [[struct.unpack_from("<dd", data, at + 4)]]
        elif kind in (3, 5):
            count, points = struct.unpack_from("<ii", data, at + 36)
            starts = list(struct.unpack_from(f"<{count}i", data, at + 44)) + [points]
            values = struct.unpack_from(f"<{2 * points}d", data, at + 44 + 4 * count)
            xy = list(zip(values[::2], values[1::2]))
            parts = [xy[a:b] for a, b in zip(starts, starts[1:])]
        yield parts
        at += size


def table(data):
    """The rows of a .dbf file, as dictionaries of text."""
    count, head, size = struct.unpack_from("<IHH", data, 4)
    fields = []
    at = 32
    while data[at] != 13:
        fields.append((data[at:at + 11].split(b"\0")[0].decode(), data[at + 16]))
        at += 32
    for k in range(count):
        at = head + k * size + 1
        row = {}
        for name, width in fields:
            row[name] = data[at:at + width].decode().strip(" \0")
            at += width
        yield row


def distance(p, a, b):
    """The distance of the point p from the line from a to b."""
    dx, dy = b[0] - a[0], b[1] - a[1]
    length = dx * dx + dy * dy
    t = 0 if length == 0 else max(0, min(1, ((p[0] - a[0]) * dx + (p[1] - a[1]) * dy) / length))
    return ((p[0] - a[0] - t * dx) ** 2 + (p[1] - a[1] - t * dy) ** 2) ** 0.5


def simple(points):
    """The points without those that are near the line of the others: the
    method of Douglas and Peucker."""
    keep = {0, len(points) - 1}
    work = [(0, len(points) - 1)]
    while work:
        a, b = work.pop()
        most, at = TOLERANCE, None
        for k in range(a + 1, b):
            d = distance(points[k], points[a], points[b])
            if d > most:
                most, at = d, k
        if at is not None:
            keep.add(at)
            work += [(a, at), (at, b)]
    return [points[k] for k in sorted(keep)]


def simple_ring(points):
    """The ring without its last point, which is its first one again."""
    far = max(range(len(points)), key=lambda k: distance(points[k], points[0], points[0]))
    return (simple(points[:far + 1]) + simple(points[far:])[1:])[:-1]


def steps(lines):
    out = []
    for points in lines:
        x = y = 0
        body = []
        for px, py in points:
            qx, qy = round(px * 100), round(py * 100)
            if body and (qx, qy) == (x, y):
                continue
            body.append(signed(qx - x) + signed(qy - y))
            x, y = qx, qy
        if len(body) > 1:
            out.append(number(len(body)) + b"".join(body))
    return number(len(out)) + b"".join(out)


def large(points):
    xs, ys = zip(*points)
    return max(max(xs) - min(xs), max(ys) - min(ys)) >= SMALLEST


def rings(directory, name, good=lambda row: True):
    rows = table(member(directory, name, "dbf"))
    return [simple_ring(p) for row, parts in zip(rows, shapes(member(directory, name, "shp"))) if good(row)
            for p in parts if large(p)]


def cities(directory):
    name = "ne_10m_populated_places_simple"
    rows = []
    for row, parts in zip(table(member(directory, name, "dbf")), shapes(member(directory, name, "shp"))):
        x, y = parts[0][0]
        rows.append((-int(float(row["pop_max"])), row["name"], round(x * 100), round(y * 100), int(row["rank_max"]), row["adm0name"]))
    rows.sort()
    lands = sorted({row[5] for row in rows})
    out = [number(len(lands))] + [text(land) for land in lands] + [number(len(rows))]
    for _, city, x, y, rank, land in rows:
        out.append(signed(x) + signed(y) + number(rank) + number(lands.index(land)) + text(city))
    return b"".join(out)


def main(directory):
    borders = shapes(member(directory, "ne_50m_admin_0_boundary_lines_land", "shp"))
    parts = [
        steps(rings(directory, "ne_50m_land")),
        steps(rings(directory, "ne_50m_lakes", lambda row: int(row["scalerank"]) <= LAKES)),
        steps([simple(points) for parts in borders for points in parts]),
        cities(directory),
    ]
    OUT.parent.mkdir(exist_ok=True)
    OUT.write_bytes(b"FWM1" + b"".join(parts))
    print([len(p) for p in parts])


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    main(sys.argv[1])
