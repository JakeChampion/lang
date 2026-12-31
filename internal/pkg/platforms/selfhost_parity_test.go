package platforms

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const selfHostPlatformsSrc = "../../../compiler/platforms.fern"

func readSelfHostPlatforms(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(selfHostPlatformsSrc)
	if err != nil {
		t.Fatalf("reading %s: %v", selfHostPlatformsSrc, err)
	}
	return string(b)
}

func fernStringList(body string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return out
}

func TestSelfHostGatedBuiltinsMatch(t *testing.T) {
	src := readSelfHostPlatforms(t)
	gateRe := regexp.MustCompile(`Gate\s*\{\s*builtin:\s*"([^"]+)",\s*capability:\s*"([^"]+)"\s*\}`)
	found := map[string]string{}
	for _, m := range gateRe.FindAllStringSubmatch(src, -1) {
		if prev, dup := found[m[1]]; dup {
			t.Errorf("self-host gates %q twice (%q then %q)", m[1], prev, m[2])
		}
		found[m[1]] = m[2]
	}
	if len(found) == 0 {
		t.Fatalf("no Gate literals found in %s — the extraction pattern has gone stale, which would make this test vacuous", selfHostPlatformsSrc)
	}
	for builtin, capability := range gatedBuiltins {
		got, ok := found[builtin]
		if !ok {
			t.Errorf("builtin %q is gated on `%s` here but unclassified in the self-host — add a Gate for it in %s",
				builtin, capability, selfHostPlatformsSrc)
			continue
		}
		if got != capability {
			t.Errorf("builtin %q: gated on `%s` here, `%s` in the self-host", builtin, capability, got)
		}
	}
	for builtin, capability := range found {
		if _, ok := gatedBuiltins[builtin]; !ok {
			t.Errorf("the self-host gates %q on `%s`, which is ungated here", builtin, capability)
		}
	}
}

func TestSelfHostCoreBuiltinsMatch(t *testing.T) {
	src := readSelfHostPlatforms(t)
	body := regexp.MustCompile(`(?s)core_builtins\(\): string\[\] \{\s*return \[(.*?)\];`).FindStringSubmatch(src)
	if body == nil {
		t.Fatalf("no core_builtins() list found in %s", selfHostPlatformsSrc)
	}
	found := map[string]bool{}
	for _, name := range fernStringList(body[1]) {
		found[name] = true
	}
	for name := range coreBuiltins {
		if !found[name] {
			t.Errorf("builtin %q is core here but not in the self-host's core_builtins()", name)
		}
	}
	for name := range found {
		if !coreBuiltins[name] {
			t.Errorf("the self-host calls %q core, which is not core here", name)
		}
	}
}

func TestSelfHostCapabilityProfilesMatch(t *testing.T) {
	src := readSelfHostPlatforms(t)
	profRe := regexp.MustCompile(`(?s)if profile == "([a-z-]+)" \{.*?return \[(.*?)\];`)
	found := map[string][]string{}
	for _, m := range profRe.FindAllStringSubmatch(src, -1) {
		found[m[1]] = fernStringList(m[2])
	}
	if len(found) == 0 {
		t.Fatalf("no capability profiles found in %s", selfHostPlatformsSrc)
	}
	for name, want := range capabilityProfiles {
		got, ok := found[name]
		if !ok {
			if len(want) == 0 {
				continue
			}
			t.Errorf("profile %q is missing from the self-host's capability_profile()", name)
			continue
		}
		if !slices.Equal(want, got) {
			t.Errorf("profile %q: native grants [%s], the self-host grants [%s]",
				name, strings.Join(want, " "), strings.Join(got, " "))
		}
	}
	for name := range found {
		if _, ok := capabilityProfiles[name]; !ok {
			t.Errorf("the self-host declares profile %q, which does not exist here", name)
		}
	}
}

