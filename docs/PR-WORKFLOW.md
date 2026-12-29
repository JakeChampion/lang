# Pull request workflow

Status: [reference] the detail behind "Working with PRs" in `CLAUDE.md`.

`CLAUDE.md` has the rules. This document has the facts that you need when a
specific event occurs. `docs/TEST-GATES.md` tells you which suite proves what.

## What a pull request runs

Every pull request runs the full suite, less the main-only variants.
The `changes` job in `.github/workflows/ci.yml` skips only the lanes that a change cannot reach.
`CI verdict` is green when Lint and every lane that the change reaches are green.
"Main-only variants" in `docs/TEST-GATES.md` lists the fuzz lane and the stdlib suite legs that run on main.

Main runs the same suite after the merge.
There is no merge queue, so the run of main is the only test of the merged tree.
`main-red.yml` opens an issue for each red lane.

The `ci-full` label makes a pull request run every lane and every variant.
It also lets the other lanes continue after one lane fails.
Use it when you need every failure of one round at the same time.

## The CI queues

`ci-suite.yml` puts a pull request in the `pr-ci-even` or the `pr-ci-odd` queue.
The number of the pull request selects the queue.
Each queue is first in, first out, so two pull requests run their suites at a time.
Main runs outside the two queues.

A push to a pull request cancels its older run immediately.
The project accepts that cost, so do not hold a validated commit until a run ends.

When a lane fails, CI cancels the rest of the run and gives the queue to the next pull request.
A red pull request thus shows one `failure` and many `cancelled` checks.
The comment from `pr-ci-report.yml` names each failed job and test, with the related log lines.

## Baselines

The perf, cliff, emitted-size and allocation lanes each compare with a file `.github/*-baseline.txt`.

| The row that moved | What to do |
|---|---|
| Your change moves it, in either direction | Pin the value that the lane measured. `scripts/rebank FILE` takes the rows of the job summary. |
| Your change does not move it | Bring main in. Do not pin the row. The `rebank-main` job of the Perf lane sets it after the merge, with a rise of 5% a row at most. |
| A `refuted` or `weakened` row of the certifier | The row belongs to main, unless the pull request changes the certifier. |

Put the reason in the commit message.
A note in the baseline file makes each open pull request conflict.

## Mergeability

Main moves, so a green pull request is not always mergeable.
Webhooks do not reliably tell you about that change.
Read `mergeable_state` when you read the checks.

| State | Meaning | What to do |
|---|---|---|
| `dirty` | There are conflicts. | Resolve them. Ask only when both sides changed the same logic and one choice loses behavior. |
| `behind` | The base is stale. | Bring main in. |
| `unstable` | It is mergeable. Checks still run, or a check that is not required failed. | Continue to wait. |

You can merge main into the branch or rebase the branch onto main.
Prefer the merge on a branch that you already pushed.
A merge does not rewrite commits, so it cannot remove a push that you did not see.

## After the merge

Start the next work from a fresh base:

```
git fetch origin main && git checkout -B BRANCH origin/main
```

## `--force-with-lease` fails with `stale info`

Two causes give the same message, and they need opposite responses.

- GitHub deleted the head branch after the merge, and your `origin/BRANCH` ref is stale. Run `git remote prune origin`, then push.
- Another person pushed to your branch. Fetch, and read the new commits before you decide.

CAUTION: Do not refresh the ref and push again before you know the cause. The push deletes the commits of the other person.

## Text that GitHub deletes

GitHub removes text that looks like an HTML tag, and all the text up to the next `>`.
It does this in backticks and in fenced code blocks, and it shows no mark.
Two shapes caused a loss here: the two checked shift operators on one line, and a placeholder in angle brackets.

- Write placeholders without angle brackets.
- Put the two shift operators on different lines.
- Read the body or the comment after you post it.
