package vimes.main

default result := {"status": "unknown", "reason": "Insufficient evidence for the default branch"}

result := {"status": "not_applicable", "reason": "Repository has no default branch"} if {
	input.repository.default_branch == null
} else := {"status": "pass", "reason": "Force pushes are blocked"} if {
	input.repository.branch.force_push_blocked == true
} else := {"status": "fail", "reason": "Force pushes are allowed"} if {
	input.repository.branch.force_push_blocked == false
}
