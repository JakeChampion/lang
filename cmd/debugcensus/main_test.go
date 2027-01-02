package main

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestStatementsHaveTheNamesInTheirScope(t *testing.T) {
	prog, err := parser.Parse(`function f(a: i32, p: Option[i32]): i32 {
  let b = a;
  if b > 1 {
    let c = b;
    return c;
  }
  match p {
    Some(v) => {
      return v;
    },
    None => {},
  }
  let (d, _) = (b, 2);
  for i in 0..d {
    print(i);
  }
  d
}
`)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int]string{}
	for _, st := range statements(prog.Funcs[0]) {
		names := strings.Join(st.scope, " ")
		if len(names) >= len(got[st.line]) {
			got[st.line] = names
		}
	}
	for line, want := range map[int]string{
		2: "a p", 3: "a p b", 4: "a p b", 5: "a p b c", 7: "a p b",
		9: "a p b v", 13: "a p b", 14: "a p b d", 15: "a p b d i", 17: "a p b d",
	} {
		if got[line] != want {
			t.Errorf("line %d has %q in scope, want %q", line, got[line], want)
		}
	}
	if len(got) != 10 {
		t.Errorf("statements start on %d lines, want 10: %v", len(got), got)
	}
}

func TestLocationRangesSkipsAnEmptyExpression(t *testing.T) {
	var loc []byte
	entry := func(lo, hi uint64, expr ...byte) {
		loc = binary.LittleEndian.AppendUint64(loc, lo)
		loc = binary.LittleEndian.AppendUint64(loc, hi)
		if lo != 0 || hi != 0 {
			loc = binary.LittleEndian.AppendUint16(loc, uint16(len(expr)))
			loc = append(loc, expr...)
		}
	}
	entry(4, 8, 0x50)
	entry(8, 12)
	entry(12, 16, 0x50, 0x93, 8)
	entry(0, 0)
	got, err := locationRanges(loc, 0, 100, binary.LittleEndian)
	if want := "[[104 108] [112 116]]"; err != nil || fmt.Sprint(got) != want {
		t.Errorf("got %v, %v, want %s", got, err, want)
	}
	if _, err := locationRanges(loc[:20], 0, 0, binary.LittleEndian); err == nil {
		t.Error("a list with no end gives no error")
	}
}

func TestShareRoundsUp(t *testing.T) {
	for _, tc := range [][3]int{{0, 7, 0}, {1, 3, 3334}, {7, 7, 10000}, {1, 100000, 1}} {
		if got := share(tc[0], tc[1]); got != tc[2] {
			t.Errorf("share(%d, %d) = %d, want %d", tc[0], tc[1], got, tc[2])
		}
	}
}
