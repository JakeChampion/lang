package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const nfcApp = "examples/android/nfc"

// ndef_test.fern checks NDEF messages: the bytes, the chunks, the rules of
// a message and the content of each known record type.
func TestAndroidNfcNdef(t *testing.T) {
	runAppSuite(t, nfcApp, "ndef_test.fern")
}

// tlv_test.fern checks BER-TLV data objects: the tags, the sizes, the
// levels and the search for a tag.
func TestAndroidNfcTlv(t *testing.T) {
	runAppSuite(t, nfcApp, "tlv_test.fern")
}

// apdu_test.fern checks the commands and the answers of ISO/IEC 7816-4, in
// the short form and the extended form.
func TestAndroidNfcApdu(t *testing.T) {
	runAppSuite(t, nfcApp, "apdu_test.fern")
}

// card_test.fern checks the loyalty card of the app and its reader: each
// command and status, and a reader that talks to a card.
func TestAndroidNfcCard(t *testing.T) {
	runAppSuite(t, nfcApp, "card_test.fern")
}

// bac_test.fern checks Basic Access Control of an e-passport chip with the
// worked example of ICAO Doc 9303: the keys, the two proofs, and the
// protected commands and answers of a session.
func TestAndroidNfcBac(t *testing.T) {
	runAppSuite(t, nfcApp, "bac_test.fern")
}

// passport_test.fern checks the reader of an e-passport chip against a
// chip that the test simulates: the machine readable zone, EF.COM, the
// sequence of the commands, and each failure.
func TestAndroidNfcPassport(t *testing.T) {
	runAppSuite(t, nfcApp, "passport_test.fern")
}

// reader_test.fern checks the reader of the app: the reader mode, a tag
// and its message, the loyalty card of a second phone, and each failure.
func TestAndroidNfcReader(t *testing.T) {
	runAppSuite(t, nfcApp, "reader_test.fern")
}

// tags_check.fern checks that each tag and each event of std/android/nfc
// becomes the correct tag and signal of the app. That module has JNI
// methods, so the check is a shared library.
func TestAndroidNfcTags(t *testing.T) {
	loadCheckWithNoAndroid(t, nfcApp+"/tags_check.fern", "11111")
}

// writer_test.fern checks the write tab with a phone that is not real: the
// message of a text and of a link, each tag that the writer refuses, a
// write, a write that formats a tag, and a write that makes the tag
// read-only.
func TestAndroidNfcWriter(t *testing.T) {
	runAppSuite(t, nfcApp, "writer_test.fern")
}

// document_test.fern checks the passport tab with a phone that is not
// real and the chip of chip.fern: the keys of the three fields, a full
// read, the fields of a different document, and each failure.
func TestAndroidNfcDocument(t *testing.T) {
	runAppSuite(t, nfcApp, "document_test.fern")
}

// wallet_test.fern runs the app on the simulator of std/android/ui: the
// card, a reader that reads the card and adds points, the count that the
// phone keeps, the reader tab, the reader of one phone with the card of a
// second phone, the write tab, the passport tab with the chip of
// chip.fern, and what TalkBack reads.
func TestAndroidNfcWallet(t *testing.T) {
	runAppSuite(t, nfcApp, "wallet_test.fern")
}

// fern -apk builds the app from its fern.toml: a library for each ABI, and
// a classes.dex with the service class of the card and the two callback
// classes of std/android/nfc. Its manifest has the NFC permission, the
// feature of Host Card Emulation and the service of the card. The file of
// the service has the application identifier of card.fern.
func TestAndroidNfcApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "nfc.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(nfcApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	zr := zipOf(t, raw)
	have := map[string]bool{}
	for _, f := range zr.File {
		have[f.Name] = true
	}
	for _, name := range []string{"AndroidManifest.xml", "classes.dex", "res/xml/apduservice.xml", "lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		if !have[name] {
			t.Errorf("the APK has no %s", name)
		}
	}
	dex := readZipEntry(t, zr, "classes.dex")
	for _, class := range []string{"dev/fern/nfc/Card", "dev/fern/android/NfcReader", "dev/fern/android/NfcWork"} {
		if !bytes.Contains(dex, []byte(class)) {
			t.Errorf("classes.dex has no class %s", class)
		}
	}
	for _, method := range []string{"processCommandApdu", "onDeactivated", "onDestroy", "onTagDiscovered", "handleMessage"} {
		if !bytes.Contains(dex, []byte(method)) {
			t.Errorf("classes.dex has no method %s", method)
		}
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"dev.fern.nfc", "Fern Loyalty", "android.permission.NFC", "android.hardware.nfc.hce", "dev.fern.nfc.Card", "android.permission.BIND_NFC_SERVICE", "android.nfc.cardemulation.action.HOST_APDU_SERVICE", "android.nfc.cardemulation.host_apdu_service"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	file := readZipEntry(t, zr, "res/xml/apduservice.xml")
	// The identifier is the AID of card.fern, which the reader selects.
	src, err := os.ReadFile(e2eharness.RepoPath(nfcApp, "card.fern"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "pub const AID: u8[] = [0xf0, 0x46, 0x45, 0x52, 0x4e, 0x01];") {
		t.Fatal("card.fern does not have the AID that this test knows")
	}
	for _, s := range []string{"F04645524E01", "Fern Loyalty", "aid-filter"} {
		if !bytes.Contains(file, utf16le(s)) {
			t.Errorf("the file of the service has no string %q", s)
		}
	}
	verifyApkV2(t, raw)
}
