package vimes.main

default result := {"status": "unknown", "reason": "Insufficient evidence for the default branch"}

result := {"status": "not_applicable", "reason": "Repository has no default branch"} if {
	input.repository.default_branch == null
} else := {"status": "pass", "reason": "New pushes dismiss stale approvals"} if {
	input.repository.branch.dismiss_stale_reviews == true
} else := {"status": "fail", "reason": "New pushes keep earlier approvals"} if {
	input.repository.branch.dismiss_stale_reviews == false
}
