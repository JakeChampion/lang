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
		"ACTIVITY_TEXT": activityKeys.text, "ACTIVITY_SWITCHES": activityKeys.switches, "ACTIVITY_LISTS": activityKeys.lists,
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

// Each [[android.activity]] table parses into one entry of Activities, in
// order. A key that the table does not have, a key of the wrong form and a
// key that comes twice in one table are refused.
func TestActivityTables(t *testing.T) {
	m, err := Parse("[package]\nname = \"hi\"\n\n[android]\nlabel = \"Hi\"\n\n[[android.activity]]\nname = \"dev.fern.hi.Settings\"\nexported = true\nwallpaper_settings = true\n\n[[android.activity]]\nname = \"dev.fern.hi.Share\"\nlabel = \"Share\"\nexported = true\nactions = [\"android.intent.action.SEND\"]\ncategories = [\"android.intent.category.DEFAULT\", \"android.intent.category.BROWSABLE\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Activities) != 2 {
		t.Fatalf("got %d activities, want 2", len(m.Activities))
	}
	want := []map[string]string{
		{"name": "dev.fern.hi.Settings", "exported": "true", "wallpaper_settings": "true"},
		{"name": "dev.fern.hi.Share", "label": "Share", "exported": "true", "actions": "android.intent.action.SEND", "categories": "android.intent.category.DEFAULT,android.intent.category.BROWSABLE"},
	}
	for i, row := range want {
		if len(m.Activities[i]) != len(row) {
			t.Errorf("activity %d has the keys %v, want %v", i, m.Activities[i], row)
		}
		for k, v := range row {
			if m.Activities[i][k] != v {
				t.Errorf("Activities[%d][%q] = %q, want %q", i, k, m.Activities[i][k], v)
			}
		}
	}
	if m.Android["label"] != "Hi" {
		t.Errorf("the [android] table lost its label: %v", m.Android)
	}
	for _, tc := range []struct{ body, want string }{
		{"theme = \"dark\"\n", "[[android.activity]] theme: unknown key (supported: name, label, exported, wallpaper_settings, actions, categories)"},
		{"exported = \"yes\"\n", "[[android.activity]] exported: expected true or false"},
		{"actions = \"android.intent.action.SEND\"\n", "[[android.activity]] actions: expected an array"},
		{"name = \"a.B\"\nname = \"a.C\"\n", "duplicate key \"name\" in [[android.activity]]"},
	} {
		_, err := Parse("[package]\nname = \"hi\"\n\n[[android.activity]]\n" + tc.body)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: got %v, want %q", tc.body, err, tc.want)
		}
	}
	if _, err := Parse("[package]\nname = \"hi\"\n\n[[android.service]]\nname = \"a.B\"\n"); err == nil || !strings.Contains(err.Error(), "unknown section [[android.service]]") {
		t.Errorf("an unknown array of tables: %v", err)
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
