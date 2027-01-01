#!/usr/bin/env python3
"""Makes world.pmtiles and places.txt of examples/android/map/assets.

The data is Natural Earth, which is in the public domain (https://www.naturalearthdata.com).
Give the directory with these archives of https://naciscdn.org/naturalearth:

    50m/physical/ne_50m_land.zip
    50m/physical/ne_50m_lakes.zip
    50m/physical/ne_50m_rivers_lake_centerlines.zip
    50m/cultural/ne_50m_admin_0_boundary_lines_land.zip
    50m/cultural/ne_50m_admin_0_countries.zip
    10m/cultural/ne_10m_populated_places.zip

It needs the packages shapely, pmtiles and mapbox-vector-tile.

The layers and the attributes have the names of the basemap of Protomaps, so
the app draws the two with one style.

Each line of places.txt is a country or a town: its name, its latitude, its
longitude, its zoom, its rank, its country, and its names in each language with
no case and no marks. A tab is between two fields, and a semicolon between two
names. The places with the most people are first.
"""

import collections
import gzip
import math
import pathlib
import struct
import sys
import unicodedata
import zipfile

import mapbox_vector_tile
from pmtiles.tile import Compression, TileType, zxy_to_tileid
from pmtiles.writer import Writer
from shapely import STRtree, make_valid, set_precision
from shapely.affinity import affine_transform
from shapely.geometry import MultiLineString, MultiPolygon, Point, Polygon, box
from shapely.ops import unary_union

ROOT = pathlib.Path(__file__).resolve().parent.parent
ASSETS = ROOT / "examples/android/map/assets"
OUT = ASSETS / "world.pmtiles"

MAX_ZOOM = 5
EXTENT = 4096
# The units outside a tile that its shapes keep, for the width of their lines.
BUFFER = 64
# The size of a detail that a tile does not keep, in its units.
DETAIL = 3
LANGUAGES = (
    "AR BN DE EN ES FA FR EL HE HI HU ID IT JA KO NL PL PT RU SV TR UK UR VI ZH"
).split()
# A search also takes a name in the traditional characters of Chinese.
SEARCHED = [*LANGUAGES, "ZHT"]


def part(path, suffix):
    with zipfile.ZipFile(path) as z:
        name = next(n for n in z.namelist() if n.endswith(suffix))
        return z.read(name)


def rows(path):
    """The attributes of each record of the dBase file."""
    data = part(path, ".dbf")
    count, head, size = struct.unpack("<IHH", data[4:12])
    fields, at = [], 1
    for i in range(32, head - 1, 32):
        name = data[i : i + 11].split(b"\0")[0].decode()
        fields.append((name, at, data[i + 16]))
        at += data[i + 16]
    for k in range(count):
        row = data[head + k * size : head + (k + 1) * size]
        yield {
            n: row[a : a + w].decode("utf-8", "replace").strip(" \0")
            for n, a, w in fields
        }


def shapes(path):
    """The rings or the lines of each record of the shapefile."""
    data = part(path, ".shp")
    at = 100
    while at < len(data):
        size = struct.unpack(">i", data[at + 4 : at + 8])[0] * 2
        body = data[at + 8 : at + 8 + size]
        at += 8 + size
        kind = struct.unpack("<i", body[:4])[0]
        if kind == 0:
            yield []
            continue
        if kind == 1:
            yield [[struct.unpack("<dd", body[4:20])]]
            continue
        parts, points = struct.unpack("<ii", body[36:44])
        starts = struct.unpack(f"<{parts}i", body[44 : 44 + 4 * parts]) + (points,)
        flat = struct.unpack(f"<{2 * points}d", body[44 + 4 * parts :][: 16 * points])
        xy = list(zip(flat[::2], flat[1::2]))
        yield [xy[starts[i] : starts[i + 1]] for i in range(parts)]


