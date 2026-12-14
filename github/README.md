# github

A Dagger module for GitHub repository operations, wrapping [`go-github`](https://github.com/google/go-github).

The module authenticates with a personal access token or GitHub App token and exposes functions for managing releases on a target repository.

## Functions

- **`release-exists`** - Returns an error if a GitHub release for the given tag already exists.
- **`create-release`** - Creates a non-draft, non-prerelease GitHub release with auto-generated notes and returns the release URL.
- **`upload-release-assets`** - Uploads every top-level file in a directory as an asset on an existing GitHub release, replacing assets with the same name.

These functions talk to the GitHub API, so they are never cached by Dagger: every call hits GitHub.


## Configuration

- **`WithToken`** *(required)* - Personal access token or GitHub App token for the target repository. `create-release` and `upload-release-assets` need `contents: write`; `release-exists` only reads, so `contents: read` is enough for a guard-only step.
- **`WithRepo`** *(required)* - Repository name (without owner), e.g. `dagger-modules`.
- **`WithOwner`** *(optional)* - Repository owner. Defaults to `kerwood`.

The owner can also be set when constructing the module, instead of with `WithOwner`:

```go
dag.Github(dagger.GithubOpts{GhOwner: "other-org"})
```

```sh
dagger -m github call --gh-owner=other-org with-token --secret=env:TOKEN ...
```

## Usage

### Install

Install and use this module in your application specific Dagger module.

```sh
dagger install github.com/kerwood/dagger-modules/github@v0.1.0
```

### CLI usage

The CLI examples below use `-m github`, which works from the root of this repository. To call the module from anywhere else, point `-m` at the published module instead:

```sh
dagger -m github.com/kerwood/dagger-modules/github@v0.1.0 call \
  with-token --secret=env:TOKEN \
  with-repo --s="my-repo" \
  release-exists --tag="v1.2.0"
```

### Release Exists
Returns an error if a GitHub release for the given tag already exists.
Use this as a guard before publishing a new release.
Also returns an error if the repository does not exist or the token cannot access it, so a typo in `WithRepo` does not pass the guard.

The `WithToken` and `WithRepo` calls below are required.

```go
func (m *DaggerModule) ReleaseExists(ctx context.Context, ghToken *dagger.Secret, tag string) error {
	return dag.Github().
		WithToken(ghToken).
		WithRepo("my-repo").
		ReleaseExists(ctx, tag)
}
```

#### CLI Example
The below `dagger` command invokes the `github` module directly, chaining `with-token` and `with-repo` before `release-exists`, and checks whether the given tag already has a release.

```sh
export TOKEN=$(gh auth token)
dagger -m github call \
  with-token --secret=env:TOKEN \
  with-repo --s="my-repo" \
  release-exists --tag="v1.2.0"
```

### Create Release
Creates a non-draft, non-prerelease GitHub release with auto-generated release notes.
Returns the URL of the created release.

If the tag does not exist yet, GitHub creates it from `target`, which defaults to `main`. Pass the commit SHA you built, so the tag cannot land on a newer commit merged to `main` while the pipeline ran. `target` is ignored if the tag already exists.

The `WithToken` and `WithRepo` calls below are required.

```go
func (m *DaggerModule) CreateRelease(ctx context.Context, ghToken *dagger.Secret, tag, commitSha string) (string, error) {
	return dag.Github().
		WithToken(ghToken).
		WithRepo("my-repo").
		CreateRelease(ctx, "My Release", tag, dagger.GithubCreateReleaseOpts{Target: commitSha})
}
```

#### CLI Example
The below `dagger` command invokes the `github` module directly, chaining `with-token` and `with-repo` before `create-release`, and creates a new GitHub release for the specified tag.

```sh
export TOKEN=$(gh auth token)
dagger -m github call \
  with-token --secret=env:TOKEN \
  with-repo --s="my-repo" \
  create-release --release-name="My Release" --tag="v1.2.0" --target="$(git rev-parse HEAD)"
```

### Upload Release Assets
Uploads every top-level file in the given directory as an asset on the GitHub release identified by `tag`.
Each asset is uploaded under its base name; subdirectories are skipped.
An existing asset with the same name is deleted and uploaded again, so a failed or partial upload can simply be retried.
The target release must already exist — pair this with `CreateRelease`.

The `WithToken` and `WithRepo` calls below are required.

```go
func (m *DaggerModule) UploadReleaseAssets(ctx context.Context, ghToken *dagger.Secret, tag string, assets *dagger.Directory) error {
	return dag.Github().
		WithToken(ghToken).
		WithRepo("my-repo").
		UploadReleaseAssets(ctx, tag, assets)
}
```

#### CLI Example
The below `dagger` command invokes the `github` module directly, chaining `with-token` and `with-repo` before `upload-release-assets`, and uploads every file in `./dist` as an asset on the existing release for the given tag.

```sh
export TOKEN=$(gh auth token)
dagger -m github call \
  with-token --secret=env:TOKEN \
  with-repo --s="my-repo" \
  upload-release-assets --tag="v1.2.0" --assets="./dist"
```
