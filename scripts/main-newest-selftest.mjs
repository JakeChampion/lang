#!/usr/bin/env node
// Execute main-newest.yml's actual script with an in-memory GitHub API.
import assert from "node:assert/strict";
import fs from "node:fs";

const source = fs.readFileSync(new URL("../.github/workflows/main-newest.yml", import.meta.url), "utf8");
const script = source.split("          script: |\n")[1];
assert.ok(script, "main-newest.yml must contain the script");
const AsyncFunction = Object.getPrototypeOf(async function () {}).constructor;
const check = new AsyncFunction("github", "context", "core", "process", script);

async function superseded({ runs, attempt = "1", fail = false }) {
  const outputs = {};
  const github = { rest: { actions: {
    getWorkflowRun: async ({ run_id }) => ({ data: { id: run_id, workflow_id: 5, run_number: 20 } }),
    listWorkflowRuns: async (args) => {
      if (fail) throw new Error("boom");
      assert.equal(args.workflow_id, 5, "only runs of the same workflow count");
      assert.equal(args.branch, "main");
      assert.equal(args.event, "push");
      return { data: { workflow_runs: runs.map((run_number) => ({ run_number, html_url: "" })) } };
    },
  } } };
  const core = { setOutput: (k, v) => { outputs[k] = v; }, notice() {}, warning() {} };
  await check(github, { runId: 1, repo: { owner: "o", repo: "r" } }, core, { env: { GITHUB_RUN_ATTEMPT: attempt } });
  return outputs.superseded;
}

assert.equal(await superseded({ runs: [22, 21, 20, 19] }), "true", "a newer push ends this run");
assert.equal(await superseded({ runs: [20, 19] }), "false", "the newest push is tested");
assert.equal(await superseded({ runs: [] }), "false", "a listing that lags tests the commit");
assert.equal(await superseded({ runs: [22, 20], attempt: "2" }), "false", "a manual re-run is tested");
assert.equal(await superseded({ runs: [22], fail: true }), "false", "an API error tests the commit");
console.log("main-newest-selftest: 5 cases pass against the workflow script");
