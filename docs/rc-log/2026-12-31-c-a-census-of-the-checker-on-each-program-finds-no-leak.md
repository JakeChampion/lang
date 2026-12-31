# A census of the checker on each program finds no leak

2026-12-31. No change to the compiler. This entry records a leak census at
main `9aeee21b0`. More than 700 commits changed `compiler/` since the census of
2026-12-29.

## Measured

The compiler was built with `FERN_LEAKCHECK=1`. It then ran on each of the
5,844 Fern files that are not in `compiler/` or `internal/stdlib`. In each run,
the frees equal the allocations, and no byte is live.

| run | runs | runs with exit status 1 |
|---|---:|---:|
| `-check` | 5,844 | 1,004 |
| `-fmt` | 5,844 | 59 |
| `-lint` | 5,844 | 59 |
| compile of a conformance case for x86-64 | 3,023 | 951 |

The 1,004 checks with status 1 are of value: an error leaves a pass early, and
the earlier censuses had few programs with an error.

The conformance cases that compiled then ran with the census on x86-64.

- 2,047 programs printed a census. It is balanced for 2,043 of them.
- The other 4 stop with an abort (status 134) and hold live blocks at that
  point: `hotp_digits_out_of_range_stops`,
  `inline_worker_exit_is_a_worker_failure`, `task_resumed_after_it_ended` and
  `task_started_two_times`.
- 25 programs stop with an abort and print no census.

## What this does not show

- A compile for arm64 or wasm of these programs.
- A program path that needs an argument, a file or a socket. Each program ran
  with an empty input in an empty directory.
