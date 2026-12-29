package e2eharness

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type XattrBytesFixture struct {
	Source string
	Path   string
	Writes map[string]string
}

func MakeXattrBytesFixture(t *testing.T) XattrBytesFixture {
	t.Helper()
	seed := seedXattrBytesValue
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	link := filepath.Join(dir, "link")
	missing := filepath.Join(dir, "missing")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("file", link); err != nil {
		t.Fatal(err)
	}
	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
	}
	seed(t, path, "user.all", string(all))
	seed(t, path, "user.unicode", "é日本\x00tail")
	seed(t, path, "user.empty", "")
	bad := []string{"\x80", "\xff", "\xc0\x80", "\xc2", "\xe0\x80\x80", "\xe2\x82", "\xed\xa0\x80", "\xf0\x80\x80\x80", "\xf0\x9f\x98", "\xf4\x90\x80\x80", "\xf5\x80\x80\x80", "\xc2A", "good\x00\xff"}
	var source strings.Builder
	source.WriteString("import \"std/string\";\nimport \"std/xattr\";\nfunction main(): i32 {\n")
	step := 0
	check := func(body string) {
		step++
		fmt.Fprintf(&source, "  %s\n", strings.ReplaceAll(body, "FAIL", fmt.Sprint(step)))
	}
	for i, value := range bad {
		attr := fmt.Sprintf("user.bad%d", i)
		seed(t, path, attr, value)
		for _, follow := range []bool{true, false} {
			check(fmt.Sprintf("match (xattr.get(%q, %q, %t)) { Err(InvalidUtf8(p)) => { if (p != %q) { return FAIL; } }, _ => { return FAIL; } }", path, attr, follow, path))
			var literal strings.Builder
			literal.WriteByte('[')
			for j, b := range []byte(value) {
				if j > 0 {
					literal.WriteString(", ")
				}
				fmt.Fprintf(&literal, "%d as u8", b)
			}
			literal.WriteByte(']')
			check(fmt.Sprintf("match (xattr.get_bytes(%q, %q, %t)) { Ok(v) => { let want: u8[] = %s; if (v.len() != want.len()) { return FAIL; } let i: i32 = 0; while (i < v.len()) { if (v[i] != want[i]) { return FAIL; } i = i + 1; } }, Err(_) => { return FAIL; } }", path, attr, follow, literal.String()))
		}
	}
	for _, follow := range []bool{true, false} {
		check(fmt.Sprintf("match (xattr.get(%q, \"user.unicode\", %t)) { Ok(v) => { if (v != \"é日本\\x00tail\") { return FAIL; } }, Err(_) => { return FAIL; } }", path, follow))
		check(fmt.Sprintf("match (xattr.get(%q, \"user.empty\", %t)) { Ok(v) => { if (v.len() != 0) { return FAIL; } }, Err(_) => { return FAIL; } }", path, follow))
		check(fmt.Sprintf("match (xattr.get_bytes(%q, \"user.empty\", %t)) { Ok(v) => { if (v.len() != 0) { return FAIL; } }, Err(_) => { return FAIL; } }", path, follow))
		check(fmt.Sprintf("match (xattr.get_bytes(%q, \"user.all\", %t)) { Err(NotFound(p)) => { if (p != %q) { return FAIL; } }, _ => { return FAIL; } }", missing, follow, missing))
		check(fmt.Sprintf("match (xattr.get_bytes(%q, \"user.absent\", %t)) { Err(Other(p, _, _)) => { if (p != %q) { return FAIL; } }, _ => { return FAIL; } }", path, follow, path))
	}
	check(fmt.Sprintf("match (xattr.get_bytes(%q, \"user.all\", false)) { Err(_) => {}, Ok(_) => { return FAIL; } }", link))
	source.WriteString("  let retained: u8[] = [];\n")
	check(fmt.Sprintf("match (xattr.get_bytes(%q, \"user.all\", true)) { Ok(v) => { retained = v; }, Err(_) => { return FAIL; } }", link))
	check("if (retained.len() != 256) { return FAIL; } let i: i32 = 0; while (i < 256) { if (retained[i] != i as u8) { return FAIL; } i = i + 1; }")
	check(fmt.Sprintf("match (xattr.set_bytes(%q, \"user.rawset\", retained, true)) { Ok(_) => {}, Err(_) => { return FAIL; } }", link))
	check(fmt.Sprintf("match (xattr.set_bytes(%q, \"user.rawlset\", retained, false)) { Ok(_) => {}, Err(_) => { return FAIL; } }", path))
	check("if (retained[255] != 255 as u8 || retained[0] != 0 as u8) { return FAIL; } retained = [];")
	for _, follow := range []bool{true, false} {
		check(fmt.Sprintf("match (xattr.set_bytes(%q, %q, [], %t)) { Ok(_) => {}, Err(_) => { return FAIL; } }", path, fmt.Sprintf("user.follow_%t", follow), follow))
		check(fmt.Sprintf("match (xattr.set_bytes(%q, \"user.missing\", [255 as u8], %t)) { Err(NotFound(p)) => { if (p != %q) { return FAIL; } }, _ => { return FAIL; } }", missing, follow, missing))
	}
	check(fmt.Sprintf("match (xattr.set_bytes(%q, \"user.linkraw\", [255 as u8], false)) { Ok(_) => {}, Err(_) => {} } match (xattr.get_bytes(%q, \"user.linkraw\", true)) { Err(_) => {}, Ok(_) => { return FAIL; } }", link, path))
	source.WriteString("  return 0;\n}\n")
	return XattrBytesFixture{Source: source.String(), Path: path, Writes: map[string]string{"user.rawset": string(all), "user.rawlset": string(all), "user.follow_true": "", "user.follow_false": ""}}
}

func (fixture XattrBytesFixture) CheckWrites(t *testing.T) {
	t.Helper()
	for name, want := range fixture.Writes {
		if got, ok := readXattrBytesValue(t, fixture.Path, name); !ok || got != want {
			t.Errorf("host reads %s = %q (present %v), want %q", name, got, ok, want)
		}
	}
	if _, ok := readXattrBytesValue(t, fixture.Path, "user.linkraw"); ok {
		t.Error("a write without follow followed the symlink")
	}
}
