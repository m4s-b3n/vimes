package vimes.main

default result := {"status": "unknown", "reason": "Insufficient evidence for the default branch"}

result := {"status": "not_applicable", "reason": "Repository has no default branch"} if {
	input.repository.default_branch == null
} else := {"status": "pass", "reason": "Status checks must pass before merging"} if {
	input.repository.branch.status_checks_required == true
} else := {"status": "fail", "reason": "No required status checks"} if {
	input.repository.branch.status_checks_required == false
}