// selfHostArms reads the match arms of one function of the self-host: each
// variant, and the text to the right of its arrow.
func selfHostArms(t *testing.T, fn string) map[string]string {
	t.Helper()
	body := regexp.MustCompile(`(?s)\nfunction ` + fn + `\(.*?\n\}`).FindString(strings.ReplaceAll(readSelfHostPlatforms(t), "\npub function ", "\nfunction "))
	arms := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^    ([A-Z][\w |\n]*) => (.*),$`).FindAllStringSubmatch(body, -1) {
		for _, variant := range strings.Split(m[1], "|") {
			arms[strings.TrimSpace(variant)] = m[2]
		}
	}
	if len(arms) == 0 {
		t.Fatalf("no match arms of %s() found in %s: the extraction pattern has gone stale", fn, selfHostPlatformsSrc)
	}
	return arms
}

func TestSelfHostTargetNamesMatch(t *testing.T) {
	list := regexp.MustCompile(`(?s)pub function targets\(\): Target\[\] \{\s*return \[(.*?)\];`).FindStringSubmatch(readSelfHostPlatforms(t))
	if list == nil {
		t.Fatalf("no targets() list found in %s: the extraction pattern has gone stale", selfHostPlatformsSrc)
	}
	names := selfHostArms(t, "name")
	var got []string
	for _, variant := range regexp.MustCompile(`\w+`).FindAllString(list[1], -1) {
		got = append(got, strings.Trim(names[variant], `"`))
	}
	// `fern -targets` prints the targets in this order.
	if want := Targets(); !slices.Equal(got, want) {
		t.Errorf("the self-host's targets() is %v, want %v", got, want)
	}
}

func TestSelfHostListingMatches(t *testing.T) {
	names, descs, kinds := selfHostArms(t, "name"), selfHostArms(t, "description"), selfHostArms(t, "handler_kinds")
	hosts, hostNames := selfHostArms(t, "host"), selfHostArms(t, "host_name")
	isas, isaNames := selfHostArms(t, "isa"), selfHostArms(t, "isa_name")
	shapes := selfHostArms(t, "entry_shape")
	entries := map[EntryShape]string{EntryProcess: "ProcessEntry", EntryExports: "ExportsEntry", EntryReset: "ResetEntry"}
	if len(names) != len(Targets()) {
		t.Fatalf("name() has %d targets, want %d", len(names), len(Targets()))
	}
	for variant, quoted := range names {
		name := strings.Trim(quoted, `"`)
		d := ForTarget(name)
		if descs[variant] != strconv.Quote(d.Description) {
			t.Errorf("target %q: description here %q, in the self-host %s", name, d.Description, descs[variant])
		}
		host := hosts[variant]
		if hostNames[host] != strconv.Quote(d.Environment) {
			t.Errorf("target %q: environment here %q, in the self-host %s", name, d.Environment, hostNames[host])
		}
		if isaNames[isas[variant]] != strconv.Quote(d.ISA) {
			t.Errorf("target %q: ISA here %q, in the self-host %s", name, d.ISA, isaNames[isas[variant]])
		}
		if got := fernStringList(kinds[host]); !slices.Equal(d.HandlerKinds, got) {
			t.Errorf("target %q: handler kinds here %v, in the self-host %v", name, d.HandlerKinds, got)
		}
		if shapes[host] != entries[d.Entry.OrDefault()] {
			t.Errorf("target %q: entry shape here %q, in the self-host %s", name, d.Entry, shapes[host])
		}
	}
}

func TestSelfHostProvidersMatch(t *testing.T) {
	src := readSelfHostPlatforms(t)
	list := regexp.MustCompile(`(?s)pub function providable\(\): string\[\] \{\s*return \[(.*?)\];`).FindStringSubmatch(src)
	if list == nil {
		t.Fatalf("no providable() found in %s — the extraction pattern has gone stale", selfHostPlatformsSrc)
	}
	found := map[string]string{}
	for _, capability := range fernStringList(list[1]) {
		sig := regexp.MustCompile(`if capability == "` + regexp.QuoteMeta(capability) + `" \{\s*return "([^"]+)";`).FindStringSubmatch(src)
		if sig == nil {
			t.Errorf("the self-host provides %q with no provider_signature", capability)
			continue
		}
		found[capability] = sig[1]
	}
	if !maps.Equal(found, providerSignatures) {
		t.Errorf("provider signatures here %v, in the self-host %v", providerSignatures, found)
	}
}
