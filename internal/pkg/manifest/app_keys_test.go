package manifest

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The [android] and [macos] keys of this parser and of
// compiler/fern_toml.fern are one list: a key that one of them takes and the
// other refuses breaks fern -apk, fern -app or the pre-push hook.
func TestAppKeysMatchCompiler(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "compiler", "fern_toml.fern"))
	if err != nil {
		t.Fatal(err)
	}
	lists := map[string][]string{
		"ANDROID_TEXT": androidKeys.text, "ANDROID_SWITCHES": androidKeys.switches, "ANDROID_LISTS": androidKeys.lists, "ANDROID_NUMBERS": androidKeys.numbers,
		"MACOS_TEXT": macosKeys.text, "MACOS_SWITCHES": macosKeys.switches, "MACOS_LISTS": macosKeys.lists,
	}
	for name, want := range lists {
		m := regexp.MustCompile(`const ` + name + `: string\[\] = \[([^\]]*)\];`).FindSubmatch(raw)
		if m == nil {
			t.Fatalf("compiler/fern_toml.fern has no %s", name)
		}
		var got []string
		for _, item := range strings.Split(string(m[1]), ",") {
			got = append(got, strings.Trim(strings.TrimSpace(item), `"`))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: the compiler lists %v, this parser %v", name, got, want)
		}
	}
	_, err = androidKeys.value("colour", `"red"`)
	if err == nil || !strings.Contains(err.Error(), "package, label, icon, banner, tile_icon, key, version_name, category, min_sdk, version_code, home, tv, pip, compress, cleartext, backup, debuggable, permissions, assets, dex, widget, features, usb") {
		t.Errorf("the refusal of an unknown key does not list the keys: %v", err)
	}
	_, err = macosKeys.value("colour", `"red"`)
	if err == nil || !strings.Contains(err.Error(), "id, name, version, build, local_network, cert, key, agent, hardened, resources, entitlements") {
		t.Errorf("the refusal of an unknown key does not list the keys: %v", err)
	}
}

// A [macos] table parses into Macos, and a key of the wrong form is refused.
func TestMacosTable(t *testing.T) {
	m, err := Parse("[package]\nname = \"hi\"\n\n[macos]\nid = \"dev.fern.hi\"\nagent = true\nresources = [\"a.txt\", \"b.png\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"id": "dev.fern.hi", "agent": "true", "resources": "a.txt,b.png"}
	for k, v := range want {
		if m.Macos[k] != v {
			t.Errorf("Macos[%q] = %q, want %q", k, m.Macos[k], v)
		}
	}
	_, err = Parse("[package]\nname = \"hi\"\n\n[macos]\nagent = \"yes\"\n")
	if err == nil || !strings.Contains(err.Error(), "[macos] agent: expected true or false") {
		t.Errorf("a string for a switch: %v", err)
	}
}
