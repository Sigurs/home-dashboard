package github

import (
	"encoding/json"
	"testing"
)

// goodPull is ready: every test below changes one thing about it.
const goodPull = `{"url":"https://github.com/o/r/pull/1","number":1,"title":"T","isDraft":false,
	"mergeable":"MERGEABLE","mergeStateStatus":"CLEAN","headRefOid":"0123456789012345678901234567890123456789",
	"author":{"login":"a"},"repository":{"nameWithOwner":"o/r","isPrivate":false},
	"latestOpinionatedReviews":{"nodes":[{"state":"APPROVED"}]}}`

// pullWith decodes goodPull with some fields replaced; nil removes a field.
func pullWith(t *testing.T, changes map[string]any) pull {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal([]byte(goodPull), &fields); err != nil {
		t.Fatal(err)
	}
	for k, v := range changes {
		if v == nil {
			delete(fields, k)
		} else {
			fields[k] = v
		}
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	var p pull
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStatus(t *testing.T) {
	reviews := func(state string) map[string]any {
		return map[string]any{"nodes": []map[string]string{{"state": "APPROVED"}, {"state": state}}}
	}
	type m = map[string]any
	tests := []struct {
		name    string
		changes m
		checks  checkState
		want    status
	}{
		{"all good", nil, checksPassed, statusReady},
		{"no checks", nil, checksNone, statusReady},
		{"hooks", m{"mergeStateStatus": "HAS_HOOKS"}, checksPassed, statusReady},
		{"draft with failing checks", m{"isDraft": true}, checksFailing, statusDraft},
		{"draft with conflicts", m{"isDraft": true, "mergeable": "CONFLICTING"}, checksPassed, statusDraft},
		{"conflicts and running checks", m{"mergeable": "CONFLICTING"}, checksRunning, statusConflicts},
		{"dirty", m{"mergeStateStatus": "DIRTY"}, checksPassed, statusConflicts},
		{"changes requested", m{"latestOpinionatedReviews": reviews("CHANGES_REQUESTED"), "mergeStateStatus": "BLOCKED"}, checksFailing, statusChanges},
		{"failing", m{"mergeStateStatus": "BLOCKED"}, checksFailing, statusFailing},
		{"running", m{"mergeStateStatus": "BLOCKED"}, checksRunning, statusRunning},
		{"review missing", m{"mergeStateStatus": "BLOCKED"}, checksPassed, statusBlocked},
		{"branch outdated", m{"mergeStateStatus": "BEHIND"}, checksPassed, statusBlocked},

		{"checks unknown", nil, checksUnknown, statusUnknown},
		{"checks unknown and blocked", m{"mergeStateStatus": "BLOCKED"}, checksUnknown, statusUnknown},
		{"check invisible to the token", m{"mergeStateStatus": "UNSTABLE"}, checksPassed, statusUnknown},
		{"still calculating", m{"mergeable": "UNKNOWN", "mergeStateStatus": "UNKNOWN"}, checksPassed, statusUnknown},
		{"mergeable unknown", m{"mergeable": "UNKNOWN"}, checksPassed, statusUnknown},
		{"mergeable missing", m{"mergeable": nil}, checksPassed, statusUnknown},
		{"mergeable new value", m{"mergeable": "MAYBE"}, checksPassed, statusUnknown},
		{"state missing", m{"mergeStateStatus": nil}, checksPassed, statusUnknown},
		{"state new value", m{"mergeStateStatus": "QUEUED"}, checksPassed, statusUnknown},
		{"draft missing", m{"isDraft": nil}, checksPassed, statusUnknown},
		{"reviews missing", m{"latestOpinionatedReviews": nil}, checksPassed, statusUnknown},
		{"review new value", m{"latestOpinionatedReviews": reviews("ESCALATED")}, checksPassed, statusUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := pullWith(t, tt.changes)
			p.checks = tt.checks
			got, reason := p.status()
			if got != tt.want {
				t.Errorf("status = %q, want %q", got, tt.want)
			}
			if reason == "" {
				t.Error("no reason")
			}
		})
	}

	// A pull request whose checks were never looked up is not ready.
	p := pullWith(t, nil)
	if got, _ := p.status(); got != statusUnknown {
		t.Errorf("without a lookup = %q, want %q", got, statusUnknown)
	}
}

func TestCommitStatusState(t *testing.T) {
	for raw, want := range map[string]checkState{
		`{"state":"pending","total_count":0}`: checksNone,
		`{"state":"pending","total_count":1}`: checksRunning,
		`{"state":"success","total_count":2}`: checksPassed,
		`{"state":"failure","total_count":1}`: checksFailing,
		`{"state":"error","total_count":1}`:   checksFailing,
		`{"state":"new","total_count":1}`:     checksUnknown,
		`{"state":"success"}`:                 checksUnknown,
		`{}`:                                  checksUnknown,
	} {
		var c commitStatus
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			t.Fatal(err)
		}
		if got := c.checkState(); got != want {
			t.Errorf("%s = %d, want %d", raw, got, want)
		}
	}
}

