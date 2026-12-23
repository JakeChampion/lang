package e2e

import "testing"

const bleApp = "examples/android/ble"

// uuid_test.fern checks the UUIDs of GATT: the short forms, the text, the
// bytes and the constants of the profiles.
func TestAndroidBleUuid(t *testing.T) {
	runAppSuite(t, bleApp, "uuid_test.fern")
}

// profile_test.fern checks the decoders and the encoders of the GATT values:
// known values, values that are not correct, and the speed and the cadence
// between two cycling samples.
func TestAndroidBleProfile(t *testing.T) {
	runAppSuite(t, bleApp, "profile_test.fern")
}

// queue_test.fern checks the queue of GATT operations: one operation at a
// time, the time limits, and the new tries after the status GATT_ERROR.
func TestAndroidBleQueue(t *testing.T) {
	runAppSuite(t, bleApp, "queue_test.fern")
}

// link_test.fern checks the link with a transport that is not real: a sensor
// goes out of range and comes back, and the link subscribes again.
func TestAndroidBleLink(t *testing.T) {
	runAppSuite(t, bleApp, "link_test.fern")
}

// session_test.fern checks the log of a session: its rows, the columns of a
// chart and the summary.
func TestAndroidBleSession(t *testing.T) {
	runAppSuite(t, bleApp, "session_test.fern")
}

// recorder_test.fern checks the rows that the recorder makes from the values
// of the sensors: the speed and the distance of two counts, a value that is
// old, and a new session.
func TestAndroidBleRecorder(t *testing.T) {
	runAppSuite(t, bleApp, "recorder_test.fern")
}

// hub_test.fern checks the hub with a radio that is not real: the list of the
// scan, the subscriptions and the reads of a sensor, a session, and a sensor
// that the user removes.
func TestAndroidBleHub(t *testing.T) {
	runAppSuite(t, bleApp, "hub_test.fern")
}

// csv_file_test.fern checks the CSV file of a session.
func TestAndroidBleCsvFile(t *testing.T) {
	runAppSuite(t, bleApp, "csv_file_test.fern")
}

// fit_test.fern checks the FIT file of a session: the exact bytes of a small
// file, and each message of a long file with a reader of the FIT protocol.
func TestAndroidBleFit(t *testing.T) {
	runAppSuite(t, bleApp, "fit_test.fern")
}
