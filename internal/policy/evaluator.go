package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/open-policy-agent/opa/v1/ast"
	"github.com/open-policy-agent/opa/v1/rego"
)

const (
	maxPolicySize = 1 << 20
	maxInputSize  = 1 << 20
	maxEvaluation = 1 * time.Second
)

const query = "data.vimes.main.result"

type Status string

const (
	StatusPass          Status = "pass"
	StatusFail          Status = "fail"
	StatusUnknown       Status = "unknown"
	StatusNotApplicable Status = "not_applicable"
	StatusError         Status = "error"
)

type Result struct {
	Status Status `json:"status"`
	Reason string `json:"reason"`
}

type Limits struct {
	MaxPolicyBytes int
	MaxInputBytes  int
	EvalTimeout    time.Duration
}

func DefaultLimits() Limits {
	return Limits{
		MaxPolicyBytes: maxPolicySize,
		MaxInputBytes:  maxInputSize,
		EvalTimeout:    maxEvaluation,
	}
}

type Evaluator struct {
	query  rego.PreparedEvalQuery
	limits Limits
}

func Compile(ctx context.Context, module string, limits Limits) (*Evaluator, error) {
	if err := validateLimits(limits); err != nil {
		return nil, err
	}
	if len(module) > limits.MaxPolicyBytes {
		return nil, fmt.Errorf("policy size %d exceeds limit %d", len(module), limits.MaxPolicyBytes)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("compile policy: %w", err)
	}

	capabilities := ast.CapabilitiesForThisVersion()
	capabilities.Builtins = filterBuiltins(capabilities.Builtins, "http.send", "net.lookup_ip_addr")

	prepared, err := rego.New(
		rego.Query(query),
		rego.Module("policy.rego", module),
		rego.Capabilities(capabilities),
		rego.StrictBuiltinErrors(true),
	).PrepareForEval(ctx)
	if err != nil {
		return nil, fmt.Errorf("compile policy: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("compile policy: %w", err)
	}
	return &Evaluator{query: prepared, limits: limits}, nil
}

func (e *Evaluator) Evaluate(ctx context.Context, rawInput []byte) (Result, error) {
	input, err := decodeInput(rawInput, e.limits.MaxInputBytes)
	if err != nil {
		return Result{}, err
	}

	evalCtx, cancel := context.WithTimeout(ctx, e.limits.EvalTimeout)
	defer cancel()

	results, err := e.query.Eval(evalCtx, rego.EvalInput(input))
	if err != nil {
		return Result{}, fmt.Errorf("evaluate policy: %w", err)
	}
	if len(results) != 1 || len(results[0].Expressions) != 1 {
		return Result{}, errors.New("policy result is undefined or has an invalid shape")
	}
	result, err := decodeResult(results[0].Expressions[0].Value)
	if err != nil {
		return Result{}, fmt.Errorf("invalid policy result: %w", err)
	}
	return result, nil
}

func validateLimits(limits Limits) error {
	if limits.MaxPolicyBytes <= 0 || limits.MaxPolicyBytes > maxPolicySize {
		return fmt.Errorf("max policy bytes must be between 1 and %d", maxPolicySize)
	}
	if limits.MaxInputBytes <= 0 || limits.MaxInputBytes > maxInputSize {
		return fmt.Errorf("max input bytes must be between 1 and %d", maxInputSize)
	}
	if limits.EvalTimeout <= 0 || limits.EvalTimeout > maxEvaluation {
		return fmt.Errorf("evaluation timeout must be between 0 and %s", maxEvaluation)
	}
	return nil
}

func filterBuiltins(builtins []*ast.Builtin, denied ...string) []*ast.Builtin {
	deniedNames := make(map[string]struct{}, len(denied))
	for _, name := range denied {
		deniedNames[name] = struct{}{}
	}

	filtered := make([]*ast.Builtin, 0, len(builtins))
	for _, builtin := range builtins {
		if _, deny := deniedNames[builtin.Name]; !deny {
			filtered = append(filtered, builtin)
		}
	}
	return filtered
}

func decodeInput(raw []byte, maxBytes int) (map[string]any, error) {
	if len(raw) > maxBytes {
		return nil, fmt.Errorf("input size %d exceeds limit %d", len(raw), maxBytes)
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var input map[string]any
	if err := decoder.Decode(&input); err != nil {
		return nil, fmt.Errorf("decode policy input: %w", err)
	}
	if input == nil {
		return nil, errors.New("policy input must be a JSON object")
	}
	if err := requireJSONEnd(decoder); err != nil {
		return nil, fmt.Errorf("decode policy input: %w", err)
	}
	return input, nil
}

func decodeResult(value any) (Result, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return Result{}, fmt.Errorf("encode result: %w", err)
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var result Result
	if err := decoder.Decode(&result); err != nil {
		return Result{}, err
	}
	if err := requireJSONEnd(decoder); err != nil {
		return Result{}, err
	}
	switch result.Status {
	case StatusPass, StatusFail, StatusUnknown, StatusNotApplicable, StatusError:
	default:
		return Result{}, fmt.Errorf("unsupported status %q", result.Status)
	}
	if strings.TrimSpace(result.Reason) == "" {
		return Result{}, errors.New("reason must be non-empty")
	}
	return result, nil
}

func requireJSONEnd(decoder *json.Decoder) error {
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return err
	}
	return nil
}