func TestWorkflowRunsState(t *testing.T) {
	run := func(id, workflow int, event, status, conclusion string) map[string]any {
		return map[string]any{"id": id, "workflow_id": workflow, "event": event, "status": status, "conclusion": conclusion}
	}
	one := func(status, conclusion string) []map[string]any {
		return []map[string]any{run(1, 1, "push", status, conclusion)}
	}
	tests := []struct {
		name  string
		total any
		runs  []map[string]any
		want  checkState
	}{
		{"none", 0, nil, checksNone},
		{"success", 1, one("completed", "success"), checksPassed},
		{"neutral", 1, one("completed", "neutral"), checksPassed},
		{"skipped", 1, one("completed", "skipped"), checksPassed},
		{"failure", 1, one("completed", "failure"), checksFailing},
		{"timed out", 1, one("completed", "timed_out"), checksFailing},
		{"cancelled", 1, one("completed", "cancelled"), checksFailing},
		{"startup failure", 1, one("completed", "startup_failure"), checksFailing},
		{"action required", 1, one("completed", "action_required"), checksUnknown},
		{"new conclusion", 1, one("completed", "sleepy"), checksUnknown},
		{"queued", 1, one("queued", ""), checksRunning},
		{"in progress", 1, one("in_progress", ""), checksRunning},
		{"new status", 1, one("dreaming", ""), checksUnknown},
		{"newest run counts", 2, []map[string]any{run(1, 1, "push", "completed", "failure"), run(2, 1, "push", "completed", "success")}, checksPassed},
		{"other event counts separately", 2, []map[string]any{run(1, 1, "push", "completed", "failure"), run(2, 1, "pull_request", "completed", "success")}, checksFailing},
		{"other workflow counts separately", 2, []map[string]any{run(1, 1, "push", "completed", "success"), run(2, 2, "push", "queued", "")}, checksRunning},
		{"more than returned", 31, one("completed", "success"), checksUnknown},
		{"more than returned, one failed", 31, one("completed", "failure"), checksFailing},
		{"count missing", nil, one("completed", "success"), checksUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{"total_count": tt.total, "workflow_runs": tt.runs})
			if err != nil {
				t.Fatal(err)
			}
			var w workflowRuns
			if err := json.Unmarshal(raw, &w); err != nil {
				t.Fatal(err)
			}
			if got := w.checkState(); got != tt.want {
				t.Errorf("state = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCombine(t *testing.T) {
	order := []checkState{checksNone, checksPassed, checksUnknown, checksRunning, checksFailing}
	for i, a := range order {
		for j, b := range order {
			if got, want := combine(a, b), order[max(i, j)]; got != want {
				t.Errorf("combine(%d, %d) = %d, want %d", a, b, got, want)
			}
		}
	}
}
