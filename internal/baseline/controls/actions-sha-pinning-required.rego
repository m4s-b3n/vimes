package vimes.main

actions := input.repository.actions

default result := {"status": "unknown", "reason": "Insufficient evidence for Actions SHA pinning"}

result := {"status": "not_applicable", "reason": "GitHub Actions is disabled"} if {
	actions.enabled == false
} else := {"status": "pass", "reason": "Actions must be pinned to a full commit SHA"} if {
	actions.sha_pinning_required == true
} else := {"status": "fail", "reason": "Actions may be referenced by tag or branch"} if {
	actions.sha_pinning_required == false
}
