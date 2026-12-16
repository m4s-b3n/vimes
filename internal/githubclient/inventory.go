package githubclient

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/go-github/v93/github"
)

type Repository struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	FullName      string  `json:"full_name"`
	Private       bool    `json:"private"`
	Visibility    string  `json:"visibility,omitempty"`
	Archived      bool    `json:"archived"`
	DefaultBranch *string `json:"default_branch"`
}

type Inventory struct {
	Repositories []Repository
	Complete     bool
	Pages        int
}

func (c *Client) ListInstalledRepositories(ctx context.Context) (Inventory, error) {
	return listInstalledRepositories(ctx, c.repositories)
}

func listInstalledRepositories(ctx context.Context, lister installationRepositoryLister) (Inventory, error) {
	inventory := Inventory{Repositories: make([]Repository, 0), Complete: false}
	options := &github.ListOptions{PerPage: 100}
	seenPages := make(map[int]struct{})

	for {
		if _, seen := seenPages[options.Page]; seen {
			return inventory, errors.New("GitHub returned a repeated repository inventory page")
		}
		seenPages[options.Page] = struct{}{}
		page, response, err := lister.ListRepos(ctx, options)
		if err != nil {
			return inventory, fmt.Errorf("list installation repositories: %w", err)
		}
		if page == nil || response == nil {
			return inventory, errors.New("list installation repositories returned an incomplete response")
		}
		inventory.Pages++
		for _, repository := range page.Repositories {
			if repository == nil || repository.ID == nil || repository.Name == nil ||
				repository.FullName == nil || repository.Private == nil || repository.Archived == nil {
				return inventory, errors.New("GitHub returned a repository with missing required metadata")
			}
			inventory.Repositories = append(inventory.Repositories, Repository{
				ID:            repository.GetID(),
				Name:          repository.GetName(),
				FullName:      repository.GetFullName(),
				Private:       repository.GetPrivate(),
				Visibility:    visibility(repository),
				Archived:      repository.GetArchived(),
				DefaultBranch: repository.DefaultBranch,
			})
		}
		if response.NextPage == 0 {
			inventory.Complete = true
			return inventory, nil
		}
		if response.NextPage < 0 {
			return inventory, errors.New("GitHub returned an invalid repository inventory page link")
		}
		options.Page = response.NextPage
	}
}

// visibility falls back to the private flag when GitHub omits the field.
func visibility(repository *github.Repository) string {
	if value := repository.GetVisibility(); value != "" {
		return value
	}
	if repository.GetPrivate() {
		return "private"
	}
	return "public"
}
