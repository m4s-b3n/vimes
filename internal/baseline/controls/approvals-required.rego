package vimes.main

approvals := input.repository.branch.required_approvals

minimum := input.parameters.minApprovals

default result := {"status": "unknown", "reason": "Insufficient evidence for required approvals"}

result := {"status": "not_applicable", "reason": "Repository has no default branch"} if {
	input.repository.default_branch == null
} else := {"status": "pass", "reason": sprintf("%d approvals required (minimum %d)", [approvals, minimum])} if {
	is_number(approvals)
	approvals >= minimum
} else := {"status": "fail", "reason": sprintf("%d approvals required (minimum %d)", [approvals, minimum])} if {
	is_number(approvals)
}
