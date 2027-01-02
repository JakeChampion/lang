#!/usr/bin/env node
// Execute the scripts of main-start.yml, main-next.yml and main-newest.yml with
// an in-memory GitHub API.
import assert from "node:assert/strict";
import fs from "node:fs";

const AsyncFunction = Object.getPrototypeOf(async function () {}).constructor;
const load = (name) => {
  const source = fs.readFileSync(new URL(`../.github/workflows/${name}`, import.meta.url), "utf8");
  const script = source.split("          script: |\n")[1];
  assert.ok(script, `${name} must contain a script`);
  return new AsyncFunction("github", "context", "core", "process", script);
};
const start = load("main-start.yml");
const next = load("main-next.yml");
const newest = load("main-newest.yml");

// `runs` is newest first, as the API lists them. `self` is the run that asks.
async function run(script, { runs = [], pushes = [], self = {}, head = "b", attempt = "1", fail = false }) {
  const dispatched = [];
  const outputs = {};
  const github = {
    rest: {
      actions: {
        getWorkflowRun: async () => ({ data: { workflow_id: 5, ...self } }),
        listWorkflowRuns: async (args) => {
          if (fail) throw new Error("boom");
          assert.equal(args.branch, "main");
          if (script === start && args.workflow_id === 5) {
            assert.equal(args.event, "push");
            return { data: { workflow_runs: pushes } };
          }
          assert.equal(args.event, "workflow_dispatch", "only main-start.yml and main-next.yml start the runs");
          return { data: { workflow_runs: runs } };
        },
        listJobsForWorkflowRun: "jobs",
        createWorkflowDispatch: async ({ workflow_id, ref }) => {
          assert.equal(ref, "main");
          dispatched.push(workflow_id);
        },
      },
      repos: { getBranch: async () => ({ data: { commit: { sha: head } } }) },
    },
    paginate: async (api, { run_id }) => {
      assert.equal(api, "jobs");
      return runs.find((r) => r.id === run_id).jobs;
    },
  };
  const core = { setOutput: (k, v) => { outputs[k] = v; }, notice() {}, warning() {} };
  const context = { runId: 1, sha: self.head_sha, repo: { owner: "o", repo: "r" } };
  await script(github, context, core, { env: { GITHUB_RUN_ATTEMPT: attempt } });
  return { dispatched, superseded: outputs.superseded };
}

let cases = 0;
const check = (name, got, want) => { assert.deepEqual(got, want, name); cases++; };

const both = ["ci-main.yml", "perf-main.yml"];
const now = new Date().toISOString();
const starts = async (args) => (await run(start, args)).dispatched;
const active = (jobs, created_at = now) => [{ id: 9, status: "in_progress", created_at, jobs }];
check("an idle main starts both", await starts({}), both);
check("a completed run covers nothing", await starts({ runs: [{ id: 9, status: "completed", created_at: now }] }), both);
check("a run with no jobs yet covers the push", await starts({ runs: active([]) }), []);
check("a run whose last job is not listed covers the push", await starts({ runs: active([{ name: "Validate / changes", status: "completed" }]) }), []);
check("a run whose last job waits covers the push", await starts({ runs: active([{ name: "Next / start", status: "queued" }]) }), []);
check("a last job that runs can have read main already", await starts({ runs: active([{ name: "Next / start", status: "in_progress" }]) }), both);
check("a last job that ended covers nothing", await starts({ runs: active([{ name: "Next / start", status: "completed" }]) }), both);
check("a run that GitHub left covers nothing", await starts({ runs: active([], "2020-01-01T00:00:00Z") }), both);
check("an API error starts both", await starts({ fail: true }), both);
const push = (run_number, status, conclusion = null) => ({ run_number, status, conclusion });
const pushed = async (...pushes) => starts({ self: { run_number: 30 }, pushes });
check("a later push that waits decides", await pushed(push(31, "queued"), push(30, "in_progress")), []);
check("a later push that decided is enough", await pushed(push(31, "completed", "success")), []);
check("a later push whose run failed decided nothing", await pushed(push(31, "completed", "failure")), both);
check("an earlier push does not decide", await pushed(push(30, "in_progress"), push(29, "queued")), both);

const follows = async (args) => (await run(next, { self: { run_number: 20, head_sha: "a" }, ...args })).dispatched;
const waiting = (run_number, status = "pending", created_at = now) => ({ run_number, status, created_at });
check("main moved: the next run starts", await follows({}), [5]);
check("main did not move: nothing starts", await follows({ head: "a" }), []);
check("a later run that waits starts the next one", await follows({ runs: [waiting(21), waiting(20, "in_progress")] }), []);
check("this run and an earlier one are not later", await follows({ runs: [waiting(20, "in_progress"), waiting(19, "in_progress")] }), [5]);
check("a later run that ended starts nothing more", await follows({ runs: [waiting(21, "completed")] }), [5]);
check("a later run that GitHub left starts nothing", await follows({ runs: [waiting(21, "queued", "2020-01-01T00:00:00Z")] }), [5]);
check("an API error starts the next run", await follows({ fail: true }), [5]);

const self = { run_number: 20, head_sha: "a" };
const superseded = async (args) => (await run(newest, { self, ...args })).superseded;
const other = (run_number, head_sha, conclusion = null) => ({ run_number, head_sha, conclusion });
check("only this run", await superseded({ runs: [other(20, "a")] }), "false");
check("a later run at a newer commit", await superseded({ runs: [other(21, "b"), other(20, "a")] }), "true");
check("an earlier run at this commit", await superseded({ runs: [other(20, "a"), other(19, "a", "failure")] }), "true");
check("the first of two runs at one commit is tested", await superseded({ runs: [other(21, "a"), other(20, "a")] }), "false");
check("a cancelled run tested nothing", await superseded({ runs: [other(20, "a"), other(19, "a", "cancelled")] }), "false");
check("an earlier run at an older commit", await superseded({ runs: [other(20, "a"), other(19, "z", "success")] }), "false");
check("a manual re-run", await superseded({ runs: [other(21, "b"), other(20, "a")], attempt: "2" }), "false");
check("an API error", await superseded({ fail: true }), "false");
console.log(`main-runs-selftest: ${cases} cases pass against the workflow scripts`);
