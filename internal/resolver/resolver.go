package resolver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/overcumatosis/octdl/internal/state"
)

type Resolved struct {
	Name         string
	Description  string
	Homepage     string
	Version      string
	Tag          string
	URL          string
	SHA256       string
	AssetName    string
	Kind         AssetKind
	Bin          string
	Bins         []string
	Source       state.Source
	ChecksumURL  string
	ChecksumName string
}

type SearchResult struct {
	Name        string
	Description string
	Version     string
	Source      state.Source
	URL         string
}

type Resolver struct {
	Config state.Config
	HTTP   *http.Client
	GitHub *GitHubClient
}

func New(cfg state.Config) *Resolver {
	return NewWithClient(cfg, DefaultHTTPClient(), "", os.Getenv("GITHUB_TOKEN"))
}

func NewWithClient(cfg state.Config, client *http.Client, githubBase, token string) *Resolver {
	if client == nil {
		client = DefaultHTTPClient()
	}
	return &Resolver{
		Config: cfg,
		HTTP:   client,
		GitHub: NewGitHubWithClient(client, githubBase, token),
	}
}

func (r *Resolver) Resolve(ctx context.Context, raw string) (*Resolved, error) {
	target, err := ParseTarget(raw)
	if err != nil {
		return nil, err
	}
	if target.Kind == GitHubRepo {
		return r.resolveGitHub(ctx, target.Owner, target.Repo)
	}
	return r.resolveShort(ctx, target.Name)
}

func (r *Resolver) resolveShort(ctx context.Context, name string) (*Resolved, error) {
	key, manifest, found, err := r.lookupSite(ctx, name)
	if found {
		return r.resolvedFromManifest(key, manifest)
	}
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}

	var failures []string
	for _, owner := range r.Config.DefaultOwners {
		resolved, fallbackErr := r.resolveGitHub(ctx, owner, name)
		if fallbackErr == nil {
			return resolved, nil
		}
		failures = append(failures, fmt.Sprintf("%s: %v", owner, fallbackErr))
	}
	if len(failures) == 0 {
		return nil, fmt.Errorf("package %q was not found in the site index or default GitHub owners", name)
	}
	if err != nil {
		return nil, fmt.Errorf("package %q was not found; site error: %v; GitHub fallback: %s", name, err, strings.Join(failures, "; "))
	}
	return nil, fmt.Errorf("package %q was not found; GitHub fallback: %s", name, strings.Join(failures, "; "))
}

// ResolvePackage resolves an already installed package against its recorded
// source. It is used by "octdl update".
func (r *Resolver) ResolvePackage(ctx context.Context, pkg state.Package) (*Resolved, error) {
	switch pkg.Source.Type {
	case "github":
		if pkg.Source.Owner == "" || pkg.Source.Repo == "" {
			return nil, fmt.Errorf("installed package %q has an incomplete GitHub source", pkg.Name)
		}
		resolved, err := r.resolveGitHub(ctx, pkg.Source.Owner, pkg.Source.Repo)
		if err != nil {
			return nil, err
		}
		resolved.Name = pkg.Name
		return resolved, nil
	case "site":
		key := pkg.Source.SiteKey
		if key == "" {
			key = pkg.Name
		}
		_, manifest, found, err := r.lookupSite(ctx, key)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, fmt.Errorf("package %q is no longer present in the site index", key)
		}
		resolved, err := r.resolvedFromManifest(key, manifest)
		if err != nil {
			return nil, err
		}
		resolved.Name = pkg.Name
		return resolved, nil
	default:
		return nil, fmt.Errorf("installed package %q has unknown source type %q", pkg.Name, pkg.Source.Type)
	}
}

func (r *Resolver) resolveGitHub(ctx context.Context, owner, repo string) (*Resolved, error) {
	release, err := r.GitHub.LatestReleaseFor(ctx, owner, repo)
	if err != nil {
		return nil, err
	}
	asset, err := SelectAsset(release, repo)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(asset.BrowserDownloadURL) == "" {
		return nil, fmt.Errorf("asset %q has no download URL", asset.Name)
	}

	resolved := &Resolved{
		Name:        repo,
		Description: release.Name,
		Version:     release.TagName,
		Tag:         release.TagName,
		URL:         asset.BrowserDownloadURL,
		AssetName:   asset.Name,
		Kind:        asset.Kind,
		Source:      state.Source{Type: "github", Owner: owner, Repo: repo},
	}
	if asset.Kind == AssetExe {
		resolved.Bins = []string{asset.Name}
		resolved.Bin = asset.Name
	}
	if checksum := FindChecksumAsset(release.Assets, asset.Name); checksum != nil {
		resolved.ChecksumURL = checksum.BrowserDownloadURL
		resolved.ChecksumName = asset.Name
	}
	return resolved, nil
}

func (r *Resolver) lookupSite(ctx context.Context, name string) (string, Manifest, bool, error) {
	index, err := r.fetchIndex(ctx)
	if err != nil {
		return "", Manifest{}, false, err
	}
	return index.Lookup(name)
}

