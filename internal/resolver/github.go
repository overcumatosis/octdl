package resolver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	UserAgent     = "octdl"
	githubAPIBase = "https://api.github.com"
)

var ErrNotFound = errors.New("not found")

type Asset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
	ContentType        string `json:"content_type"`
}

type Release struct {
	TagName    string  `json:"tag_name"`
	Name       string  `json:"name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []Asset `json:"assets"`
}

type Repo struct {
	Name            string `json:"name"`
	FullName        string `json:"full_name"`
	Description     string `json:"description"`
	HTMLURL         string `json:"html_url"`
	StargazersCount int    `json:"stargazers_count"`
	Owner           struct {
		Login string `json:"login"`
	} `json:"owner"`
}

type RateInfo struct {
	Limit     int   `json:"limit"`
	Remaining int   `json:"remaining"`
	Reset     int64 `json:"reset"`
}

type RateLimit struct {
	Resources struct {
		Core   RateInfo `json:"core"`
		Search RateInfo `json:"search"`
	} `json:"resources"`
}

type APIError struct {
	Status    int
	URL       string
	Message   string
	Remaining int
	Reset     time.Time
}

func (e *APIError) Error() string {
	message := strings.TrimSpace(e.Message)
	if message == "" {
		message = http.StatusText(e.Status)
	}
	if e.Remaining == 0 && !e.Reset.IsZero() {
		return fmt.Sprintf("GitHub API %s (HTTP %d), rate limit exhausted until %s", message, e.Status, e.Reset.Local().Format(time.RFC3339))
	}
	return fmt.Sprintf("GitHub API %s (HTTP %d)", message, e.Status)
}

func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.Is(err, ErrNotFound) || (errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound)
}

type GitHubClient struct {
	HTTP    *http.Client
	BaseURL string
	Token   string
	repos   map[string][]Repo
}

func NewGitHub(token string) *GitHubClient {
	return NewGitHubWithClient(DefaultHTTPClient(), githubAPIBase, token)
}

func NewGitHubWithClient(client *http.Client, baseURL, token string) *GitHubClient {
	if client == nil {
		client = DefaultHTTPClient()
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = githubAPIBase
	}
	return &GitHubClient{
		HTTP:    client,
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   strings.TrimSpace(token),
		repos:   map[string][]Repo{},
	}
}

func DefaultHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyFromEnvironment
	return &http.Client{Transport: transport, Timeout: 30 * time.Second}
}

func (c *GitHubClient) doJSON(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("GitHub request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		apiErr := &APIError{
			Status:    resp.StatusCode,
			URL:       req.URL.String(),
			Message:   strings.TrimSpace(string(body)),
			Remaining: parseHeaderInt(resp.Header.Get("X-RateLimit-Remaining")),
		}
		if reset := parseHeaderInt64(resp.Header.Get("X-RateLimit-Reset")); reset > 0 {
			apiErr.Reset = time.Unix(reset, 0)
		}
		if resp.StatusCode == http.StatusNotFound {
			return fmt.Errorf("%w: %v", ErrNotFound, apiErr)
		}
		return apiErr
	}

	limited := io.LimitReader(resp.Body, 8<<20)
	if err := json.NewDecoder(limited).Decode(out); err != nil {
		return fmt.Errorf("decode GitHub response: %w", err)
	}
	return nil
}

func (c *GitHubClient) LatestRelease(ctx context.Context, owner, repo string) (*Release, error) {
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/releases/latest"
	var release Release
	if err := c.doJSON(ctx, path, &release); err != nil {
		return nil, err
	}
	if release.TagName == "" {
		return nil, fmt.Errorf("release for %s/%s has no tag", owner, repo)
	}
	return &release, nil
}

// LatestReleaseFor resolves a repository case-insensitively and returns its
// latest release. The direct lookup already works for most repositories; the
// owner listing is a fallback for repositories whose casing differs.
func (c *GitHubClient) LatestReleaseFor(ctx context.Context, owner, repo string) (*Release, error) {
	release, err := c.LatestRelease(ctx, owner, repo)
	if err == nil {
		return release, nil
	}
	if !IsNotFound(err) {
		return nil, err
	}
	repos, listErr := c.Repos(ctx, owner)
	if listErr != nil {
		return nil, err
	}
	for _, candidate := range repos {
		if strings.EqualFold(candidate.Name, repo) {
			return c.LatestRelease(ctx, owner, candidate.Name)
		}
	}
	return nil, err
}

func (c *GitHubClient) Repos(ctx context.Context, owner string) ([]Repo, error) {
	if cached, ok := c.repos[strings.ToLower(owner)]; ok {
		return cached, nil
	}
	path := "/users/" + url.PathEscape(owner) + "/repos?per_page=100&type=public"
	var repos []Repo
	if err := c.doJSON(ctx, path, &repos); err != nil {
		return nil, err
	}
	c.repos[strings.ToLower(owner)] = repos
	return repos, nil
}

func (c *GitHubClient) SearchRepos(ctx context.Context, query string) ([]Repo, error) {
	path := "/search/repositories?q=" + url.QueryEscape(query) + "&sort=stars&order=desc&per_page=10"
	var response struct {
		Items []Repo `json:"items"`
	}
	if err := c.doJSON(ctx, path, &response); err != nil {
		return nil, err
	}
	return response.Items, nil
}

func (c *GitHubClient) RateLimit(ctx context.Context) (*RateLimit, error) {
	var limit RateLimit
	if err := c.doJSON(ctx, "/rate_limit", &limit); err != nil {
		return nil, err
	}
	return &limit, nil
}

func parseHeaderInt(value string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(value))
	return n
}

func parseHeaderInt64(value string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return n
}
