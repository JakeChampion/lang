package sourcelint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCancelOnMergeReapsSafely(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", ".github", "workflows", "cancel-on-merge.yml"))
	if err != nil {
		t.Fatalf("read cancel-on-merge.yml: %v", err)
	}
	src := string(b)

	runs := strings.Index(src, "listWorkflowRunsForRepo")
	prs := strings.Index(src, "github.rest.pulls.list")
	switch {
	case runs < 0:
		t.Fatal("no listWorkflowRunsForRepo call")
	case prs < 0:
		t.Fatal("no pulls.list call")
	case runs > prs:
		t.Error("open PRs are listed before the runs: a force-push landing mid-job " +
			"leaves the live PR's new runs matching no open head SHA, and they get cancelled")
	}

	for _, status := range []string{"requested", "waiting", "pending", "queued", "in_progress"} {
		if !strings.Contains(src, `"`+status+`"`) {
			t.Errorf("status %q is never swept: runs in it outlive the PR that queued them", status)
		}
	}

	// GitHub cancels the pull request's CI run when a run joins its group.
	conc, _ := topLevelBlock(src, "concurrency")
	root, _ := topLevelBlock(workflowSource(t, ciFile), "concurrency")
	const group = "github.event_name == 'pull_request' && format('ci-pr-{0}', github.event.pull_request.number)"
	if !strings.Contains(conc, group) || !strings.Contains(root, group) || !strings.Contains(conc, "cancel-in-progress: true") {
		t.Errorf("cancel-on-merge.yml must join %s's group for the pull request and cancel what is in it: %q", ciFile, conc)
	}

	if !strings.Contains(src, `workflow_id: "pullfrog.yml"`) {
		t.Error("cancel-on-merge.yml no longer lists the closed PR's Pullfrog reviews, so a review nobody will read keeps its place in the review queue")
	}
}
