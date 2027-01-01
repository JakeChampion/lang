package e2ecompiler

import (
	"fmt"
	"strings"
	"testing"
)

// The events of a script for tests/fuzz/wireguard.fern. Each event has three
// bytes: its number, and two values.
const (
	wgSay = iota
	wgCarry
	wgCarryLast
	wgRepeat
	wgLose
	wgChange
	wgCut
	wgWait
	wgWaitSeconds
	wgLoad
	wgConnect
	wgStranger
)

// wgCarries gives n events that carry the oldest message.
func wgCarries(n int) []byte {
	var out []byte
	for range n {
		out = append(out, wgCarry, 0, 0)
	}
	return out
}

func wgScript(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func wireguardSeeds(testing.TB) [][]byte {
	open := wgScript([]byte{wgSay, 0, 40}, wgCarries(4))
	stranger := append([]byte{wgStranger, 148, 1, 0, 0, 0}, make([]byte, 144)...)
	return [][]byte{
		{},
		open,
		// Both devices start at the same time.
		wgScript([]byte{wgSay, 0, 1, wgSay, 1, 2}, wgCarries(8)),
		// Messages that come two times and in a different order.
		wgScript(open, []byte{wgSay, 0, 3, wgSay, 0, 4, wgRepeat, 0, 0, wgCarryLast, 0, 0}, wgCarries(3)),
		// Damage to each of the first two messages, then a new try.
		wgScript([]byte{wgSay, 0, 9, wgChange, 120, 4}, wgCarries(1), []byte{wgWaitSeconds, 6, 0}, wgCarries(1), []byte{wgCut, 60, 0}, wgCarries(1)),
		// A device under load gives a cookie.
		wgScript([]byte{wgLoad, 1, 1, wgSay, 0, 5}, wgCarries(2), []byte{wgWaitSeconds, 6, 0}, wgCarries(4)),
		// A session that ends because of its time.
		wgScript(open, []byte{wgWaitSeconds, 121, 0, wgSay, 0, 7}, wgCarries(5), []byte{wgWaitSeconds, 255, 0, wgSay, 1, 8}, wgCarries(5)),
		// A peer that is away, and data near the end of the tries.
		{wgConnect, 1, 0, wgWait, 29, 0},
		// Messages from a stranger.
		wgScript(stranger, []byte{wgStranger + 12, 3, 4, 0, 0}, open),
	}
}

// wireguardHolds checks the two devices of a summary. No packet comes out two
// times, each one that comes out is one that the other device took, and both
// devices get a packet after the faults end.
func wireguardHolds(r readerRun) string {
	var sent, came, repeated, strange int
	var alive bool
	if _, err := fmt.Sscanf(r.summary, "wireguard %d %d %d %d %t", &sent, &came, &repeated, &strange, &alive); err != nil {
		return fmt.Sprintf("the summary is %q: %v", r.summary, err)
	}
	fault := ""
	switch {
	case repeated != 0:
		fault = "a packet came out two times"
	case strange != 0:
		fault = "a packet came out that no device took"
	case !alive:
		fault = "a device got no packet after the faults ended"
	}
	if fault == "" {
		return ""
	}
	return fmt.Sprintf("%s: %s\ninput: %x", fault, r.summary, r.input)
}

const wireguardConfig = `# a client
[Interface]
PrivateKey = AQYLEBUaHyQpLjM4PUJHTFFWW2Blam90eX6DiI2Sl5w=
Address = 10.0.0.2/32, fd00::2/128
DNS = 10.0.0.1, example.test
MTU = 1380
ListenPort = 51820
PostUp = true

[Peer]
PublicKey = TVJXXGFma3B1en+EiY6TmJ2ip6yxtrvAxcrP1Nne4+g=
PresharedKey = lpugpaqvtLm+w8jN0tfc4ebr8PX6/wQJDhMYHSInLDE=
AllowedIPs = 0.0.0.0/0, ::/0
Endpoint = [2001:db8::1]:51820
PersistentKeepalive = 25
`

func wireguardConfigSeeds(testing.TB) [][]byte {
	seeds := [][]byte{{}, []byte("[Interface]\nAddress = /\n"), []byte("[Peer]\nEndpoint = [::1\nAllowedIPs = 1.2.3.4/33"), []byte(wireguardConfig)}
	return append(seeds, damaged([]byte(wireguardConfig))...)
}

func wireguardConfigHolds(r readerRun) string {
	if strings.HasPrefix(r.summary, "wireguard-config ok ") && !strings.Contains(r.summary, " true ") {
		return fmt.Sprintf("an address has a size that it does not permit: %s\ninput: %q", r.summary, r.input)
	}
	return ""
}

// FuzzSelfHostStdWireGuard runs hostile events on the network between two
// devices of std/wireguard.
func FuzzSelfHostStdWireGuard(f *testing.F) {
	fuzzReaderTarget(f)
}

// FuzzSelfHostStdWireGuardConfig feeds hostile bytes to the reader of the
// files of wg-quick in std/wireguard/config.
func FuzzSelfHostStdWireGuardConfig(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdWireGuardSeeds runs each seed in a plain test run.
func TestSelfHostStdWireGuardSeeds(t *testing.T) {
	bin := fuzzStdParse(t)
	for i, in := range wireguardSeeds(t) {
		summary := runStdReader(t, bin, "wireguard", in)
		if fault := wireguardHolds(readerRun{reader: "wireguard", input: in, summary: summary}); fault != "" {
			t.Errorf("seed %d: %s", i, fault)
		}
	}
	for i, in := range wireguardConfigSeeds(t) {
		summary := runStdReader(t, bin, "wireguard-config", in)
		if !strings.HasPrefix(summary, "wireguard-config ") {
			t.Errorf("config seed %d: the summary is %q", i, summary)
		}
		if fault := wireguardConfigHolds(readerRun{reader: "wireguard-config", input: in, summary: summary}); fault != "" {
			t.Errorf("config seed %d: %s", i, fault)
		}
	}
	want := "wireguard-config ok 2 1 1 1 true "
	if got := runStdReader(t, bin, "wireguard-config", []byte(wireguardConfig)); !strings.HasPrefix(got, want) {
		t.Errorf("the summary of the file is %q, want %q first", got, want)
	}
}
