package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const glCheckLoader = `#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
int main(int c, char** v) {
  void* h = dlopen(v[1], RTLD_NOW); if (!h) { fprintf(stderr, "%s\n", dlerror()); return 100; }
  int (*check)(void) = (int(*)(void)) dlsym(h, "check");
  if (!check) return 101;
  int got = check();
  printf("%d\n", got);
  return got == atoi(v[2]) ? 42 : 1;
}
`

// runGLCheck builds src as a shared object for the host and calls its
// check() with Mesa's OpenGL ES 2, from the root of the repository. check()
// must return want.
func runGLCheck(t *testing.T, src, want string) {
	t.Helper()
	loadCheck(t, src, want, e2eharness.HostGLEnv(e2eharness.HostGL(t)))
}

// loadCheckWithNoAndroid runs check() of the Fern file src as loadCheck
// does, for a file that imports an Android module with JNI methods. Such a
// file is not a program for the host. The library loads a libandroid.so
// that has no function that works.
func loadCheckWithNoAndroid(t *testing.T, src, want string) {
	t.Helper()
	cc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc is not on PATH")
	}
	dir := t.TempDir()
	text, err := os.ReadFile(e2eharness.RepoPath(src))
	if err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(dir, "android.c")
	if err := os.WriteFile(stub, []byte(e2eharness.LibandroidStub(t, "", string(text))), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(cc, "-shared", "-fPIC", "-o", filepath.Join(dir, "libandroid.so"), stub).CombinedOutput(); err != nil {
		t.Fatalf("build libandroid.so: %v\n%s", err, out)
	}
	libc, err := exec.Command(cc, "-print-file-name=libc.so.6").Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(strings.TrimSpace(string(libc)), filepath.Join(dir, "libc.so")); err != nil {
		t.Fatal(err)
	}
	loadCheck(t, src, want, append(os.Environ(), "LD_LIBRARY_PATH="+dir))
}

// loadCheck builds src as a shared object for the host and calls its
// check() in the environment env, from the root of the repository. check()
// must return want.
func loadCheck(t *testing.T, src, want string, env []string) {
	t.Helper()
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skip("no self-host target runs natively on this host")
	}
	cc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc is not on PATH")
	}
	dir := t.TempDir()
	so := filepath.Join(dir, "libcheck.so")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-shared", "-export", "check", "-o", so, e2eharness.RepoPath(src), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", src, err, out)
	}
	loader := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(loader, []byte(glCheckLoader), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "loader")
	if out, err := exec.Command(cc, "-o", bin, loader, "-ldl").CombinedOutput(); err != nil {
		t.Fatalf("cc: %v\n%s", err, out)
	}
	run := exec.Command(bin, so, want)
	run.Dir = e2eharness.RepoPath()
	run.Env = env
	out, err := run.CombinedOutput()
	if code := run.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("check() of %s: exit %d (%v), want %s; each digit is one check:\n%s", src, code, err, want, strings.TrimSpace(string(out)))
	}
}

// std/android/gl clears, draws a premultiplied texture, a stretched part,
// an alpha ramp, a band of rows, and a layer at half alpha, and reads back
// the pixels that OpenGL ES 2 drew. The texture stays when the canvas moves
// to a new surface. Glyphs draw from two pages of an atlas. An external
// texture draws in the rectangle that fit gives, with bars beside it. The
// canvas draws again after OpenGL ES calls of the app and resume. A clear
// keeps the alpha of its colour, with the colour premultiplied.
func TestAndroidGLCanvas(t *testing.T) {
	runGLCheck(t, "tests/android/gl/check.fern", "1111111111")
}

// std/android/mesh draws polygons with a hole and in parts, inside bounds, at
// a size and a turn. Its lines keep their width in pixels, have smooth edges,
// dashes, and round ends and turns. A picture of compressed blocks fills a mesh.
// A near block hides a far one. The canvas draws again after it.
func TestAndroidGLMesh(t *testing.T) {
	runGLCheck(t, "tests/android/gl/mesh.fern", "11111111")
}

