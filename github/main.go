// A Dagger module for GitHub repository operations.
package main

import (
	"context"
	"dagger/github/internal/dagger"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/go-github/v88/github"
)

type Github struct {
	// +private
	Token *dagger.Secret

	// +private
	Owner string

	// +private
	Repo string
}

func New(
	// Owner (user or organization) that the target repository belongs to.
	// +optional
	// +default="kerwood"
	ghOwner string,
) *Github {
	return &Github{
		Owner: ghOwner,
	}
}

// WithToken sets the personal access token used to authenticate API calls.
func (m *Github) WithToken(secret *dagger.Secret) *Github {
	m.Token = secret
	return m
}

// WithOwner overrides the repository owner set by New.
func (m *Github) WithOwner(s string) *Github {
	m.Owner = s
	return m
}

// WithRepo sets the repository name (without the owner prefix).
func (m *Github) WithRepo(s string) *Github {
	m.Repo = s
	return m
}

// ############################################################ //
//                         Github Client                        //
// ############################################################ //

func (m *Github) client(ctx context.Context) (*github.Client, error) {
	if m.Token == nil {
		return nil, fmt.Errorf("github token not set, use WithToken()")
	}
	if m.Repo == "" {
		return nil, fmt.Errorf("github repo not set, use WithRepo()")
	}

	token, err := m.Token.Plaintext(ctx)
	if err != nil {
		return nil, err
	}

	clientOpts := github.WithAuthToken(strings.TrimSpace(token))
	gh, err := github.NewClient(clientOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to create github client: %w", err)
	}
	return gh, nil
}

// ############################################################ //
//                        Release Exists                        //
// ############################################################ //

// ReleaseExists returns an error if a GitHub release for the given tag already exists.
// +cache="never"
func (m *Github) ReleaseExists(ctx context.Context, tag string) error {
	client, err := m.client(ctx)
	if err != nil {
		return err
	}

	_, resp, err := client.Repositories.GetReleaseByTag(ctx, m.Owner, m.Repo, tag)
	// 404 is the success path here: no existing release means the tag is free to publish.
	// GitHub also answers 404 for a missing repository or one the token cannot see,
	// so confirm the repository is reachable before reporting the tag as free.
	if resp != nil && resp.StatusCode == http.StatusNotFound {
		if _, _, err := client.Repositories.Get(ctx, m.Owner, m.Repo); err != nil {
			return fmt.Errorf("repository %s/%s not found or token lacks access: %w", m.Owner, m.Repo, err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to check release for tag %q: %w", tag, err)
	}
	return fmt.Errorf("conflict: GitHub release for tag %q already exists", tag)
}

// ############################################################ //
//                        Create Release                        //
// ############################################################ //

// CreateRelease creates a non-draft, non-prerelease GitHub release with auto-generated
// notes, marks it as the latest release, and returns its HTML URL.
// The release title is formed as "<releaseName> <tag>".
// +cache="never"
func (m *Github) CreateRelease(
	ctx context.Context,

	// Prefix of the release title.
	releaseName string,

	// Tag to release.
	tag string,

	// Commit SHA or branch to create the tag from, if the tag does not exist yet.
	// Pass the commit that was built, so the tag cannot land on a newer commit
	// that was merged to main while the pipeline ran. Ignored if the tag exists.
	// +optional
	// +default="main"
	target string,
) (string, error) {
	client, err := m.client(ctx)
	if err != nil {
		return "", err
	}

	release, _, err := client.Repositories.CreateRelease(ctx, m.Owner, m.Repo, &github.RepositoryRelease{
		TagName:              new(tag),
		TargetCommitish:      new(target),
		Name:                 new(releaseName + " " + tag),
		MakeLatest:           new("true"),
		GenerateReleaseNotes: new(true),
	})
	if err != nil {
		return "", fmt.Errorf("failed to create release for tag %q: %w", tag, err)
	}
	return release.GetHTMLURL(), nil
}

// ############################################################ //
//                     Upload Release Assets                    //
// ############################################################ //

// UploadReleaseAssets uploads every top-level file in the given directory as an asset on
// the GitHub release identified by tag. Each asset is uploaded under its base name.
// An existing asset with the same name is replaced, so a failed upload can be retried.
// +cache="never"
func (m *Github) UploadReleaseAssets(ctx context.Context, tag string, assets *dagger.Directory) error {
	client, err := m.client(ctx)
	if err != nil {
		return err
	}

	release, _, err := client.Repositories.GetReleaseByTag(ctx, m.Owner, m.Repo, tag)
	if err != nil {
		return fmt.Errorf("failed to fetch release for tag %q: %w", tag, err)
	}

	existing, err := m.listReleaseAssets(ctx, client, release.GetID())
	if err != nil {
		return err
	}

	entries, err := assets.Entries(ctx)
	if err != nil {
		return fmt.Errorf("failed to list assets directory: %w", err)
	}

	tmpDir, err := os.MkdirTemp("", "gh-release-assets-")
	if err != nil {
		return fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	for _, entry := range entries {
		// Skip subdirectories, Dagger returns these with a trailing slash.
		if strings.HasSuffix(entry, "/") {
			continue
		}

		// Strip any path prefix: GitHub asset names cannot contain slashes.
		// e.g. "dist/file-name" -> "file-name".
		name := filepath.Base(entry)

		// Scratch path under tmpDir to materialize the file for UploadReleaseAsset (needs an *os.File).
		// e.g. "/tmp/gh-release-assets-123/file-name".
		localPath := filepath.Join(tmpDir, name)

		if _, err := assets.File(entry).Export(ctx, localPath); err != nil {
			return fmt.Errorf("failed to export asset %q: %w", entry, err)
		}

		f, err := os.Open(localPath)
		if err != nil {
			return fmt.Errorf("failed to open asset %q: %w", entry, err)
		}

		if id, ok := existing[name]; ok {
			if _, err := client.Repositories.DeleteReleaseAsset(ctx, m.Owner, m.Repo, id); err != nil {
				f.Close()
				return fmt.Errorf("failed to delete existing asset %q: %w", name, err)
			}
		}

		_, _, err = client.Repositories.UploadReleaseAsset(ctx, m.Owner, m.Repo, release.GetID(), &github.UploadOptions{
			Name: name,
		}, f)

		f.Close()
		if err != nil {
			return fmt.Errorf("failed to upload asset %q: %w", entry, err)
		}
	}

	return nil
}

// listReleaseAssets returns the IDs of all assets on a release, keyed by asset name.
func (m *Github) listReleaseAssets(ctx context.Context, client *github.Client, releaseID int64) (map[string]int64, error) {
	assets := map[string]int64{}
	opts := &github.ListOptions{PerPage: 100}
	for {
		page, resp, err := client.Repositories.ListReleaseAssets(ctx, m.Owner, m.Repo, releaseID, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to list existing release assets: %w", err)
		}
		for _, a := range page {
			assets[a.GetName()] = a.GetID()
		}
		if resp.NextPage == 0 {
			return assets, nil
		}
		opts.Page = resp.NextPage
	}
}
