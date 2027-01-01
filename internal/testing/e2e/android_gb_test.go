package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const gbApp = "examples/android/gb"

// gb_test.fern checks the machine: the header of a ROM, the processor on
// small programs, the timer, the buttons, the chips of the cartridges, the
// display, the sound and the ROM of the app.
func TestAndroidGbMachine(t *testing.T) {
	runAppSuite(t, gbApp, "gb_test.fern")
}

// gba_test.fern checks the machine of the Game Boy Advance console: the
// processor on small programs, the display, the interrupts, the timers,
// the copies of memory, the calls of the system, the memory and the clock
// of a cartridge, and the sound.
func TestAndroidGbAdvanceMachine(t *testing.T) {
	runAppSuite(t, gbApp, "gba_test.fern")
}

// nes_test.fern checks the machine of the NES console: the header of a ROM,
// the processor and its time on small programs, the display, the buttons,
// the sound, the chips of the cartridges with their interrupts, the memory
// of a cartridge, and the state of the machine.
func TestAndroidGbNesMachine(t *testing.T) {
	runAppSuite(t, gbApp, "nes_test.fern")
}

// snes_test.fern checks the machine of the SNES console: the header of a
// ROM, the processor and its time on small programs, the display, the
// copies of memory, the buttons, the sound processor with its chip, the
// memory of a cartridge, and the state of the machine.
func TestAndroidGbSnesMachine(t *testing.T) {
	runAppSuite(t, gbApp, "snes_test.fern")
}

// sega_test.fern checks the machine of the Master System, Game Gear and
// SG-1000 consoles: the header and the mark of a ROM, the processor and its
// time on small programs, the interrupts, the display with its first modes,
// the buttons, the sound, the banks and the memory of a cartridge, and the
// state of the machine.
func TestAndroidGbSegaMachine(t *testing.T) {
	runAppSuite(t, gbApp, "sega_test.fern")
}

// drive_test.fern checks the machine of the Mega Drive console: the header and
// the order of a ROM, the two processors on small programs, the interrupts,
// the display with its copies, the pad with six buttons, the two sound chips,
// the banks and the memory of a cartridge, and the state of the machine.
func TestAndroidGbDriveMachine(t *testing.T) {
	runAppSuite(t, gbApp, "drive_test.fern")
}

// patch_test.fern makes a new ROM with a patch of each format, damages the
// patches, and takes a ROM out of a ZIP file.
func TestAndroidGbPatches(t *testing.T) {
	runAppSuite(t, gbApp, "patch_test.fern")
}

// cheats_test.fern runs each kind of code on a small machine of its console,
// and reads and writes the text of the cheats.
func TestAndroidGbCheats(t *testing.T) {
	runAppSuite(t, gbApp, "cheats_test.fern")
}

// shake_test.fern checks the orders that the motor of the phone gets for the
// motor of a cartridge.
func TestAndroidGbShake(t *testing.T) {
	t.Parallel()
	runAppSuite(t, gbApp, "shake_test.fern")
}

// party_test.fern runs two apps side by side: they find each other, compare
// the code, and run the consoles of both persons with a cable or with two
// pads. It uses the network of the host also.
func TestAndroidGbTwoPlayers(t *testing.T) {
	t.Parallel()
	runAppSuite(t, gbApp, "party_test.fern")
}

// tape_test.fern goes back on the last states of a machine, and reads the
// files of the slots.
func TestAndroidGbTape(t *testing.T) {
	runAppSuite(t, gbApp, "tape_test.fern")
}

// control_test.fern gives the app touches, keys and frames of the display
// through a fake device: a tap on a row starts the machine, the fingers
// hold its buttons, the back key shows the list, and a ROM that the person
// chose goes in the files of the app with the memory of its cartridge.
func TestAndroidGbControl(t *testing.T) {
	runAppSuite(t, gbApp, "control_test.fern")
}

// ui_test.fern draws each screen on a frame in memory and checks the
// colours of its parts. The launcher icon in the repository must be the
// icon that ui.icon draws.
func TestAndroidGbUI(t *testing.T) {
	runAppIconSuite(t, gbApp, "GB_ICON")
}

// fern -apk builds the app from its fern.toml. The APK has the library for
// each ABI, the icon and the activity class that gets the document of the
// picker, and its manifest asks for the network only, for the free
// games: the picker gives the app the one file that the person chose.
func TestAndroidGbApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "gb.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(gbApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, name := range []string{"AndroidManifest.xml", "classes.dex", "lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		if !have[name] {
			t.Errorf("the APK has no %s", name)
		}
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"dev.fern.gb", "Fern GB", "dev.fern.gb.MainActivity", "android.intent.action.VIEW", "android.intent.action.SEND"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	for _, s := range []string{"android.permission.INTERNET", "android.permission.VIBRATE"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest does not ask for %s", s)
		}
	}
	if n := bytes.Count(man, utf16le("android.permission.")); n != 2 {
		t.Errorf("the manifest asks for %d permissions, want INTERNET and VIBRATE only", n)
	}
}
