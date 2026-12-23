package e2e

import "testing"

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
