package policy

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const validPolicy = `package vimes.main

result := {"status": "pass", "reason": "branch protection is active"} if input.enforced
result := {"status": "fail", "reason": "branch protection is not active"} if not input.enforced
`

func TestEvaluateValidResult(t *testing.T) {
	evaluator := compilePolicy(t, validPolicy, DefaultLimits())

	result, err := evaluator.Evaluate(context.Background(), []byte(`{"enforced":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusPass || result.Reason != "branch protection is active" {
		t.Fatalf("unexpected result: %#v", result)
	}
}

func TestRejectsUndefinedAndInvalidResults(t *testing.T) {
	tests := []struct {
		name   string
		policy string
		input  string
	}{
		{
			name:   "undefined",
			policy: "package vimes.main\nresult := {\"status\": \"pass\", \"reason\": \"ok\"} if input.enabled",
			input:  `{"enabled":false}`,
		},
		{
			name:   "unknown status",
			policy: "package vimes.main\nresult := {\"status\": \"maybe\", \"reason\": \"invalid\"}",
			input:  `{}`,
		},
		{
			name:   "missing reason",
			policy: "package vimes.main\nresult := {\"status\": \"pass\"}",
			input:  `{}`,
		},
		{
			name:   "extra field",
			policy: "package vimes.main\nresult := {\"status\": \"pass\", \"reason\": \"ok\", \"extra\": true}",
			input:  `{}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			evaluator := compilePolicy(t, test.policy, DefaultLimits())
			if _, err := evaluator.Evaluate(context.Background(), []byte(test.input)); err == nil {
				t.Fatal("expected invalid result error")
			}
		})
	}
}

func TestCompileRejectsDisabledNetworkBuiltins(t *testing.T) {
	tests := []struct {
		name   string
		module string
	}{
		{
			name: "http.send",
			module: `package vimes.main
result := {"status": "pass", "reason": "unexpected"} if {
	http.send({"method": "GET", "url": "https://example.invalid"}, _)
}
`,
		},
		{
			name: "net.lookup_ip_addr",
			module: `package vimes.main
result := {"status": "pass", "reason": "unexpected"} if net.lookup_ip_addr("example.invalid", _)
`,
		},
	}
	for _, test := range tests {
		_, err := Compile(context.Background(), test.module, DefaultLimits())
		if err == nil || !strings.Contains(err.Error(), "undefined function "+test.name) {
			t.Fatalf("expected %s to be unavailable, got %v", test.name, err)
		}
	}
}

func TestCompileRejectsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := Compile(ctx, validPolicy, DefaultLimits()); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled context error, got %v", err)
	}
}

func TestStrictBuiltinErrorsAreReturned(t *testing.T) {
	policy := `package vimes.main
result := {"status": "pass", "reason": json.unmarshal("{")}
`
	evaluator := compilePolicy(t, policy, DefaultLimits())

	if _, err := evaluator.Evaluate(context.Background(), []byte(`{}`)); err == nil {
		t.Fatal("expected strict built-in error")
	}
}

func TestInputAndPolicyLimits(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxPolicyBytes = len(validPolicy) - 1
	if _, err := Compile(context.Background(), validPolicy, limits); err == nil {
		t.Fatal("expected policy size error")
	}

	limits = DefaultLimits()
	limits.MaxInputBytes = 2
	evaluator := compilePolicy(t, validPolicy, limits)
	if _, err := evaluator.Evaluate(context.Background(), []byte(`{"enforced":true}`)); err == nil {
		t.Fatal("expected input size error")
	}

	if _, err := evaluator.Evaluate(context.Background(), []byte(`{} {}`)); err == nil {
		t.Fatal("expected trailing JSON value error")
	}
}

func TestEvaluationDeadline(t *testing.T) {
	limits := DefaultLimits()
	limits.EvalTimeout = time.Nanosecond
	module := `package vimes.main
result := {"status": "pass", "reason": "enumerated"} if count([n | some n in input.values]) == 100001
`
	evaluator := compilePolicy(t, module, limits)
	input := `{"values":[` + strings.Repeat("1,", 100000) + `1]}`

	_, err := evaluator.Evaluate(context.Background(), []byte(input))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
}

func TestRejectsInvalidLimits(t *testing.T) {
	limits := DefaultLimits()
	limits.EvalTimeout = maxEvaluation + time.Nanosecond
	_, err := Compile(context.Background(), validPolicy, limits)
	if err == nil || !strings.Contains(err.Error(), "evaluation timeout") {
		t.Fatalf("expected evaluation timeout validation error, got %v", err)
	}
}

func compilePolicy(t *testing.T, module string, limits Limits) *Evaluator {
	t.Helper()
	evaluator, err := Compile(context.Background(), module, limits)
	if err != nil {
		t.Fatal(err)
	}
	return evaluator
}
