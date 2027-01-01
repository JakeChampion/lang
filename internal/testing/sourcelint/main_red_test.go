package sourcelint

import (
	"strings"
	"testing"
)

const mainRedFile = "main-red.yml"

func TestMainRedReportsEachMainRun(t *testing.T) {
	for _, j := range workflowJobs(t, ciMainFile) {
		if j.usesFile() != mainRedFile {
			continue
		}
		if j.keys["needs"] != "[newest, validate]" ||
			j.keys["if"] != "${{ always() && needs.validate.result != 'skipped' }}" {
			t.Errorf("%s: the report must run after the lanes, and after a red one too", ciMainFile)
		}
		return
	}
	t.Errorf("%s does not call %s, so a red main opens no issue", ciMainFile, mainRedFile)
}

func TestMainRedReadsLanes(t *testing.T) {
	src := workflowSource(t, mainRedFile)

	for _, want := range []struct{ needle, why string }{
		{`lastIndexOf(" / ")`, "a lane is the caller job's name, the part of a job name before the last ` / `"},
		{`j.conclusion === "failure"`, "a lane is red when one of its jobs failed"},
		{`succeeded.length === 0`, "a lane whose jobs all skipped is no verdict, and must not close an issue"},
		{`j.conclusion === "cancelled"`, "a cancelled main job is a person's cancel, not a green"},
		{`lane.startsWith("reap-")`, "the reapers never run on main and must not read as lanes"},
		{`state: "closed"`, "it opens issues it never closes"},
	} {
		if !strings.Contains(src, want.needle) {
			t.Errorf("%s no longer contains %q — %s", mainRedFile, want.needle, want.why)
		}
	}

	if strings.Contains(src, "!--") {
		t.Errorf("%s looks for an HTML-comment marker in the issue body. GitHub "+
			"strips those, so the lookup finds nothing and each failure opens a "+
			"duplicate. Key the dedupe on the label and title instead.", mainRedFile)
	}
}
