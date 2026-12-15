package githubclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/bradleyfalzon/ghinstallation/v2"
	githubv88 "github.com/google/go-github/v88/github"
	"github.com/google/go-github/v93/github"
)

const requestTimeout = 15 * time.Second

type Config struct {
	RequestBudget      int
	ReadBranchMetadata bool
	AppID              int64
	Organization       string
	PrivateKeyPath     string
	// Cache enables conditional requests when set.
	Cache *ResponseCache
}

type Client struct {
	repositories installationRepositoryLister
	api          *github.Client
	organization string
	baseHTTP     *http.Transport
	budget       *requestBudget
}

type installationRepositoryLister interface {
	ListRepos(context.Context, *github.ListOptions) (*github.ListRepositories, *github.Response, error)
}

func New(ctx context.Context, config Config) (*Client, error) {
	config.Organization = strings.TrimSpace(config.Organization)
	config.PrivateKeyPath = strings.TrimSpace(config.PrivateKeyPath)
	if config.AppID <= 0 {
		return nil, errors.New("GitHub App ID must be positive")
	}
	if config.Organization == "" {
		return nil, errors.New("GitHub organization is required")
	}
	if config.PrivateKeyPath == "" {
		return nil, errors.New("GitHub App private-key path is required")
	}

	defaultTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, errors.New("default HTTP transport is not an *http.Transport")
	}
	baseHTTP := defaultTransport.Clone()
	var transport http.RoundTripper = baseHTTP
	var budget *requestBudget
	if config.RequestBudget > 0 {
		budget = &requestBudget{base: baseHTTP, left: config.RequestBudget}
		transport = budget
	}
	appTransport, err := ghinstallation.NewAppsTransportKeyFromFile(
		transport,
		config.AppID,
		config.PrivateKeyPath,
	)
	if err != nil {
		baseHTTP.CloseIdleConnections()
		return nil, fmt.Errorf("load GitHub App credentials: %w", err)
	}
	appHTTP := &http.Client{Transport: appTransport, Timeout: requestTimeout}
	tokenHTTP := &http.Client{Transport: transport, Timeout: requestTimeout}
	appTransport.Client = tokenHTTP

	appAPI, err := github.NewClient(github.WithHTTPClient(appHTTP))
	if err != nil {
		baseHTTP.CloseIdleConnections()
		return nil, fmt.Errorf("create GitHub App API client: %w", err)
	}
	installationID, err := findInstallation(ctx, appAPI, config.Organization)
	if err != nil {
		baseHTTP.CloseIdleConnections()
		return nil, err
	}

	installationTransport := ghinstallation.NewFromAppsTransport(appTransport, installationID)
	installationTransport.InstallationTokenOptions = &githubv88.InstallationTokenOptions{
		Permissions: &githubv88.InstallationPermissions{
			Actions:                       stringPointer("read"),
			Administration:                stringPointer("read"),
			Members:                       stringPointer("read"),
			Metadata:                      stringPointer("read"),
			OrganizationSelfHostedRunners: stringPointer("read"),
		},
	}
	if config.ReadBranchMetadata {
		installationTransport.InstallationTokenOptions.Permissions.Contents = stringPointer("read")
	}
	var installRoundTripper http.RoundTripper = installationTransport
	if config.Cache != nil {
		// Above the auth layer so validators are sent with the installation token.
		installRoundTripper = config.Cache.Transport(installationTransport)
	}
	installHTTP := &http.Client{Transport: installRoundTripper, Timeout: requestTimeout}
	installationTransport.Client = tokenHTTP

	api, err := github.NewClient(github.WithHTTPClient(installHTTP))
	if err != nil {
		baseHTTP.CloseIdleConnections()
		return nil, fmt.Errorf("create GitHub installation API client: %w", err)
	}
	return &Client{
		repositories: api.Apps,
		api:          api,
		organization: config.Organization,
		baseHTTP:     baseHTTP,
		budget:       budget,
	}, nil
}

func findInstallation(ctx context.Context, client *github.Client, organization string) (int64, error) {
	options := &github.ListOptions{PerPage: 100}
	var installationID int64
	seenPages := make(map[int]struct{})
	for {
		if _, seen := seenPages[options.Page]; seen {
			return 0, errors.New("GitHub returned a repeated App installation page")
		}
		seenPages[options.Page] = struct{}{}
		installations, response, err := client.Apps.ListInstallations(ctx, options)
		if err != nil {
			return 0, fmt.Errorf("list GitHub App installations: %w", err)
		}
		if response == nil {
			return 0, errors.New("list GitHub App installations returned no response metadata")
		}
		for _, installation := range installations {
			if installation == nil || installation.Account == nil {
				continue
			}
			if !strings.EqualFold(installation.Account.GetLogin(), organization) {
				continue
			}
			if installation.ID == nil || installation.GetID() <= 0 {
				return 0, errors.New("target organization installation has no valid ID")
			}
			if installationID != 0 {
				return 0, fmt.Errorf("multiple GitHub App installations found for organization %q", organization)
			}
			installationID = installation.GetID()
		}
		if response.NextPage == 0 {
			break
		}
		if response.NextPage < 0 {
			return 0, errors.New("GitHub returned an invalid App installation page link")
		}
		options.Page = response.NextPage
	}
	if installationID == 0 {
		return 0, fmt.Errorf("GitHub App is not installed on organization %q", organization)
	}
	return installationID, nil
}

func (c *Client) Close() {
	if c.baseHTTP != nil {
		c.baseHTTP.CloseIdleConnections()
	}
}

// ResetRequestBudget starts a fresh per-collection budget while retaining
// the installation transport and its in-memory token cache.
func (c *Client) ResetRequestBudget(limit int) {
	if c.budget != nil {
		c.budget.reset(limit)
	}
}

func stringPointer(value string) *string {
	return &value
}
