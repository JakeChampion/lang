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