def place(x, y):
    """Longitude and latitude to the square of the web map, from 0 to 1."""
    y = max(-85.05112878, min(85.05112878, y))
    s = math.radians(y)
    return (x + 180) / 360, 0.5 - math.asinh(math.tan(s)) / (2 * math.pi)


def area(rings):
    """The polygon of a record. Outside rings turn to the right."""

    def turn(r):
        return sum(a[0] * b[1] - b[0] * a[1] for a, b in zip(r, r[1:]))

    flat = [[place(*p) for p in r] for r in rings]
    solid = [make_valid(Polygon(f)) for f, r in zip(flat, rings) if turn(r) < 0]
    holes = [make_valid(Polygon(f)) for f, r in zip(flat, rings) if turn(r) > 0]
    left = unary_union(solid).difference(unary_union(holes))
    return MultiPolygon(pieces(left, ("Polygon",)))


def pieces(shape, kinds):
    if shape.is_empty:
        return []
    if shape.geom_type in kinds:
        return [shape]
    return [p for g in getattr(shape, "geoms", []) for p in pieces(g, kinds)]


def names(row, main):
    out = {"name": row[main]}
    for code in LANGUAGES:
        text = row.get(f"NAME_{code}", "")
        if text and text != row[main]:
            out["name:" + code.lower()] = text
    return out


def source(src):
    """Each feature: layer, lowest zoom, shape and attributes."""
    for record in shapes(src / "ne_50m_land.zip"):
        yield "earth", 0, area(record), {"kind": "earth"}
    for row, record in zip(
        rows(src / "ne_50m_lakes.zip"), shapes(src / "ne_50m_lakes.zip")
    ):
        low = max(0, int(float(row["min_zoom"] or 0)) - 1)
        yield "water", low, area(record), {"kind": "lake"}
    path = src / "ne_50m_rivers_lake_centerlines.zip"
    for row, record in zip(rows(path), shapes(path)):
        line = MultiLineString([[place(*p) for p in r] for r in record if len(r) > 1])
        yield "water", max(2, int(float(row["min_zoom"] or 0))), line, {"kind": "river"}
    for record in shapes(src / "ne_50m_admin_0_boundary_lines_land.zip"):
        line = MultiLineString([[place(*p) for p in r] for r in record if len(r) > 1])
        yield "boundaries", 0, line, {"kind": "country"}
    for row in rows(src / "ne_50m_admin_0_countries.zip"):
        at = Point(place(float(row["LABEL_X"]), float(row["LABEL_Y"])))
        low = max(0, math.floor(float(row["MIN_LABEL"]) - 0.7))
        tags = {"kind": "country", "population_rank": int(row["POP_RANK"])}
        yield "places", low, at, {**names(row, "NAME_LONG"), **tags}
    for row in rows(src / "ne_10m_populated_places.zip"):
        at = Point(place(float(row["LONGITUDE"]), float(row["LATITUDE"])))
        low = max(2, math.floor(float(row["MIN_ZOOM"])))
        tags = {"kind": "locality", "population_rank": int(float(row["RANK_MAX"]))}
        if row["ADM0CAP"].startswith("1"):
            tags["capital"] = "yes"
        yield "places", low, at, {**names(row, "NAME"), **tags}


def folded(text):
    """The letters of a name with no case and no marks, as places.fern has
    them."""
    flat = unicodedata.normalize("NFD", text)
    return "".join(c.lower() for c in flat if unicodedata.category(c)[0] != "M")


def line(name, at, zoom, rank, country, others):
    keys = dict.fromkeys(folded(text) for text in (name, *others))
    keys.pop("", None)
    fields = [name, f"{at[1]:.4f}", f"{at[0]:.4f}", zoom, rank, country, ";".join(keys)]
    return "\t".join(str(f) for f in fields)


