package e2e

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The C source of libcamera2ndk.so and libmediandk.so for a host: `defined`,
// and a function that aborts for each other function that std/android/camera
// imports from them.
func cameraLibs(t *testing.T, defined string) map[string]string {
	t.Helper()
	module, err := os.ReadFile(e2eharness.RepoPath("internal/stdlib/std/android", "camera.fern.md"))
	if err != nil {
		t.Fatal(err)
	}
	source := "#include <stdint.h>\n#include <stdlib.h>\n" + defined
	for _, m := range regexp.MustCompile(`@import\("lib(?:camera2ndk|mediandk)\.so", "(\w+)"\)`).FindAllSubmatch(module, -1) {
		if name := string(m[1]); !strings.Contains(defined, " "+name+"(") {
			source += "void " + name + "(void) { abort(); }\n"
		}
	}
	return map[string]string{"libcamera2ndk.so": source, "libmediandk.so": source}
}

// camera.newest reads the planes of the newest image of the reader. A plane
// can have bytes after each row, and a chroma plane can have a byte of the
// other chroma plane after each of its bytes. A plane that does not have
// each byte of the frame gives an empty plane. Each image goes back to the
// reader.
func TestAndroidCameraFrame(t *testing.T) {
	src := `import "std/android/camera";

function reader_of(reader: usize, w: i32, h: i32): camera.Camera {
  let none = 0 as usize;
  return camera.Camera { manager: none, device: none, reader: reader, container: none, output: none, target: none, request: none, session: none, pipe: -1, block: none, width: w, height: h };
}

function at(plane: u8[], i: i32): i64 {
  return if (i >= 0 && i < plane.len()) { plane[i] as i64 } else { -1i64 };
}

// A fact of the newest frame: byte i of the plane 0, 1 or 2, the length of
// the plane which - 3, or the time for 6. It is -2 with no frame.
pub function probe(reader: usize, w: i32, h: i32, which: i32, i: i32): i64 {
  let Some(f) = camera.newest(reader_of(reader, w, h)) else {
    return -2i64;
  };
  return match (which) {
    0 => at(f.y, i),
    1 => at(f.u, i),
    2 => at(f.v, i),
    3 => f.y.len() as i64,
    4 => f.u.len() as i64,
    5 => f.v.len() as i64,
    _ => f.ns,
  };
}
`
	ndk := `
struct plane { uint8_t *data; int length; int32_t row_stride; int32_t pixel_stride; int status; };
struct image { struct plane planes[3]; int64_t ns; };
struct reader { struct image *image; int status; };
int acquired, deleted;
int AImageReader_acquireLatestImage(struct reader *r, struct image **out) {
  if (r->status == 0 && r->image) acquired++;
  *out = r->image;
  return r->status;
}
void AImage_delete(struct image *image) { deleted++; }
int AImage_getTimestamp(const struct image *image, int64_t *out) { *out = image->ns; return 0; }
int AImage_getPlaneRowStride(const struct image *image, int plane, int32_t *out) { *out = image->planes[plane].row_stride; return image->planes[plane].status; }
int AImage_getPlanePixelStride(const struct image *image, int plane, int32_t *out) { *out = image->planes[plane].pixel_stride; return 0; }
int AImage_getPlaneData(const struct image *image, int plane, uint8_t **data, int *length) {
  *data = image->planes[plane].data;
  *length = image->planes[plane].length;
  return 0;
}
`
	check := `#include <assert.h>
#include <dlfcn.h>
#include <stdint.h>
#include <string.h>
struct plane { uint8_t *data; int length; int32_t row_stride; int32_t pixel_stride; int status; };
struct image { struct plane planes[3]; int64_t ns; };
struct reader { struct image *image; int status; };
static int64_t (*probe)(struct reader *, int, int, int, int);
static void same(struct reader *r, int w, int h, int which, const uint8_t *want, int n) {
  assert(probe(r, w, h, which + 3, 0) == n);
  for (int i = 0; i < n; i++) assert(probe(r, w, h, which, i) == want[i]);
  assert(probe(r, w, h, which, n) == -1);
}
int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  assert(lib);
  probe = dlsym(lib, "probe");
  int *acquired = dlsym(lib, "acquired"), *deleted = dlsym(lib, "deleted");
  assert(probe && acquired && deleted);

  // 4 by 2 pixels. The luma has 2 bytes after each row. The chroma planes
  // share one buffer: a byte of u, then a byte of v.
  uint8_t y[] = {1, 2, 3, 4, 99, 99, 5, 6, 7, 8, 99, 99};
  uint8_t uv[] = {10, 20, 11, 21};
  struct image padded = {{{y, 10, 6, 1, 0}, {uv, 3, 4, 2, 0}, {uv + 1, 3, 4, 2, 0}}, 123456789012345};
  struct reader r = {&padded, 0};
  same(&r, 4, 2, 0, (uint8_t[]){1, 2, 3, 4, 5, 6, 7, 8}, 8);
  same(&r, 4, 2, 1, (uint8_t[]){10, 11}, 2);
  same(&r, 4, 2, 2, (uint8_t[]){20, 21}, 2);
  assert(probe(&r, 4, 2, 6, 0) == 123456789012345);

  // Three planes with no gaps.
  uint8_t plain[] = {1, 2, 3, 4, 5, 6, 7, 8};
  uint8_t u[] = {30, 31}, v[] = {40, 41};
  struct image packed = {{{plain, 8, 4, 1, 0}, {u, 2, 2, 1, 0}, {v, 2, 2, 1, 0}}, 7};
  r.image = &packed;
  same(&r, 4, 2, 0, plain, 8);
  same(&r, 4, 2, 1, u, 2);
  same(&r, 4, 2, 2, v, 2);

  // A plane that is one byte short, and a plane whose stride has an error,
  // are empty. The other planes come whole.
  struct image cut = {{{y, 9, 6, 1, 0}, {uv, 2, 4, 2, 0}, {uv + 1, 3, 4, 2, 0}}, 7};
  r.image = &cut;
  assert(probe(&r, 4, 2, 3, 0) == 0 && probe(&r, 4, 2, 4, 0) == 0);
  same(&r, 4, 2, 2, (uint8_t[]){20, 21}, 2);
  struct image failed = {{{y, 10, 6, 1, -1}, {u, 2, 2, 1, 0}, {v, 2, 2, 1, 0}}, 7};
  r.image = &failed;
  assert(probe(&r, 4, 2, 3, 0) == 0);
  same(&r, 4, 2, 1, u, 2);

  // The reader has no new image, or fails.
  assert(*acquired == *deleted && *acquired > 0);
  int before = *acquired;
  r.image = 0;
  assert(probe(&r, 4, 2, 3, 0) == -2);
  r.image = &packed;
  r.status = -1;
  assert(probe(&r, 4, 2, 3, 0) == -2);
  assert(*acquired == before && *deleted == before);
  return 0;
}
`
	androidLibsMockCheck(t, src, "probe", check, "", cameraLibs(t, ndk))
}
