package e2e

// windowMock is the window functions of libandroid.so. The address of a
// window is its width, and its height is half of that.
const windowMock = `#include <stdint.h>
int ANativeWindow_setBuffersGeometry(void* w, int width, int height, int format) { return 0; }
int ANativeWindow_getWidth(void* w) { return (int)(uintptr_t)w; }
int ANativeWindow_getHeight(void* w) { return (int)(uintptr_t)w / 2; }
`

// eglMock is libEGL.so with no GPU. A handle is 1000 and up for a window
// surface, 2000 and up for a pbuffer, and 3000 and up for a context. As
// EGL, it swaps only the surface that is current, and each call that needs
// the context fails with EGL_CONTEXT_LOST after mock_lose. The mock_
// functions tell the test what the module did.
const eglMock = `#include <stdint.h>
enum { SUCCESS = 12288, BAD_SURFACE = 12301, CONTEXT_LOST = 12302, MAX = 64 };
static int error = SUCCESS;
static int live[3][MAX], count[3], swaps[MAX], made;
static uintptr_t current, lost;

static uintptr_t make(int kind) {
  int at = count[kind]++;
  if (at >= MAX) return 0;
  live[kind][at] = 1;
  return 1000 * (kind + 1) + at;
}
static int *slot(uintptr_t handle) {
  static int none;
  if (handle < 1000 || handle >= 4000 || handle % 1000 >= MAX) { none = 0; return &none; }
  return &live[handle / 1000 - 1][handle % 1000];
}
static int living(int kind) {
  int n = 0;
  for (int i = 0; i < MAX; i++) n += live[kind][i];
  return n;
}
static int fail(int code) { error = code; return 0; }

uintptr_t eglGetDisplay(uintptr_t native) { return 1; }
int eglInitialize(uintptr_t d, int *major, int *minor) { return 1; }
int eglChooseConfig(uintptr_t d, const int *attrs, uintptr_t *configs, int size, int *n) { configs[0] = 7; *n = 1; return 1; }
int eglGetConfigAttrib(uintptr_t d, uintptr_t config, int name, int *value) { *value = 1; return 1; }
uintptr_t eglCreateContext(uintptr_t d, uintptr_t config, uintptr_t share, const int *attrs) { return make(2); }
uintptr_t eglCreatePbufferSurface(uintptr_t d, uintptr_t config, const int *attrs) { return make(1); }
uintptr_t eglCreateWindowSurface(uintptr_t d, uintptr_t config, uintptr_t window, const int *attrs) { made++; return make(0); }
int eglMakeCurrent(uintptr_t d, uintptr_t draw, uintptr_t read, uintptr_t context) {
  if (context == 0) { current = 0; return 1; }
  if (context == lost) return fail(CONTEXT_LOST);
  if (!*slot(context) || !*slot(draw)) return fail(BAD_SURFACE);
  current = draw;
  return 1;
}
int eglSwapInterval(uintptr_t d, int interval) { return 1; }
int eglSwapBuffers(uintptr_t d, uintptr_t surface) {
  if (lost) return fail(CONTEXT_LOST);
  if (surface != current || !*slot(surface)) return fail(BAD_SURFACE);
  swaps[surface % 1000]++;
  return 1;
}
int eglDestroySurface(uintptr_t d, uintptr_t surface) { *slot(surface) = 0; return 1; }
int eglDestroyContext(uintptr_t d, uintptr_t context) {
  *slot(context) = 0;
  if (context == lost) lost = 0;
  return 1;
}
int eglTerminate(uintptr_t d) { return 1; }
int eglGetError(void) { int was = error; error = SUCCESS; return was; }
int eglSurfaceAttrib(uintptr_t d, uintptr_t surface, int name, int value) { return 1; }
uintptr_t eglGetProcAddress(const char *name) { return 0; }

uintptr_t mock_current(void) { return current; }
int mock_made(void) { return made; }
int mock_windows(void) { return living(0); }
int mock_pbuffers(void) { return living(1); }
int mock_contexts(void) { return living(2); }
int mock_swaps(uintptr_t surface) { return swaps[surface % 1000]; }
void mock_lose(void) { for (int i = 0; i < MAX; i++) if (live[2][i]) lost = 3000 + i; }
`

// glesMock is libGLESv2.so with no GPU. Each shader compiles and each
// program links. It counts the textures and the framebuffers that live, and
// keeps the width of the viewport.
const glesMock = `#include <stdint.h>
static int names, textures, framebuffers, viewport;
#define NOTHING(name) void name(void) {}
NOTHING(glShaderSource) NOTHING(glCompileShader) NOTHING(glDeleteShader) NOTHING(glAttachShader)
NOTHING(glBindAttribLocation) NOTHING(glLinkProgram) NOTHING(glUseProgram) NOTHING(glUniform1i)
NOTHING(glUniform1f) NOTHING(glUniform2f) NOTHING(glUniformMatrix4fv) NOTHING(glUniform4f)
NOTHING(glVertexAttribPointer) NOTHING(glEnableVertexAttribArray) NOTHING(glDisableVertexAttribArray)
NOTHING(glBindTexture) NOTHING(glActiveTexture) NOTHING(glTexParameteri) NOTHING(glPixelStorei)
NOTHING(glTexImage2D) NOTHING(glTexSubImage2D) NOTHING(glBindFramebuffer) NOTHING(glFramebufferTexture2D)
NOTHING(glScissor) NOTHING(glEnable) NOTHING(glDisable) NOTHING(glBlendFunc) NOTHING(glClearColor)
NOTHING(glClear) NOTHING(glDrawArrays) NOTHING(glReadPixels) NOTHING(glFinish)
int glCreateShader(int kind) { return ++names; }
int glCreateProgram(void) { return ++names; }
void glGetShaderiv(int shader, int name, int *out) { *out = 1; }
void glGetProgramiv(int program, int name, int *out) { *out = 1; }
int glGetUniformLocation(int program, const char *name) { return 1; }
void glGenTextures(int n, int *out) { *out = ++names; textures++; }
void glDeleteTextures(int n, const int *ids) { textures--; }
void glGenFramebuffers(int n, int *out) { *out = ++names; framebuffers++; }
void glDeleteFramebuffers(int n, const int *ids) { framebuffers--; }
int glCheckFramebufferStatus(int target) { return 36053; }
void glViewport(int x, int y, int width, int height) { viewport = width; }

int mock_textures(void) { return textures; }
int mock_framebuffers(void) { return framebuffers; }
int mock_viewport(void) { return viewport; }
`
