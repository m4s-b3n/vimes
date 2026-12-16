package githubclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
)

func TestFetchListFollowsPagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			t.Fatalf("unexpected method %s", request.Method)
		}
		if request.URL.Query().Get("per_page") != "100" {
			t.Errorf("unexpected page size: %s", request.URL.Query().Get("per_page"))
		}
		switch request.URL.Query().Get("page") {
		case "1":
			writer.Header().Set("Link", fmt.Sprintf("<%s/api/v3/orgs/example/teams?per_page=100&page=2>; rel=\"next\"", serverURL(request)))
			if _, err := writer.Write([]byte(`[{"slug":"team-one"}]`)); err != nil {
				t.Error(err)
			}
		case "2":
			if _, err := writer.Write([]byte(`[{"slug":"team-two"}]`)); err != nil {
				t.Error(err)
			}
		default:
			t.Errorf("unexpected page: %s", request.URL.Query().Get("page"))
		}
	}))
	defer server.Close()

	client := testAPIClient(t, server)
	evidence := (&Client{api: client}).fetchList(context.Background(), "orgs/example/teams", "", 0)
	if evidence.Status != EvidenceAvailable || !evidence.Complete || evidence.Pages != 2 {
		t.Fatalf("unexpected pagination evidence: %+v", evidence)
	}
	if got, want := string(evidence.Data), `[{"slug":"team-one"},{"slug":"team-two"}]`; got != want {
		t.Fatalf("unexpected page data: got %s, want %s", got, want)
	}
}

func TestFetchListReportsForbiddenWithoutClaimingCompleteness(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusForbidden)
		if _, err := writer.Write([]byte(`{"message":"Resource not accessible by integration"}`)); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()

	client := testAPIClient(t, server)
	evidence := (&Client{api: client}).fetchList(context.Background(), "orgs/example/actions/runners", "runners", 0)
	if evidence.Status != EvidenceForbidden {
		t.Fatalf("expected forbidden status, got %q", evidence.Status)
	}
	if evidence.Complete || evidence.HTTPStatus != http.StatusForbidden {
		t.Fatalf("forbidden evidence must remain incomplete: %+v", evidence)
	}
}

func TestFetchListPreservesPartialDataOnLaterPageFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Query().Get("page") == "1" {
			writer.Header().Set("Link", fmt.Sprintf("<%s/api/v3/orgs/example/teams?per_page=100&page=2>; rel=\"next\"", serverURL(request)))
			if _, err := writer.Write([]byte(`[{"slug":"team-one"}]`)); err != nil {
				t.Error(err)
			}
			return
		}
		writer.WriteHeader(http.StatusForbidden)
		if _, err := writer.Write([]byte(`{"message":"denied"}`)); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()

	client := testAPIClient(t, server)
	evidence := (&Client{api: client}).fetchList(context.Background(), "orgs/example/teams", "", 0)
	if evidence.Status != EvidenceForbidden || evidence.Complete || evidence.Pages != 2 {
		t.Fatalf("unexpected partial evidence: %+v", evidence)
	}
	if got, want := string(evidence.Data), `[{"slug":"team-one"}]`; got != want {
		t.Fatalf("partial data was not preserved: got %s, want %s", got, want)
	}
}

func TestFetchListStopsOnRepeatedPageLink(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Link", fmt.Sprintf("<%s/api/v3/orgs/example/teams?per_page=100&page=2>; rel=\"next\"", serverURL(request)))
		if _, err := writer.Write([]byte(`[{"slug":"team"}]`)); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()

	client := testAPIClient(t, server)
	evidence := (&Client{api: client}).fetchList(context.Background(), "orgs/example/teams", "", 0)
	if evidence.Status != EvidenceInvalidResponse || evidence.Complete || evidence.Pages != 2 {
		t.Fatalf("repeated page link was not rejected: %+v", evidence)
	}
}

func TestStatusForErrorKeepsMissingEvidenceAmbiguous(t *testing.T) {
	response := &github.Response{Response: &http.Response{StatusCode: http.StatusNotFound}}
	if got := statusForError(response, fmt.Errorf("branch protection was not found")); got != EvidenceNotFound {
		t.Fatalf("404 must remain ambiguous, got %q", got)
	}
}

