package githubclient

import (
	"errors"
	"net/http"
	"testing"
)

type budgetTransportFunc func(*http.Request) (*http.Response, error)

func (f budgetTransportFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestRequestBudgetStopsOutboundTraffic(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		want   error
	}{
		{"budget", http.StatusOK, errRequestBudget},
		{"rate limit", http.StatusTooManyRequests, errRateBackoff},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://api.github.com/", nil)
			if err != nil {
				t.Fatal(err)
			}

			calls := 0
			budget := &requestBudget{left: 1, base: budgetTransportFunc(func(*http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: tt.status}, nil
			})}
			if _, err := budget.RoundTrip(request); err != nil {
				t.Fatal(err)
			}

			if _, err := budget.RoundTrip(request); !errors.Is(err, tt.want) || calls != 1 {
				t.Fatalf("got err=%v and %d outbound calls, want %v and one call", err, calls, tt.want)
			}
		})
	}
}

func TestRequestBudgetCanBeResetForNextCollection(t *testing.T) {
	calls := 0
	budget := &requestBudget{left: 1, base: budgetTransportFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusOK}, nil
	})}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://api.github.com/", nil)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := budget.RoundTrip(request); err != nil {
			t.Fatal(err)
		}
		if _, err := budget.RoundTrip(request); !errors.Is(err, errRequestBudget) {
			t.Fatalf("second request = %v, want exhausted budget", err)
		}
		budget.reset(1)
	}
	if calls != 2 {
		t.Fatalf("got %d outbound calls, want 2", calls)
	}
}
