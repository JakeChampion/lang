# std/android/native_window

A `Window` is the `ANativeWindow` of an activity, of a wallpaper or of the view of an input method. `std/android` gives one to the app in a window event, and its methods there read the size of the window and lock its pixels. `std/android/video` renders the frames of a decoder to one.

A program cannot make a `Window` from a number in safe code. `none` is the window that is not there: a decoder with this window gives its frames to the program as buffers.

```fern
<<*>>=
// The ANativeWindow handle that `std/android` and `std/android/video` share.

pub opaque struct Window { ptr: usize }

// A `Window` from the ANativeWindow pointer `ptr`. The caller makes sure
// that `ptr` is a live ANativeWindow, or 0.
pub unsafe function from_raw(ptr: usize): Window {
  Window { ptr: ptr }
}

// The window that is not there.
pub function none(): Window {
  Window { ptr: 0 as usize }
}

// The ANativeWindow pointer, for a call of the system.
pub function (w: Window) raw(): usize {
  w.ptr
}

// True for the window of `none`.
pub function (w: Window) is_none(): bool {
  w.ptr == 0 as usize
}
```