// Two canvases of one context draw on two surfaces of different sizes in
// turn, each with its own layer and the one texture. One surface is
// destroyed while the other draws, and its canvas goes on a new surface.
func TestAndroidGLSurfaces(t *testing.T) {
	runGLCheck(t, "tests/android/gl/surfaces.fern", "11111")
}

// Two canvases of one context are on two windows. Each window keeps its
// one EGL surface through the frames that go to the two windows in turn.
// One window is destroyed while the other draws, and its layer is freed.
// When the device loses the context, the canvases tell it, release each
// surface and the context, and a new context draws on the two windows. A
// mock of EGL, OpenGL ES and the window functions records each call.
func TestAndroidGLWindows(t *testing.T) {
	const src = "tests/android/gl/windows.fern"
	cc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc is not on PATH")
	}
	dir := t.TempDir()
	text, err := os.ReadFile(e2eharness.RepoPath(src))
	if err != nil {
		t.Fatal(err)
	}
	mocks := map[string]string{
		"libEGL.so":     eglMock,
		"libGLESv2.so":  glesMock,
		"libandroid.so": e2eharness.LibandroidStub(t, windowMock, string(text)),
	}
	for lib, source := range mocks {
		c := filepath.Join(dir, lib+".c")
		if err := os.WriteFile(c, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(cc, "-shared", "-fPIC", "-o", filepath.Join(dir, lib), c).CombinedOutput(); err != nil {
			t.Fatalf("build the mock %s: %v\n%s", lib, err, out)
		}
	}
	libc, err := exec.Command(cc, "-print-file-name=libc.so.6").Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(strings.TrimSpace(string(libc)), filepath.Join(dir, "libc.so")); err != nil {
		t.Fatal(err)
	}
	loadCheck(t, src, "111111", append(os.Environ(), "LD_LIBRARY_PATH="+dir))
}

// std/android/letters draws a capital at two sizes, a word with the width of
// its font, an outline around a letter, a letter that turns, a text from the
// right to the left, and a letter with half the alpha.
func TestAndroidGLLetters(t *testing.T) {
	runGLCheck(t, "tests/android/gl/letters.fern", "111111")
}

// A canvas gives the number of its next frame and the times of a frame:
// when the GPU completed it, when the system took it, and when the display
// showed it. Two functions of the check stand for the EGL functions of
// Android, which Mesa does not have.
func TestAndroidGLFrameTimes(t *testing.T) {
	runGLCheck(t, "tests/android/gl/frames.fern", "111")
}

// The GPU painter of Paper draws home, the app list sliding in over home,
// a dialog, home with an empty wallpaper layer, and home on the translucent
// scrim for the wallpaper of the system, as the CPU draws them.
func TestAndroidPaperGPU(t *testing.T) {
	runGLCheck(t, "examples/android/paper/gpu_test.fern", "11111")
}

// The GPU of Fern GB draws the page of the game in each look of the
// display, and a picture with other colours in the same textures, as the
// CPU draws them. It mixes the pixels of a picture that they do not fit.
func TestAndroidGbGPU(t *testing.T) {
	runGLCheck(t, "examples/android/gb/gpu_test.fern", "11111")
}

// The GPU of the remote desktop client draws the picture of the host, at
// each size and place, as the CPU draws it.
func TestRemoteAndroidGPU(t *testing.T) {
	runGLCheck(t, "examples/remote/android/gpu_test.fern", "11111")
}

// The GPU of Fern Salvo draws the title, a game, and a game with a finger
// on a button, as the CPU draws them.
func TestAndroidSalvoGPU(t *testing.T) {
	runGLCheck(t, "examples/android/salvo/gpu_test.fern", "111")
}

// The painter of std/android/ui draws a page of elements, the page with
// its list scrolled, the page in the dark theme, and a page at half alpha
// over another, as the CPU draws them. A frame that stays the same draws
// one time. A painter that gave its images back draws the page again. Over
// its budget, the painter frees the images of nodes that left the window.
// Two parts of one picture draw from one texture. Round fills and outlines
// of each size draw from one small image.
func TestAndroidUIPainter(t *testing.T) {
	runGLCheck(t, "tests/android/ui/check.fern", "111111111")
}
