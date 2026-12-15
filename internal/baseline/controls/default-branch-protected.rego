package vimes.main

b := input.repository.branch

default result := {"status": "unknown", "reason": "Insufficient evidence to establish default-branch protection"}

result := {"status": "not_applicable", "reason": "Repository has no default branch"} if {
	input.repository.default_branch == null
} else := {"status": "pass", "reason": "Rulesets apply active rules to the default branch"} if {
	is_number(b.active_rules)
	b.active_rules > 0
} else := {"status": "pass", "reason": "Legacy branch protection is configured"} if {
	b.legacy_protection == true
} else := {"status": "fail", "reason": "No rulesets or legacy protection apply to the default branch"} if {
	b.active_rules == 0
	b.legacy_protection == false
} else := {"status": "fail", "reason": "Branch metadata reports unprotected and no active rules apply"} if {
	b.active_rules == 0
	b.protected == false
}