func TestStatusForErrorSeparatesRequestErrorsFromTransientFailures(t *testing.T) {
	response := &github.Response{Response: &http.Response{StatusCode: http.StatusBadRequest}}
	if got := statusForError(response, fmt.Errorf("invalid request")); got != EvidenceRequestError {
		t.Fatalf("expected request-error status, got %q", got)
	}
}

func TestStatusForErrorRecognizesRateLimitedForbiddenResponse(t *testing.T) {
	httpResponse := &http.Response{
		StatusCode: http.StatusForbidden,
		Header:     make(http.Header),
	}
	httpResponse.Header.Set("X-RateLimit-Remaining", "0")
	response := &github.Response{Response: httpResponse}
	if got := statusForError(response, fmt.Errorf("API request failed")); got != EvidenceRateLimited {
		t.Fatalf("expected rate-limited status, got %q", got)
	}
}

func TestRecordResponseCapturesQuotaMetadata(t *testing.T) {
	resetAt := time.Date(2026, time.December, 15, 12, 0, 0, 0, time.UTC)
	response := &github.Response{
		Response: &http.Response{StatusCode: http.StatusOK},
		Rate: github.Rate{
			Limit:     5000,
			Remaining: 4990,
			Used:      10,
			Resource:  "core",
			Reset:     github.Timestamp{Time: resetAt},
		},
	}
	var evidence Evidence
	recordResponse(&evidence, response)
	if evidence.HTTPStatus != http.StatusOK || evidence.RateLimit == nil {
		t.Fatalf("response metadata was not recorded: %+v", evidence)
	}
	if evidence.RateLimit.Remaining != 4990 || !evidence.RateLimit.ResetAt.Equal(resetAt) {
		t.Fatalf("unexpected quota metadata: %+v", evidence.RateLimit)
	}
}

func TestCollectWorkflowJobsCapsRunDetails(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		if request.Method != http.MethodGet {
			t.Fatalf("unexpected method %s", request.Method)
		}
		if _, err := writer.Write([]byte(`{"total_count":0,"jobs":[]}`)); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()

	runs := make([]map[string]int64, workflowJobRunLimit+2)
	for i := range runs {
		runs[i] = map[string]int64{"id": int64(i + 1)}
	}
	data, err := json.Marshal(runs)
	if err != nil {
		t.Fatal(err)
	}
	client := &Client{api: testAPIClient(t, server)}
	jobs := client.collectWorkflowJobs(context.Background(), "repos/example/repo", Evidence{
		Status: EvidenceAvailable,
		Data:   data,
	})
	if len(jobs) != workflowJobRunLimit || requests != workflowJobRunLimit {
		t.Fatalf("expected %d bounded job requests, got %d records and %d requests", workflowJobRunLimit, len(jobs), requests)
	}
	for i, job := range jobs {
		if job.WorkflowRunID != int64(i+1) || job.Jobs.Status != EvidenceAvailable || !job.Jobs.Complete {
			t.Fatalf("unexpected job evidence at index %d: %+v", i, job)
		}
	}
}

func testAPIClient(t *testing.T, server *httptest.Server) *github.Client {
	t.Helper()
	client, err := github.NewClient(
		github.WithEnterpriseURLs(server.URL+"/api/v3/", server.URL+"/api/v3/uploads/"),
		github.WithHTTPClient(server.Client()),
	)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func serverURL(request *http.Request) string {
	return "http://" + request.Host
}

func TestLegacyProtectionDistinguishesAbsentFromHidden(t *testing.T) {
	for message, want := range map[string]EvidenceStatus{
		"Branch not protected": EvidenceAbsent,
		"Not Found":            EvidenceNotFound,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusNotFound)
			_, _ = fmt.Fprintf(writer, `{"message":%q}`, message)
		}))
		client := &Client{api: testAPIClient(t, server)}
		evidence := client.fetchObjectOrAbsent(context.Background(), "repos/o/r/branches/main/protection", branchNotProtected)
		server.Close()
		if evidence.Status != want || evidenceComplete(evidence) != (want == EvidenceAbsent) {
			t.Errorf("%s: got %+v", message, evidence)
		}
	}
}
