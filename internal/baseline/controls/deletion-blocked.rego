package vimes.main

default result := {"status": "unknown", "reason": "Insufficient evidence for the default branch"}

result := {"status": "not_applicable", "reason": "Repository has no default branch"} if {
	input.repository.default_branch == null
} else := {"status": "pass", "reason": "Branch deletion is blocked"} if {
	input.repository.branch.deletion_blocked == true
} else := {"status": "fail", "reason": "The default branch can be deleted"} if {
	input.repository.branch.deletion_blocked == false
}
