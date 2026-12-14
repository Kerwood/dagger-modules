# go

A Dagger module for Go toolchain operations: build static binaries, run tests, and gate CI on formatting, dependency tidiness, vulnerabilities, and lint findings.

Each function is stateless and takes the source directory directly.

## Functions

- **`build-binary`** - Cross-compiles the Go package at the root of source into a static binary (CGO disabled, `netgo,osusergo` tags) and returns the resulting file.
- **`test`** - Runs `go test` against source with the race detector enabled by default.
- **`fmt`** - Errors if `gofmt -s -d .` produces a diff against source.
- **`mod-tidy`** - Errors if `go mod tidy -diff` would change `go.mod` or `go.sum`.
- **`govulncheck`** - Runs the official Go vulnerability scanner (`govulncheck ./...`) and errors if vulnerabilities are found in called code.
- **`lint`** - Runs `golangci-lint run ./...` via the official `golangci/golangci-lint` image and errors if any findings are reported.

## Common Parameters

- **`source`** *(required, all functions)* - Directory containing the Go source code.
- **`go-version`** *(optional, all except `lint`)* - Go toolchain version (`golang` image tag). Defaults to `1` (latest Go 1.x).
- **`gh-token`** *(optional, all except `fmt`)* - GitHub token with read access to private modules imported by the source. Omit for repos with only public deps. When set, the container configures `GOPRIVATE` and rewrites `https://github.com/` to authenticate via the token.
- **`go-private`** *(optional, all except `fmt`)* - Value of the `GOPRIVATE` env var. Only applied when `gh-token` is set. Defaults to `github.com/kerwood/*`.

Function-specific parameters are listed under each function below.

## Usage

### Install

Install and use this module in your application specific Dagger module.

```sh
dagger install github.com/kerwood/dagger-modules/go@v0.1.0
```

### CLI usage

The CLI examples below use `-m go`, which works from the root of this repository. To call the module from anywhere else, point `-m` at the published module instead:

```sh
dagger -m github.com/kerwood/dagger-modules/go@v0.1.0 call fmt --source=.
```

### Build Binary
Cross-compiles the Go package at the root of source into a static binary (CGO disabled, `netgo,osusergo` tags, `-trimpath`) and returns the resulting `*dagger.File`.

| Parameter | Default | Description |
|---|---|---|
| `goos` | `linux` | Target operating system (`GOOS`). |
| `goarch` | `amd64` | Target architecture (`GOARCH`). |
| `ldflags` | *(empty)* | Passed to `go build -ldflags`, e.g. `-s -w` to strip debug info. |
| `bin-name` | `main` | File name of the built binary. |

```go
func (m *DaggerModule) BuildBinary(source *dagger.Directory, ghToken *dagger.Secret) *dagger.File {
	return dag.Go().BuildBinary(source, dagger.GoBuildBinaryOpts{
		GhToken: ghToken,
		Goarch:  "arm64",
		Ldflags: "-s -w",
	})
}
```

#### CLI Example
The below `dagger` command invokes the `go` module directly, builds the source, and exports the resulting binary to `./bin/main`. Pass `--gh-token` only when the source imports private modules.

```sh
export TOKEN=$(gh auth token)
dagger -m go call build-binary --source=. --gh-token=env:TOKEN export --path=./bin/main
```

### Test
Runs `go test` against source with the race detector enabled by default. Errors if any test fails or the toolchain exits non-zero.

| Parameter | Default | Description |
|---|---|---|
| `pkg` | `./...` | Package pattern to test. |
| `race` | `true` | Enable the race detector. Disable with `--race=false` on the CLI; from Go code the race detector cannot be turned off, since an unset `Race: false` is treated as the default. |

```go
func (m *DaggerModule) Test(ctx context.Context, source *dagger.Directory, ghToken *dagger.Secret) error {
	return dag.Go().Test(ctx, source, dagger.GoTestOpts{GhToken: ghToken})
}
```

#### CLI Example
The below `dagger` command invokes the `go` module directly and runs `go test -race ./...` against the source. Pass `--gh-token` only when the source imports private modules.

```sh
export TOKEN=$(gh auth token)
dagger -m go call test --source=. --gh-token=env:TOKEN
```

