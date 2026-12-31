# A census of the suites of the Android apps finds no leak

2026-12-31. No change to the compiler. This entry records a leak census at
main `93073e31a`.

## Measured

The directory `examples/android` has 166 `std/test` and GPU suites. The 161
suites that are programs ran on x86-64 Linux with `FERN_LEAKCHECK=1`. In each
run, the frees equal the allocations, and no byte is live. The largest run is
`ask/page_test.fern`, with about 75 million allocations.

## The gate

`runAppProgram` in `internal/testing/e2e/android_paper_test.go` requires a
census with no live byte. The suites of `walkie`, `native` and `twenty48`
now use it. No Go test ran `dictate/predict_test.fern`.
`TestAndroidDictatePredict` runs it, and `TestEachAndroidSuiteHasAGoTest`
requires a Go test for each suite.

## What this does not show

- The five GPU suites are shared objects that a Go test loads with OpenGL ES.
  They have no census.
- The JNI code of each `app.fern` runs only on Android.
