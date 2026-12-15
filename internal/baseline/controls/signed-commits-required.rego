package vimes.main

default result := {"status": "unknown", "reason": "Insufficient evidence for the default branch"}

result := {"status": "not_applicable", "reason": "Repository has no default branch"} if {
	input.repository.default_branch == null
} else := {"status": "pass", "reason": "Signed commits are required"} if {
	input.repository.branch.signed_commits_required == true
} else := {"status": "fail", "reason": "Unsigned commits are accepted"} if {
	input.repository.branch.signed_commits_required == false
}