### Fmt
Runs `gofmt -s -d .` against source and errors with the diff if any file is unformatted.

```go
func (m *DaggerModule) Fmt(ctx context.Context, source *dagger.Directory) error {
	return dag.Go().Fmt(ctx, source)
}
```

#### CLI Example
The below `dagger` command invokes the `go` module directly and checks that all Go source files in the current directory are formatted.

```sh
dagger -m go call fmt --source=.
```

### Mod Tidy
Runs `go mod tidy -diff` and errors with the diff if `go.mod` or `go.sum` would change. Use as a CI gate to ensure dependencies are tidy.

```go
func (m *DaggerModule) ModTidy(ctx context.Context, source *dagger.Directory, ghToken *dagger.Secret) error {
	return dag.Go().ModTidy(ctx, source, dagger.GoModTidyOpts{GhToken: ghToken})
}
```

#### CLI Example
The below `dagger` command invokes the `go` module directly and fails if the source's `go.mod`/`go.sum` would change after a `go mod tidy`. Pass `--gh-token` only when the source imports private modules.

```sh
export TOKEN=$(gh auth token)
dagger -m go call mod-tidy --source=. --gh-token=env:TOKEN
```

### Govulncheck
Installs and runs the official Go vulnerability scanner (`govulncheck ./...`) against source. Errors with the report if vulnerabilities are found in code that is called. Also errors if the scan itself fails, e.g. on a build error or a private module that cannot be fetched.

The result depends on the Go vulnerability database, which changes independently of your code. Results are therefore cached for at most 24 hours: the same source is re-scanned at least once a day (UTC), so newly published vulnerabilities are picked up even when the code has not changed.

| Parameter | Default | Description |
|---|---|---|
| `govulncheck-version` | `v1.11.0` | Version of govulncheck to install. Avoid `latest`: Dagger caches the install step, so it would not refresh. |
| `exclude-ids` | *(empty)* | OSV IDs (e.g. `GO-2026-5377`) to ignore. Only use for confirmed false positives, and document the reason for each ID in the calling repo. |

```go
func (m *DaggerModule) Govulncheck(ctx context.Context, source *dagger.Directory, ghToken *dagger.Secret) error {
	return dag.Go().Govulncheck(ctx, source, dagger.GoGovulncheckOpts{GhToken: ghToken})
}
```

To ignore confirmed false positives:

```go
func (m *DaggerModule) Govulncheck(ctx context.Context, source *dagger.Directory) error {
	return dag.Go().Govulncheck(ctx, source, dagger.GoGovulncheckOpts{
		// GO-2026-5377: vulnerable function is only reachable from test helpers
		ExcludeIds: []string{"GO-2026-5377"},
	})
}
```

#### CLI Example
The below `dagger` command invokes the `go` module directly and runs `govulncheck ./...` against the source. Pass `--gh-token` only when the source imports private modules.

```sh
export TOKEN=$(gh auth token)
dagger -m go call govulncheck --source=. --gh-token=env:TOKEN
```

Excluding IDs from the CLI:

```sh
dagger -m go call govulncheck --source=. --exclude-ids=GO-2026-5377,GO-2026-5401
```

### Lint
Runs `golangci-lint run ./...` against source using the official `golangci/golangci-lint` image. A `.golangci.yml`/`.yaml`/`.toml` at the source root is picked up automatically. Errors with the lint output (stdout and stderr) if any findings are reported or golangci-lint fails to run.

| Parameter | Default | Description |
|---|---|---|
| `golangci-version` | `latest` | Tag of the `golangci/golangci-lint` image, e.g. `v2.1.6`. Lint uses the Go toolchain bundled in that image, so `go-version` does not apply. |

```go
func (m *DaggerModule) Lint(ctx context.Context, source *dagger.Directory, ghToken *dagger.Secret) error {
	return dag.Go().Lint(ctx, source, dagger.GoLintOpts{GhToken: ghToken})
}
```

#### CLI Example
The below `dagger` command invokes the `go` module directly and runs `golangci-lint` against the source. Pass `--gh-token` only when the source imports private modules.

```sh
export TOKEN=$(gh auth token)
dagger -m go call lint --source=. --gh-token=env:TOKEN
```
