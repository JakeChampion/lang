# CI recalibration, 2026-12-29

Status: offline replay passes. Live CI must confirm the shard balance.

## Capacity

The notes in `ci-suite.yml` gave 330 job-minutes for one suite. That number
was from 2026-09-15.

| Measurement | Value |
| --- | ---: |
| Job-minutes of a full pull request suite (2 runs) | 1,021 and 1,135 |
| Job-minutes of a full main suite, median lane sums | about 1,300 |
| Self-host lane in a full main suite | 699 |
| Ubuntu jobs that run at a time: median, p90, maximum | 28, 36, 39 |
| Ubuntu jobs that wait for a runner: median | 170 |

The last two rows are for 2026-12-28, 17:30 to 20:15 UTC.
Pull request runs that were later cancelled used 48% of the job-minutes in
that window.

## Shard weights

The weights were from three runs in November. In main run 52371529466, x86
shard 9 had 4,953 s of tests, and shard 0 had 3,219 s. Shard 9 reached the
28-minute limit of a worker in run 52253727707. Shard 7 reached it in runs
52400818752 and 52406961095.

The new weights are the output of `scripts/ci-test-weights refresh` on four
green runs of main: 52148856593, 52318403797, 52351723085 and 52371529466.
The replay uses `scripts/shard-tests`, the partition of `cmd/ci-test-workers`,
and the full test list of commit e1fd30d8. The refresh did not read run
52481576542. The other rows hold out one of the four runs and refresh from
the other three.

| Run | Fullest shard, old | New | Longest worker, old | New |
| --- | ---: | ---: | ---: | ---: |
| 52481576542 | 4,720 s | 3,572 s | 1,371 s | 1,080 s |
| 52371529466, held out | 4,872 s | 3,728 s | 1,353 s | 1,118 s |
| 52351723085, held out | 3,928 s | 3,244 s | 1,134 s | 951 s |
| 52318403797, held out | 4,626 s | 4,216 s | 1,495 s | 1,399 s |

These are sums of test times. They exclude setup, and the logs give one time
for each test, the slower of the two hosts.

## Legs that did no work

A pull request started 23 `selfhost-stdtest` jobs and 4 `checker-stdlib` jobs
that did only a checkout. In the runs created on 2026-12-28 from 16:00 to 21:00
UTC, 62 such jobs waited a median of 31 minutes for a runner. A pull request does not start them now.

## The second round

Status: local tests pass. Live CI must confirm the job times.

**The run of a closed pull request.** `cancel-on-merge.yml` joined the
concurrency group of the pull request's CI run. GitHub cancels that run when
the pull request closes, before a job gets a runner. The job used to wait for a
runner first. Main no longer waits for a run in flight at an identical tree.
None of the five merges examined had an identical tree. Main still takes the
lanes of a complete run at an identical tree as proven.

**Small shards.** The 23 x86-64, arm64 and wasm-sanitize shards of the stdlib
suites had about one minute of tests each and 90 s of setup. There are eight
now. Two runs had longer shards, and the shard count caused neither:

- In run 51919068660, one `git fetch` took 619 s.
- In run 51794733240, the oracle had no verdict for `ai_files`. The shard ran
  the interpreter on it, which took 1,923 s.

**Lint.** The checks of the compiler sources and of the test cache took 12 of
the 16 minutes. They are separate jobs now, and a change that needs neither
starts neither. In job 162449821788, the drivers took 293 s and the other source
checks took about 270 s.

**The Go interpreter.** A scope of the interpreter was a map, and each function
and block used two or three deferred calls. The scope is a slice now, with one
deferred call. The garbage collector runs at 400% growth, with a soft limit of
4 GiB. The times are CPU seconds on one 4-core machine.

| Suite | Before | Scope and calls | With the collector setting |
| --- | ---: | ---: | ---: |
| `opus_playback` | 113.3 | 73.0 | 49.9 |
| `pdf_func` | 17.3 | 11.1 | 7.6 |

`pdf_func` used 158 MB before and uses 300 MB now. The two interpreters printed
the same output for 120 stdlib suites. One more suite prints times, and only
those times differed. The other 37 suites of the sample passed the time limit
of the comparison. No suite lost a case.

**Two slow tests were two cubic algorithms.** Neither test lost a case.

- `TestSelfHostBREDFA` took 673 s in run 52371529466. The pattern `a*\{3200\}`
  used almost all of it. `shift_plan` in `coreutils/lib/bre.fern` made the
  closure of each copy, and found each member of a closure with a scan. It now
  stops first when no assertion is present, and finds a member through its node.

  The sanitized x86-64 run goes from 165 s to 0.4 s. The arm64 run under qemu
  goes from more than 400 s to 4.1 s.
- Two `e106-depth-array-literal` cases of `TestSelfHostCheckerCodesX86_64` took
  153 s each. The checker scanned the elements of a nested array literal two
  times at each level, from each level. `fern -check` of 2,000 levels goes from
  40.7 s to 0.2 s.

The old and the new regex library give the same results for 6,000 generated
patterns with seven texts each.

`TestSelfHostExamplePigzUnit` and `TestSelfHostRetainedNativeBodies*` stay as
they are. Their profiles show no function that takes most of the time.

The shard weights of `TestSelfHostBREDFA` and `TestSelfHostCheckerCodesX86_64`
are estimates from a local run. The next refresh replaces them.
