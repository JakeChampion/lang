package e2ecompiler

import (
	"encoding/base64"
	"strings"
	"testing"
)

// The target here feeds hostile bytes to the readers of the tiles of a map in
// the standard library, through tests/fuzz/stdparse.fern. The driver reads the
// input as a vector tile and as an archive, and then the first tiles of the
// archive. It cuts each shape into triangles.

// tilesArchive is a PMTiles archive with four vector tiles, from the packages
// pmtiles and mapbox-vector-tile of Python.
const tilesArchive = "" +
	"UE1UaWxlcwN/AAAAAAAAACMAAAAAAAAAogAAAAAAAAAWAAAAAAAAALgAAAAAAAAAAAAAAAAAAAC4AAAAAAAAANQBAAAAAAAABAAA" +
	"AAAAAAAEAAAAAAAAAAMAAAAAAAAAAQICAQACAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAB+LCAAAAAAAAv9jYWBk4mEEgjlQyMgw" +
	"l5EBAO41qg8WAAAAH4sIAAAAAAAC/6uuBQBDv6ajAgAAAB+LCAAAAAAAAv+TCuBiyUnMSxFSE2JhYGBklGBWkuEUEZG6o8fAcITl" +
	"tt4MLX7OP0z3taUYUlIYGJL5pViTcxKLi6UYE5XYuFjK8/NTlDglGcDgh71Gg0IFk5QDF2OeEL8QG8g4JiYJRiVmTgZOKZa8xNxU" +
	"KcYiKcZkJQ4utjctc97M2qHErfD3PxQwKjFZMIJNAABkIFkIlAAAAB+LCAAAAAAAAv+TCuBiyUnMSxFSE2JhYGBklGBWkuEUEZG6" +
	"o8fAcIzltt40LX7OP0z3taUYUlIYGJL5pViTcxKLi6UYE5XYuFjK8/NTlDglGcDgh71Gg0IFk5QDF2OeEL8QG8g4JiYJRiVmTiZO" +
	"KZa8xNxUKcYiKcZkJQ4utjctc97M2qHErfD3PxQwKjFZMIJNAACxrTQHlAAAAB+LCAAAAAAAAv+TCuBiyUnMSxFSE2JhYGBklGBW" +
	"kuEUEZG6o8fAcIrltt4kLX7OP0z3taUYUlIYGJL5pViTcxKLi6UYE5XYuFjK8/NTlDglGcDgh71Gg0IFk5QDF2OeEL8QG8g4JiYJ" +
	"RiVmTjZOKZa8xNxUKcYiKcZkJQ4utjctc97M2qHErfD3PxQwKjFZMIJNAABVjPtflAAAAA=="

func tilesSeeds(tb testing.TB) [][]byte {
	archive, err := base64.StdEncoding.DecodeString(tilesArchive)
	if err != nil {
		tb.Fatal(err)
	}
	line := []byte{26, 17, 120, 2, 10, 1, 97, 18, 10, 24, 2, 34, 6, 9, 4, 6, 10, 6, 0}
	// A ring with coordinates of 2^31, and a hole with no point.
	far := []byte{26, 29, 120, 2, 10, 1, 97, 18, 22, 24, 3, 34, 18, 9, 253, 255, 255, 255, 15, 0, 26, 254, 255, 255, 255, 15, 2, 2, 1, 1, 4, 15}
	hole := []byte{26, 27, 120, 2, 10, 1, 97, 18, 20, 24, 3, 34, 16, 9, 0, 0, 26, 20, 0, 0, 20, 19, 0, 15, 9, 0, 0, 15, 15, 7}
	seeds := [][]byte{archive, line, far, hole, {}, archive[:127], line[:10]}
	return append(append(seeds, damaged(archive)...), damaged(line)...)
}

// tilesHolds refuses the summary of a line, a ring or a triangle outside its
// points.
func tilesHolds(r readerRun) string {
	if strings.HasSuffix(r.summary, " false") {
		return "a part of a shape is not in its points: " + r.summary
	}
	return ""
}

// FuzzSelfHostStdTiles feeds hostile bytes to the readers of map tiles.
func FuzzSelfHostStdTiles(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdTilesSeeds runs each seed in a plain test run. The archive
// must give its four tiles.
func TestSelfHostStdTilesSeeds(t *testing.T) {
	bin := fuzzStdParse(t)
	for i, in := range tilesSeeds(t) {
		summary := runStdReader(t, bin, "tiles", in)
		if !strings.HasPrefix(summary, "tiles ") {
			t.Errorf("seed %d: the summary is %q", i, summary)
		}
		if fault := tilesHolds(readerRun{reader: "tiles", input: in, summary: summary}); fault != "" {
			t.Errorf("seed %d: %s", i, fault)
		}
	}
	const want = "tiles 8 layers, 8 features, 36 points true"
	if summary := runStdReader(t, bin, "tiles", tilesSeeds(t)[0]); summary != want {
		t.Errorf("the archive gives %q, want %q", summary, want)
	}
}