func (r *Resolver) fetchIndex(ctx context.Context) (*Index, error) {
	client := *r.HTTP
	client.Timeout = r.Config.SiteTimeout()

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		timeoutCtx, cancel := context.WithTimeout(ctx, r.Config.SiteTimeout())
		index, err := FetchIndex(timeoutCtx, &client, r.Config.SiteURL)
		cancel()
		if err == nil {
			return index, nil
		}
		lastErr = err
		if ctx.Err() != nil || !retryableSiteError(err) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(250 * time.Millisecond):
		}
	}
	return nil, lastErr
}

func retryableSiteError(err error) bool {
	var statusErr *HTTPStatusError
	if errors.As(err, &statusErr) {
		return statusErr.StatusCode >= 500 || statusErr.StatusCode == 408 || statusErr.StatusCode == 429
	}
	return true
}

func (r *Resolver) resolvedFromManifest(key string, manifest Manifest) (*Resolved, error) {
	if err := validateManifest(key, manifest); err != nil {
		return nil, err
	}
	if strings.TrimSpace(manifest.Version) == "" {
		return nil, fmt.Errorf("package %q has no version in the site index", key)
	}
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(manifest.URL)), ".")
	kind := AssetKind(ext)
	if kind != AssetZip && kind != AssetExe {
		return nil, fmt.Errorf("package %q points to unsupported asset type .%s (only .zip and .exe are supported)", key, ext)
	}
	name := strings.TrimSpace(manifest.Name)
	if name == "" {
		name = key
	}
	bins := manifest.BinNames()
	assetName := path.Base(manifest.URL)
	if parsed, parseErr := url.Parse(manifest.URL); parseErr == nil {
		assetName = path.Base(parsed.Path)
	}
	resolved := &Resolved{
		Name:        name,
		Description: manifest.Description,
		Homepage:    manifest.Homepage,
		Version:     manifest.Version,
		Tag:         manifest.Version,
		URL:         manifest.URL,
		SHA256:      strings.ToLower(manifest.SHA256),
		AssetName:   assetName,
		Kind:        kind,
		Bins:        bins,
		Source:      state.Source{Type: "site", SiteKey: key},
	}
	if len(bins) > 0 {
		resolved.Bin = bins[0]
	}
	return resolved, nil
}

func (r *Resolver) Search(ctx context.Context, query string) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("empty search query")
	}
	var results []SearchResult
	seen := map[string]bool{}
	add := func(result SearchResult) {
		key := result.Source.String() + "|" + strings.ToLower(result.Name)
		if seen[key] {
			return
		}
		seen[key] = true
		results = append(results, result)
	}

	var errs []string
	if index, err := r.fetchIndex(ctx); err == nil {
		for key, manifest := range index.Packages {
			if !matches(query, key, manifest.Name, manifest.Description) {
				continue
			}
			name := manifest.Name
			if name == "" {
				name = key
			}
			url := manifest.Homepage
			if url == "" {
				url = manifest.URL
			}
			add(SearchResult{
				Name:        name,
				Description: manifest.Description,
				Version:     manifest.Version,
				Source:      state.Source{Type: "site", SiteKey: key},
				URL:         url,
			})
		}
	} else {
		errs = append(errs, "site: "+err.Error())
	}

	for _, owner := range r.Config.DefaultOwners {
		repos, err := r.GitHub.Repos(ctx, owner)
		if err != nil {
			errs = append(errs, owner+": "+err.Error())
			continue
		}
		for _, repo := range repos {
			if !matches(query, repo.Name, repo.FullName, repo.Description) {
				continue
			}
			add(SearchResult{
				Name:        repo.Name,
				Description: repo.Description,
				Source:      state.Source{Type: "github", Owner: repo.Owner.Login, Repo: repo.Name},
				URL:         repo.HTMLURL,
			})
		}
	}

	if repos, err := r.GitHub.SearchRepos(ctx, query); err == nil {
		for _, repo := range repos {
			add(SearchResult{
				Name:        repo.Name,
				Description: repo.Description,
				Source:      state.Source{Type: "github", Owner: repo.Owner.Login, Repo: repo.Name},
				URL:         repo.HTMLURL,
			})
		}
	} else {
		errs = append(errs, "GitHub search: "+err.Error())
	}

	sort.Slice(results, func(i, j int) bool {
		return strings.ToLower(results[i].Name) < strings.ToLower(results[j].Name)
	})
	if len(results) == 0 && len(errs) > 0 {
		return nil, fmt.Errorf("search failed: %s", strings.Join(errs, "; "))
	}
	return results, nil
}

func matches(query string, values ...string) bool {
	query = strings.ToLower(query)
	for _, value := range values {
		if strings.Contains(strings.ToLower(value), query) {
			return true
		}
	}
	return false
}

// SiteIndex fetches the configured index. Used by doctor and search helpers.
func (r *Resolver) SiteIndex(ctx context.Context) (*Index, error) {
	return r.fetchIndex(ctx)
}

func (r *Resolver) SiteTimeout() time.Duration {
	return r.Config.SiteTimeout()
}
