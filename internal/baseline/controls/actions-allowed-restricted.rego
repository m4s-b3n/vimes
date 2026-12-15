package vimes.main

actions := input.repository.actions

default result := {"status": "unknown", "reason": "Insufficient evidence for allowed Actions"}

result := {"status": "not_applicable", "reason": "GitHub Actions is disabled"} if {
	actions.enabled == false
} else := {"status": "pass", "reason": sprintf("Allowed Actions are restricted (%s)", [actions.allowed_actions])} if {
	actions.allowed_actions in {"local_only", "selected"}
} else := {"status": "fail", "reason": "All Actions and reusable workflows are allowed"} if {
	actions.allowed_actions == "all"
}
