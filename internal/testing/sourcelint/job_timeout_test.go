package sourcelint

import (
	"regexp"
	"strings"
	"testing"
)

// A job with no timeout-minutes can hold a runner for the 6 hours of GitHub.
// One run of main is active at a time, so one such job stops each later run
// of main for that time. A job that calls a reusable workflow cannot have a
// limit of its own: the jobs of that workflow have them.
func TestEachWorkflowJobHasATimeLimit(t *testing.T) {
	header := regexp.MustCompile(`(?m)^  ([A-Za-z0-9_-]+):[ \t]*(#.*)?$`)
	limit := regexp.MustCompile(`(?m)^    timeout-minutes: \S`)
	calls := regexp.MustCompile(`(?m)^    uses: \S`)
	checked := 0
	for _, file := range workflowFiles(t) {
		src := workflowSource(t, file)
		body, ok := topLevelBlock(src, "jobs")
		if !ok {
			continue
		}
		idx := header.FindAllStringSubmatchIndex(body, -1)
		for n, m := range idx {
			id := body[m[2]:m[3]]
			end := len(body)
			if n+1 < len(idx) {
				end = idx[n+1][0]
			}
			job := body[m[0]:end]
			if calls.MatchString(job) {
				continue
			}
			if !strings.Contains(job, "\n    steps:") {
				t.Errorf("%s: job %q has no steps and calls no workflow", file, id)
				continue
			}
			checked++
			if !limit.MatchString(job) {
				t.Errorf("%s: job %q has no timeout-minutes", file, id)
			}
		}
	}
	if checked < 90 {
		t.Fatalf("only %d job(s) with steps found across the workflows; did the form of the workflows change?", checked)
	}
}
