package e2e

import "testing"

const walkieApp = "examples/android/walkie"

// The session engine: the state machine, the floor control and the
// protocol, with two engines on a simulated link (acceptance test C).
func TestWalkieSessionEngine(t *testing.T) {
	runAppSuite(t, walkieApp, "session_test.fern")
}

// The secure channel: the key exchange, the short authentication string,
// sealed frames, replays and a third party (acceptance test G).
func TestWalkieSecureChannel(t *testing.T) {
	runAppSuite(t, walkieApp, "secure_test.fern")
}

// The LAN transport of the first build: the datagram format, the beacons,
// and the key exchange with a resend of each lost message.
// Two nodes of the app on a simulated network that drops and reorders
// datagrams: pairing, confirmation, the floor and the voice frames.
func TestWalkieNodes(t *testing.T) {
	runAppSuite(t, walkieApp, "node_test.fern")
}

func TestWalkieLanTransport(t *testing.T) {
	runAppSuite(t, walkieApp, "lan_test.fern")
}

// The resampler between the rate of the device and the codec.
func TestWalkiePcm(t *testing.T) {
	runAppSuite(t, walkieApp, "pcm_test.fern")
}

// The Opus voice codec: the round trip, the rate and the packet format.
func TestWalkieVoice(t *testing.T) {
	runAppSuite(t, walkieApp, "voice_test.fern")
}

// The layout of the screen.
func TestWalkieScreen(t *testing.T) {
	runAppSuite(t, walkieApp, "screen_test.fern")
}

// The control stream of a Wi-Fi Direct group: the frames, and a TCP
// connection on the loopback address.
func TestWalkieControlStream(t *testing.T) {
	runAppSuite(t, walkieApp, "tcp_test.fern")
}

// The rooms of the internet mode: codes, joins, the rate limit, the expiry
// and the relay table.
func TestWalkieRooms(t *testing.T) {
	runAppSuite(t, walkieApp, "rooms_test.fern")
}

// The internet mode: two nodes in one room, with each datagram through the
// relay of the server, and one node that moves to a new address.
func TestWalkieInternet(t *testing.T) {
	runAppSuite(t, walkieApp, "internet_test.fern")
}

// The look of the screen: each screen drawn on a frame in memory.
func TestWalkieUi(t *testing.T) {
	runAppSuite(t, walkieApp, "ui_test.fern")
}

// The ways to find the other phone: what each mode sends and takes.
func TestWalkieModes(t *testing.T) {
	runAppSuite(t, walkieApp, "modes_test.fern")
}

// The rules of Wi-Fi Direct: the group, the role in it, the pages of the
// peer list and the invitations.
func TestWalkieDirect(t *testing.T) {
	runAppSuite(t, walkieApp, "direct_test.fern")
}

// The pace of the loop: slow while the phone waits for a datagram.
func TestWalkiePace(t *testing.T) {
	runAppSuite(t, walkieApp, "pace_test.fern")
}

func TestWalkieKeyMigration(t *testing.T) {
	runAppSuite(t, walkieApp, "key_files_test.fern")
}
