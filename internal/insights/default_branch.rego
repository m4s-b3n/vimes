package vimes.main

default result := {"status": "unknown", "reason": "Insufficient evidence to establish default-branch protection"}

result := {"status": "not_applicable", "reason": "Archived repository"} if {
	input.archived
} else := {"status": "pass", "reason": "GitHub reports active rules for the default branch"} if {
	is_number(input.active_rules)
	input.active_rules > 0
} else := {"status": "pass", "reason": "GitHub returned legacy branch protection settings"} if {
	input.legacy_available
} else := {"status": "fail", "reason": "Branch metadata reports unprotected and no active rules apply"} if {
	input.active_rules == 0
	input.branch_protected == false
}