def places(src):
    """The lines of places.txt."""
    out = []
    for row in rows(src / "ne_50m_admin_0_countries.zip"):
        at = float(row["LABEL_X"]), float(row["LABEL_Y"])
        others = [row["NAME"], row["FORMAL_EN"]]
        others += [row.get(f"NAME_{c}", "") for c in SEARCHED]
        zoom = round(min(6.0, float(row["MIN_LABEL"]) + 2.0), 1)
        people = float(row["POP_EST"])
        text = line(row["NAME_LONG"], at, zoom, 20, "", others)
        out.append((1, people, text))
    for row in rows(src / "ne_10m_populated_places.zip"):
        at = float(row["LONGITUDE"]), float(row["LATITUDE"])
        others = [row["NAMEASCII"], *row["NAMEALT"].split("|")]
        others += [row[f"NAME_{c}"] for c in SEARCHED]
        people = float(row["POP_MAX"])
        rank = int(float(row["RANK_MAX"]))
        text = line(row["NAME"], at, 9, rank, row["ADM0NAME"], others)
        out.append((0, people, text))
    out.sort(key=lambda p: (-p[0], -p[1], p[2]))
    return [text for _, _, text in out]


def tile(items, z, x, y):
    """The bytes of a tile, or None when it has nothing."""
    size = EXTENT * (1 << z)
    move = [size, 0, 0, size, -x * EXTENT, -y * EXTENT]
    window = box(-BUFFER, -BUFFER, EXTENT + BUFFER, EXTENT + BUFFER)
    layers = collections.OrderedDict()
    for layer, shape, tags in items:
        g = affine_transform(shape, move)
        if g.geom_type == "Point":
            if 0 <= g.x < EXTENT and 0 <= g.y < EXTENT:
                layers.setdefault(layer, []).append((Point(round(g.x), round(g.y)), tags))
            continue
        solid = "Polygon" in g.geom_type
        g = g.simplify(DETAIL).intersection(window)
        for p in pieces(g, ("Polygon",) if solid else ("LineString",)):
            p = set_precision(p, 1.0)
            for q in pieces(p, ("Polygon",) if solid else ("LineString",)):
                if not solid or q.area >= 40:
                    layers.setdefault(layer, []).append((q, tags))
    if not layers:
        return None
    return mapbox_vector_tile.encode(
        [
            {
                "name": n,
                "features": [{"geometry": g, "properties": t} for g, t in fs],
            }
            for n, fs in layers.items()
        ],
        default_options={"y_coord_down": True, "extents": EXTENT},
    )


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    src = pathlib.Path(sys.argv[1])
    lines = places(src)
    (ASSETS / "places.txt").write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(f"{len(lines)} places")
    features = [f for f in source(src) if not f[2].is_empty]
    index = STRtree([f[2] for f in features])
    tiles = {}
    for z in range(MAX_ZOOM + 1):
        side = 1 / (1 << z)
        edge = side * BUFFER / EXTENT
        for x in range(1 << z):
            for y in range(1 << z):
                near = box(
                    x * side - edge, y * side - edge, (x + 1) * side + edge, (y + 1) * side + edge
                )
                items = [
                    (features[i][0], features[i][2], features[i][3])
                    for i in sorted(index.query(near))
                    if features[i][1] <= z
                ]
                data = tile(items, z, x, y)
                if data:
                    tiles[zxy_to_tileid(z, x, y)] = gzip.compress(data, 9, mtime=0)
    with open(OUT, "wb") as f:
        writer = Writer(f)
        for key in sorted(tiles):
            writer.write_tile(key, tiles[key])
        header = {
            "tile_type": TileType.MVT,
            "tile_compression": Compression.GZIP,
            "min_zoom": 0,
            "max_zoom": MAX_ZOOM,
            "min_lon_e7": -1800000000,
            "min_lat_e7": -850511287,
            "max_lon_e7": 1800000000,
            "max_lat_e7": 850511287,
            "center_zoom": 1,
            "center_lon_e7": 100000000,
            "center_lat_e7": 300000000,
        }
        writer.finalize(header, {"name": "World", "attribution": "Natural Earth"})
    print(f"{len(tiles)} tiles, {OUT.stat().st_size} bytes")


if __name__ == "__main__":
    main()
