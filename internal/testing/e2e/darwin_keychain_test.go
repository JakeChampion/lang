package e2e

import (
	"debug/macho"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// darwinKeychainSrc stores a secret, replaces it, reads it and removes it.
const darwinKeychainSrc = `import "std/crypto/secret";
import "std/keychain";

const SERVICE: string = "fern.keychain.test";
const ACCOUNT: string = "e2e";

function report(step: string, r: Result[void, keychain.KeychainError]): void {
  match (r) {
    Ok(_) => {
      print(step + ": ok");
    },
    Err(e) => {
      print(step + ": " + e.message());
    }
  }
}

function show(step: string): void {
  match (keychain.load(SERVICE, ACCOUNT)) {
    Ok(got) => {
      let Ok(bytes) = got.read(0, got.len()) else {
        return;
      };
      print(step + ": " + bytes.len().to_string() + " bytes, first " + bytes[0].to_string());
    },
    Err(e) => {
      print(step + ": " + e.message());
    }
  }
}

function put(bytes: [u8]): Result[void, keychain.KeychainError] {
  let Ok(pages) = secret.new(bytes.len()) else {
    return Err(Size);
  };
  let _ = pages.write(0, bytes);
  return keychain.store(SERVICE, ACCOUNT, pages);
}

function main(): i32 {
  let _ = keychain.remove(SERVICE, ACCOUNT);
  show("empty");
  report("store", put([1u8, 2u8, 3u8, 4u8]));
  show("first");
  report("replace", put([9u8, 8u8, 7u8]));
  show("second");
  report("remove", keychain.remove(SERVICE, ACCOUNT));
  report("again", keychain.remove(SERVICE, ACCOUNT));
  show("end");
  return 0;
}
`

// std/keychain keeps a generic password item through Security.framework. On
// Apple Silicon the program runs against the keychain of the user.
func TestArm64DarwinKeychain(t *testing.T) {
	bin := buildCallbackExecutable(t, "arm64-darwin", darwinKeychainSrc)
	f, err := macho.Open(bin)
	if err != nil {
		t.Fatalf("not a Mach-O: %v", err)
	}
	libs, err := f.ImportedLibraries()
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(libs, ",")
	for _, want := range []string{"/usr/lib/libSystem.B.dylib", "CoreFoundation.framework/CoreFoundation", "Security.framework/Security"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("LC_LOAD_DYLIB: got %v, want one with %s", libs, want)
		}
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Logf("build check only: %s/%s cannot run an arm64 Mach-O", runtime.GOOS, runtime.GOARCH)
		return
	}
	out, err := exec.Command(bin).CombinedOutput()
	want := "empty: keychain: no such item\nstore: ok\nfirst: 4 bytes, first 1\nreplace: ok\nsecond: 3 bytes, first 9\nremove: ok\nagain: keychain: no such item\nend: keychain: no such item\n"
	if err != nil || string(out) != want {
		t.Fatalf("run: %v, output %q, want %q", err, out, want)
	}
}

// A target with no Security.framework refuses a program that reaches
// std/keychain.
func TestKeychainNeedsDarwin(t *testing.T) {
	wantLinuxRefusal(t, darwinKeychainSrc)
}
