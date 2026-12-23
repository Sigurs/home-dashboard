package github

// status is the one word (or two) a row shows. The values double as the text
// on the page.
type status string

const (
	statusReady     status = "ready"
	statusBlocked   status = "blocked"
	statusFailing   status = "checks failing"
	statusConflicts status = "conflicts"
	statusChanges   status = "changes requested"
	statusUnknown   status = "status unknown"
	statusRunning   status = "checks running"
	statusDraft     status = "draft"
)

// statusOrder is the order of the rows: what the owner can act on first.
var statusOrder = map[status]int{
	statusReady: 0, statusBlocked: 1, statusFailing: 2, statusConflicts: 3,
	statusChanges: 4, statusUnknown: 5, statusRunning: 6, statusDraft: 7,
}

// statusMarks are the theme's icons. The page shows no word next to them, so
// their shapes must differ.
var statusMarks = map[status]string{
	statusReady: "check", statusBlocked: "warn", statusFailing: "down",
	statusConflicts: "conflict", statusChanges: "comment",
	statusUnknown: "unknown", statusRunning: "clock", statusDraft: "draft",
}

// checkState sums up the checks of a commit. The zero value is "unknown", so
// a forgotten or failed lookup can never count as passed.
type checkState int

const (
	checksUnknown checkState = iota
	checksNone
	checksPassed
	checksRunning
	checksFailing
)

// combine merges two sources: the worst known state wins, and "passed" needs
// both sources to be known.
func combine(a, b checkState) checkState {
	for _, s := range []checkState{checksFailing, checksRunning, checksUnknown, checksPassed} {
		if a == s || b == s {
			return s
		}
	}
	return checksNone
}

// commitStatus is the answer of /commits/{sha}/status. The pointer tells a
// missing field from 0.
type commitStatus struct {
	State      string `json:"state"`
	TotalCount *int   `json:"total_count"`
}

func (c commitStatus) checkState() checkState {
	if c.TotalCount == nil {
		return checksUnknown
	}
	// Without any status GitHub still answers the state "pending".
	if *c.TotalCount == 0 {
		return checksNone
	}
	switch c.State {
	case "success":
		return checksPassed
	case "pending":
		return checksRunning
	case "failure", "error":
		return checksFailing
	}
	return checksUnknown
}

// workflowRuns is the answer of /actions/runs.
type workflowRuns struct {
	TotalCount *int `json:"total_count"`
	Runs       []struct {
		ID         int64  `json:"id"`
		WorkflowID int64  `json:"workflow_id"`
		Event      string `json:"event"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
	} `json:"workflow_runs"`
}

func (w workflowRuns) checkState() checkState {
	// Only the newest run per workflow and event counts: an older one was
	// replaced by it.
	type key struct {
		workflow int64
		event    string
	}
	newest := map[key]int{}
	for i, r := range w.Runs {
		k := key{r.WorkflowID, r.Event}
		if j, ok := newest[k]; !ok || r.ID > w.Runs[j].ID {
			newest[k] = i
		}
	}
	state := checksNone
	for _, i := range newest {
		s := checksUnknown
		switch r := w.Runs[i]; r.Status {
		case "completed":
			switch r.Conclusion {
			case "success", "neutral", "skipped":
				s = checksPassed
			case "failure", "timed_out", "cancelled", "startup_failure":
				s = checksFailing
			}
		case "queued", "in_progress", "requested", "waiting", "pending":
			s = checksRunning
		}
		state = combine(state, s)
	}
	// The answer may not hold all runs: then "passed" or "none" is a guess.
	if w.TotalCount == nil || *w.TotalCount > len(w.Runs) {
		state = combine(state, checksUnknown)
	}
	return state
}

// earlyStatus returns the statuses that do not depend on the checks; for
// them no checks are requested.
func (p *pull) earlyStatus() (status, string, bool) {
	if p.IsDraft != nil && *p.IsDraft {
		return statusDraft, "The author marked it as a draft", true
	}
	if p.Mergeable == "CONFLICTING" || p.MergeStateStatus == "DIRTY" {
		return statusConflicts, "It conflicts with the target branch", true
	}
	if p.Reviews != nil {
		for _, r := range p.Reviews.Nodes {
			if r.State == "CHANGES_REQUESTED" {
				return statusChanges, "A reviewer asked for changes", true
			}
		}
	}
	return "", "", false
}

// status returns the first status that applies (design Decision 4) and the
// reason shown on hover. Only the last line returns "ready", and it is
// reached only when every value is known and good.
func (p *pull) status() (status, string) {
	if s, reason, ok := p.earlyStatus(); ok {
		return s, reason
	}
	switch p.checks {
	case checksFailing:
		return statusFailing, "At least one check failed"
	case checksRunning:
		return statusRunning, "At least one check has not finished"
	case checksUnknown:
		return statusUnknown, "The checks could not be read"
	}
	if p.IsDraft == nil || !p.reviewsKnown() {
		return statusUnknown, "GitHub's answer was incomplete"
	}
	if p.Mergeable != "MERGEABLE" {
		return statusUnknown, "GitHub has not worked out yet whether it can be merged"
	}
	switch p.MergeStateStatus {
	case "BLOCKED":
		return statusBlocked, "A rule of the repository prevents the merge, such as a missing review"
	case "BEHIND":
		return statusBlocked, "The branch must be updated first"
	case "UNSTABLE":
		return statusUnknown, "GitHub reports a check that did not pass, but the token cannot see which"
	case "CLEAN", "HAS_HOOKS":
	default:
		return statusUnknown, "GitHub has not worked out yet whether it can be merged"
	}
	if p.checks == checksNone {
		return statusReady, "It can be merged; it has no checks"
	}
	return statusReady, "It can be merged and all checks passed"
}

// reviewsKnown reports whether every review has a state we understand.
func (p *pull) reviewsKnown() bool {
	if p.Reviews == nil {
		return false
	}
	for _, r := range p.Reviews.Nodes {
		switch r.State {
		case "APPROVED", "CHANGES_REQUESTED", "COMMENTED", "DISMISSED", "PENDING":
		default:
			return false
		}
	}
	return true
}
