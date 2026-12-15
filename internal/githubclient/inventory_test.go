package githubclient

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/google/go-github/v93/github"
)

type repositoryPage struct {
	repositories *github.ListRepositories
	response     *github.Response
	err          error
}

type fakeRepositoryLister struct {
	pages []repositoryPage
	calls int
}

func (f *fakeRepositoryLister) ListRepos(_ context.Context, options *github.ListOptions) (*github.ListRepositories, *github.Response, error) {
	if options.PerPage != 100 {
		return nil, nil, errors.New("unexpected page size")
	}
	expectedPage := 0
	if f.calls > 0 {
		expectedPage = f.pages[f.calls-1].response.NextPage
	}
	if options.Page != expectedPage {
		return nil, nil, errors.New("unexpected page number")
	}
	if f.calls >= len(f.pages) {
		return nil, nil, errors.New("unexpected extra page request")
	}
	page := f.pages[f.calls]
	f.calls++
	return page.repositories, page.response, page.err
}

func TestListInstalledRepositoriesFollowsPagination(t *testing.T) {
	lister := &fakeRepositoryLister{pages: []repositoryPage{
		{
			repositories: &github.ListRepositories{Repositories: []*github.Repository{testRepository(1, "repo-one")}},
			response:     testResponse(2),
		},
		{
			repositories: &github.ListRepositories{Repositories: []*github.Repository{testRepository(2, "repo-two")}},
			response:     testResponse(0),
		},
	}}

	inventory, err := listInstalledRepositories(context.Background(), lister)
	if err != nil {
		t.Fatal(err)
	}
	if !inventory.Complete {
		t.Fatal("expected complete inventory")
	}
	if lister.calls != 2 {
		t.Fatalf("expected 2 page requests, got %d", lister.calls)
	}
	if got, want := []string{inventory.Repositories[0].FullName, inventory.Repositories[1].FullName}, []string{"org/repo-one", "org/repo-two"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected repositories: got %v, want %v", got, want)
	}
}

func TestListInstalledRepositoriesMarksPartialOnPageError(t *testing.T) {
	lister := &fakeRepositoryLister{pages: []repositoryPage{
		{
			repositories: &github.ListRepositories{Repositories: []*github.Repository{testRepository(1, "repo-one")}},
			response:     testResponse(2),
		},
		{err: errors.New("permission denied")},
	}}

	inventory, err := listInstalledRepositories(context.Background(), lister)
	if err == nil {
		t.Fatal("expected page error")
	}
	if inventory.Complete {
		t.Fatal("partial inventory must not be marked complete")
	}
	if len(inventory.Repositories) != 1 {
		t.Fatalf("expected to retain the first page, got %d repositories", len(inventory.Repositories))
	}
}

func TestListInstalledRepositoriesRejectsMissingMetadata(t *testing.T) {
	lister := &fakeRepositoryLister{pages: []repositoryPage{{
		repositories: &github.ListRepositories{Repositories: []*github.Repository{{Name: github.String("incomplete")}}},
		response:     testResponse(0),
	}}}

	inventory, err := listInstalledRepositories(context.Background(), lister)
	if err == nil {
		t.Fatal("expected metadata error")
	}
	if inventory.Complete {
		t.Fatal("invalid inventory must not be marked complete")
	}
}

func TestListInstalledRepositoriesStopsOnRepeatedPage(t *testing.T) {
	lister := &fakeRepositoryLister{pages: []repositoryPage{
		{
			repositories: &github.ListRepositories{Repositories: []*github.Repository{testRepository(1, "repo-one")}},
			response:     testResponse(2),
		},
		{
			repositories: &github.ListRepositories{Repositories: []*github.Repository{testRepository(2, "repo-two")}},
			response:     testResponse(2),
		},
	}}

	inventory, err := listInstalledRepositories(context.Background(), lister)
	if err == nil {
		t.Fatal("expected repeated-page error")
	}
	if inventory.Complete || inventory.Pages != 2 || lister.calls != 2 {
		t.Fatalf("unexpected repeated-page result: inventory=%+v calls=%d", inventory, lister.calls)
	}
}

func testRepository(id int64, name string) *github.Repository {
	return &github.Repository{
		ID:            github.Int64(id),
		Name:          github.String(name),
		FullName:      github.String("org/" + name),
		Private:       github.Bool(false),
		Archived:      github.Bool(false),
		DefaultBranch: github.String("main"),
	}
}

func testResponse(nextPage int) *github.Response {
	return &github.Response{
		Response: &http.Response{StatusCode: http.StatusOK},
		NextPage: nextPage,
	}
}
