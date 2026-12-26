package e2e

import (
	"os"
	"regexp"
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
		if name := string(m[1]); !regexp.MustCompile(`\b` + name + `\(`).MatchString(defined) {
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
  return camera.Camera { manager: none, device: none, reader: reader, container: none, output: none, target: none, request: none, session: none, pipe: -1, block: none, width: w, height: h, lens: camera.Lens { torch: false, focus: false, steady: false, zoom: 1.0, width: 0, height: 0 } };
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

// camera.lens reads what a camera can do from its characteristics. torch,
// zoom, focus and refocus change the request and give it to the session:
// for each frame, and for one frame with the trigger of the focus. Each
// gives false, with no request, for a camera that cannot do it.
func TestAndroidCameraControls(t *testing.T) {
	src := `import "std/android/camera";

function with_lens(request: usize, session: usize, l: camera.Lens): camera.Camera {
  let none = 0 as usize;
  return camera.Camera { manager: none, device: none, reader: none, container: none, output: none, target: none, request: request, session: session, pipe: -1, block: none, width: 1920, height: 1080, lens: l };
}

function bit(b: boolean): i64 {
  return if (b) { 1i64 } else { 0i64 };
}

// For 0 to 5, a fact of the lens of the back camera. For the others, the
// answer of a control of a camera with that lens: the torch on and off,
// the zoom a / 1000, the focus on the point (a, b) / 1000, and refocus.
pub function control(request: usize, session: usize, what: i32, a: i32, b: i32): i64 {
  let l = camera.lens(camera.BACK);
  let c = with_lens(request, session, l);
  return match (what) {
    0 => bit(l.torch),
    1 => bit(l.focus),
    2 => bit(l.steady),
    3 => (l.zoom * 1000.0) as i64,
    4 => l.width as i64,
    5 => l.height as i64,
    6 => bit(camera.torch(c, true)),
    7 => bit(camera.torch(c, false)),
    8 => bit(camera.zoom(c, a as f64 / 1000.0)),
    9 => bit(camera.focus(c, a as f64 / 1000.0, b as f64 / 1000.0)),
    _ => bit(camera.refocus(c)),
  };
}
`
	shared := `
#include <string.h>
struct entry { uint32_t tag; uint8_t type; uint32_t count; const void *data; };
struct fact { uint32_t tag; uint32_t count; const void *data; };
struct request { uint8_t flash, af_mode, trigger; int has_crop; int32_t crop[4], region[5]; int status; };
struct given { int each; struct request request; };
struct session { struct given log[16]; int n; int status; };
`
	ndk := shared + `
struct fact facts[8];
int n_facts, facts_status, metas, freed;
static const char *ids[] = {"0"};
static struct { int n; const char **ids; } list = {1, ids};
void *ACameraManager_create(void) { return &list; }
void ACameraManager_delete(void *manager) {}
int ACameraManager_getCameraIdList(void *manager, void **out) { *out = &list; return 0; }
void ACameraManager_deleteCameraIdList(void *l) {}
int ACameraManager_getCameraCharacteristics(void *manager, const char *id, void **out) {
  *out = facts_status ? 0 : facts;
  if (!facts_status) metas++;
  return facts_status;
}
void ACameraMetadata_free(void *meta) { freed++; }
int ACameraMetadata_getConstEntry(const void *meta, uint32_t tag, struct entry *e) {
  for (int i = 0; i < n_facts; i++) {
    if (facts[i].tag == tag) {
      e->tag = tag;
      e->count = facts[i].count;
      e->data = facts[i].data;
      return 0;
    }
  }
  return -10004;
}
int ACaptureRequest_setEntry_u8(struct request *r, uint32_t tag, uint32_t count, const uint8_t *data) {
  if (r->status || count != 1) return -1;
  if (tag == 262146) r->flash = *data;
  else if (tag == 65543) r->af_mode = *data;
  else if (tag == 65545) r->trigger = *data;
  else return -1;
  return 0;
}
int ACaptureRequest_setEntry_i32(struct request *r, uint32_t tag, uint32_t count, const int32_t *data) {
  if (r->status) return -1;
  if (tag == 851968 && count == 4) { memcpy(r->crop, data, sizeof r->crop); r->has_crop = 1; return 0; }
  if (tag == 65544 && count == 5) { memcpy(r->region, data, sizeof r->region); return 0; }
  return -1;
}
int ACaptureRequest_getConstEntry(const struct request *r, uint32_t tag, struct entry *e) {
  if (tag != 851968 || !r->has_crop) return -10004;
  e->tag = tag;
  e->count = 4;
  e->data = r->crop;
  return 0;
}
static int give(struct session *s, int each, int count, struct request **requests) {
  if (s->status || count != 1) return -1;
  s->log[s->n].each = each;
  s->log[s->n].request = **requests;
  s->n++;
  return 0;
}
int ACameraCaptureSession_setRepeatingRequest(struct session *s, void *callbacks, int count, struct request **requests, int *sequence) {
  return give(s, 1, count, requests);
}
int ACameraCaptureSession_capture(struct session *s, void *callbacks, int count, struct request **requests, int *sequence) {
  return give(s, 0, count, requests);
}
`
	check := `#include <assert.h>
#include <dlfcn.h>
#include <stdint.h>
` + shared + `
static int64_t (*control)(struct request *, struct session *, int, int, int);
static struct fact *facts;
static int *n_facts;
static void fact(uint32_t tag, uint32_t count, const void *data) {
  facts[*n_facts] = (struct fact){tag, count, data};
  ++*n_facts;
}
static int same(const int32_t *got, const int32_t *want, int n) { return memcmp(got, want, n * sizeof *got) == 0; }
int main(int argc, char **argv) {
  void *lib = dlopen(argv[1], RTLD_NOW);
  assert(lib);
  control = dlsym(lib, "control");
  facts = dlsym(lib, "facts");
  n_facts = dlsym(lib, "n_facts");
  int *facts_status = dlsym(lib, "facts_status"), *metas = dlsym(lib, "metas"), *freed = dlsym(lib, "freed");
  assert(control && facts && n_facts && facts_status && metas && freed);

  uint8_t back = 1, flash = 1, no_flash = 0, modes[] = {0, 1, 4}, fixed[] = {0};
  float largest = 4.0f;
  int32_t sensor[] = {8, 16, 4000, 3000}, regions[] = {1, 0, 1}, no_regions[] = {1, 0, 0};
  struct request r = {0};
  struct session s = {0};

  // A camera with a torch, a focus and a zoom of 4.
  fact(524293, 1, &back);
  fact(327680, 1, &flash);
  fact(65559, 3, modes);
  fact(65564, 3, regions);
  fact(851972, 1, &largest);
  fact(983040, 4, sensor);
  int64_t lens[] = {1, 1, 1, 4000, 4000, 3000};
  for (int i = 0; i < 6; i++) assert(control(&r, &s, i, 0, 0) == lens[i]);
  assert(*metas == *freed && s.n == 0);

  // The torch goes on and off with the repeating request.
  assert(control(&r, &s, 6, 0, 0) == 1 && s.n == 1 && s.log[0].each == 1 && s.log[0].request.flash == 2);
  assert(control(&r, &s, 7, 0, 0) == 1 && s.n == 2 && s.log[1].each == 1 && s.log[1].request.flash == 0);

  // The zoom is a crop around the middle of the sensor. A ratio outside
  // 1 to 4 becomes the nearest of the two.
  assert(control(&r, &s, 8, 2000, 0) == 1 && s.n == 3 && s.log[2].each == 1);
  assert(same(s.log[2].request.crop, (int32_t[]){1000, 750, 2000, 1500}, 4));
  assert(control(&r, &s, 8, 9000, 0) == 1 && same(r.crop, (int32_t[]){1500, 1125, 1000, 750}, 4));
  assert(control(&r, &s, 8, 500, 0) == 1 && same(r.crop, (int32_t[]){0, 0, 4000, 3000}, 4) && s.n == 5);

  // A frame of 1920 by 1080 shows all the width of the sensor and 2250 of
  // its rows. The focus is a square around the point. The repeating request
  // has the mode and the region, and one frame has the trigger.
  assert(control(&r, &s, 9, 500, 500) == 1 && s.n == 7);
  int32_t middle[] = {1859, 1359, 2140, 1640, 1000};
  assert(s.log[5].each == 1 && s.log[5].request.af_mode == 1 && s.log[5].request.trigger == 0 && same(s.log[5].request.region, middle, 5));
  assert(s.log[6].each == 0 && s.log[6].request.af_mode == 1 && s.log[6].request.trigger == 1 && same(s.log[6].request.region, middle, 5));
  assert(r.trigger == 0);

  // A region stays in the part of the sensor that a frame shows, and a
  // point outside the frame becomes the nearest point of it.
  assert(control(&r, &s, 9, 0, 0) == 1 && same(r.region, (int32_t[]){0, 375, 140, 515, 1000}, 5));
  assert(control(&r, &s, 9, 1500, -200) == 1 && same(r.region, (int32_t[]){3859, 375, 4000, 515, 1000}, 5));
  // With a zoom of 2 the frame shows 2000 by 1125 pixels from (1000, 937.5).
  assert(control(&r, &s, 8, 2000, 0) == 1);
  assert(control(&r, &s, 9, 1000, 1000) == 1 && same(r.region, (int32_t[]){2929, 1992, 3000, 2062, 1000}, 5));

  // refocus cancels with one frame, then the camera keeps the picture
  // sharp, with no region.
  int before = s.n;
  assert(control(&r, &s, 10, 0, 0) == 1 && s.n == before + 2);
  assert(s.log[before].each == 0 && s.log[before].request.trigger == 2);
  assert(s.log[before + 1].each == 1 && s.log[before + 1].request.trigger == 0 && s.log[before + 1].request.af_mode == 4);
  assert(same(s.log[before + 1].request.region, (int32_t[]){0, 0, 0, 0, 0}, 5));

  // A session or a request that refuses gives false.
  s.n = 0;
  s.status = -1;
  assert(control(&r, &s, 6, 0, 0) == 0 && control(&r, &s, 8, 2000, 0) == 0 && control(&r, &s, 9, 500, 500) == 0 && control(&r, &s, 10, 0, 0) == 0);
  s.status = 0;
  r.status = -1;
  assert(control(&r, &s, 6, 0, 0) == 0 && control(&r, &s, 8, 2000, 0) == 0 && control(&r, &s, 9, 500, 500) == 0 && control(&r, &s, 10, 0, 0) == 0);
  assert(s.n == 0);
  r.status = 0;

  // A camera with no continuous focus keeps the automatic mode.
  facts[2] = (struct fact){65559, 2, modes};
  assert(control(&r, &s, 2, 0, 0) == 0 && control(&r, &s, 10, 0, 0) == 1 && s.log[1].request.af_mode == 1);

  // A camera with no light, a fixed focus and no zoom does no request.
  s.n = 0;
  largest = 1.0f;
  facts[1] = (struct fact){327680, 1, &no_flash};
  facts[2] = (struct fact){65559, 1, fixed};
  int64_t plain[] = {0, 0, 0, 1000, 4000, 3000, 0, 0, 0, 0, 0};
  for (int i = 0; i < 11; i++) assert(control(&r, &s, i, 2000, 500) == plain[i]);
  // The automatic mode with no region for the focus is not a focus on a
  // point.
  facts[2] = (struct fact){65559, 3, modes};
  facts[3] = (struct fact){65564, 3, no_regions};
  assert(control(&r, &s, 1, 0, 0) == 0 && control(&r, &s, 9, 500, 500) == 0);
  // A camera that does not give the size of its sensor has no zoom and no
  // focus on a point.
  largest = 4.0f;
  facts[3] = (struct fact){65564, 3, regions};
  *n_facts = 5;
  int64_t unsized[] = {0, 0, 0, 1000, 0, 0, 0, 0, 0, 0, 0};
  for (int i = 0; i < 11; i++) assert(control(&r, &s, i, 2000, 500) == unsized[i]);
  assert(s.n == 0);

  // A phone with no back camera, and a camera that gives no facts.
  *n_facts = 6;
  back = 0;
  assert(control(&r, &s, 3, 0, 0) == 1000 && control(&r, &s, 4, 0, 0) == 0);
  back = 1;
  assert(control(&r, &s, 4, 0, 0) == 4000);
  *facts_status = -1;
  assert(control(&r, &s, 3, 0, 0) == 1000 && control(&r, &s, 4, 0, 0) == 0 && control(&r, &s, 6, 0, 0) == 0);
  assert(*metas == *freed && s.n == 0);
  return 0;
}
`
	androidLibsMockCheck(t, src, "control", check, "", cameraLibs(t, ndk))
}
