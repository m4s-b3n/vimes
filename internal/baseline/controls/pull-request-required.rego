package vimes.main

default result := {"status": "unknown", "reason": "Insufficient evidence for the default branch"}

result := {"status": "not_applicable", "reason": "Repository has no default branch"} if {
	input.repository.default_branch == null
} else := {"status": "pass", "reason": "Changes to the default branch require a pull request"} if {
	input.repository.branch.pull_request_required == true
} else := {"status": "fail", "reason": "Direct pushes to the default branch are allowed"} if {
	input.repository.branch.pull_request_required == false
}
