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

- **`source`** *(required)* - Directory containing the Go source code.
- **`go-version`** *(optional)* - Go toolchain version (`golang` image tag). Defaults to `1` (latest Go 1.x).
- **`gh-token`** *(optional)* - GitHub token with read access to private modules imported by the source. Omit for repos with only public deps. When set, the container configures `GOPRIVATE` and rewrites `https://github.com/` to authenticate via the token.
- **`go-private`** *(optional)* - Value of the `GOPRIVATE` env var. Only applied when `gh-token` is set. Defaults to `github.com/kerwood/*`.

## Usage

### Install

Install and use this module in your application specific Dagger module.

```sh
dagger install github.com/kerwood/dagger-modules/go@v0.1.0
```

### Build Binary
Cross-compiles the Go package at the root of source into a static binary (CGO disabled, `netgo,osusergo` tags, `-trimpath`) and returns the resulting `*dagger.File`.

```go
func (m *DaggerModule) BuildBinary(source *dagger.Directory) *dagger.File {
	return dag.Go().BuildBinary(source)
}
```

#### CLI Example
The below `dagger` command invokes the `go` module directly, builds the source, and exports the resulting binary to `./bin/main`.

```sh
dagger -m go call build-binary --source=. export --path=./bin/main
```

### Test
Runs `go test` against source with the race detector enabled by default. Errors if any test fails or the toolchain exits non-zero.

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
Installs and runs the official Go vulnerability scanner (`govulncheck ./...`) against source. Errors with the report if vulnerabilities are found in code that is called.

```go
func (m *DaggerModule) Govulncheck(ctx context.Context, source *dagger.Directory, ghToken *dagger.Secret) error {
	return dag.Go().Govulncheck(ctx, source, dagger.GoGovulncheckOpts{GhToken: ghToken})
}
```

#### CLI Example
The below `dagger` command invokes the `go` module directly and runs `govulncheck ./...` against the source. Pass `--gh-token` only when the source imports private modules.

```sh
export TOKEN=$(gh auth token)
dagger -m go call govulncheck --source=. --gh-token=env:TOKEN
```

### Lint
Runs `golangci-lint run ./...` against source using the official `golangci/golangci-lint` image. A `.golangci.yml`/`.yaml`/`.toml` at the source root is picked up automatically. Errors with the lint output if any findings are reported.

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
