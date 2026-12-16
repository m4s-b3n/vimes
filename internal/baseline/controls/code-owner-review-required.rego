package vimes.main

default result := {"status": "unknown", "reason": "Insufficient evidence for the default branch"}

result := {"status": "not_applicable", "reason": "Repository has no default branch"} if {
	input.repository.default_branch == null
} else := {"status": "pass", "reason": "Code owner review is required"} if {
	input.repository.branch.code_owner_review == true
} else := {"status": "fail", "reason": "Code owner review is not required"} if {
	input.repository.branch.code_owner_review == false
}
