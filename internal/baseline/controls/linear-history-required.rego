package vimes.main

default result := {"status": "unknown", "reason": "Insufficient evidence for the default branch"}

result := {"status": "not_applicable", "reason": "Repository has no default branch"} if {
	input.repository.default_branch == null
} else := {"status": "pass", "reason": "Linear history is required"} if {
	input.repository.branch.linear_history_required == true
} else := {"status": "fail", "reason": "Merge commits are allowed"} if {
	input.repository.branch.linear_history_required == false
}
