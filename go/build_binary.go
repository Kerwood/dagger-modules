package main

import (
	"dagger/go/internal/dagger"
)

// BuildBinary cross-compiles the Go package at the root of source into a static binary
// (CGO disabled, netgo/osusergo tags) and returns the resulting binary file.
func (m *Go) BuildBinary(
	// source is the directory containing the Go source code
	// +required
	source *dagger.Directory,

	// ghToken is a GitHub token with read access to any private modules
	// imported by the source. Omit for repos with only public deps.
	// +optional
	ghToken *dagger.Secret,

	// goPrivate is the value for the GOPRIVATE env var inside the
	// container. Only applied when ghToken is set.
	// +optional
	// +default="github.com/kerwood/*"
	goPrivate string,

	// +optional
	// +default="1"
	goVersion string,

	// +optional
	// +default="linux"
	goos string,

	// +optional
	// +default="amd64"
	goarch string,

	// +optional
	ldflags string,

	// +optional
	// +default="main"
	binName string,
) *dagger.File {

	tags := "netgo,osusergo"

	return goBase("golang:"+goVersion, ghToken, goPrivate).
		// run `go mod download` with only go.mod files (re-run only if mod files have changed)
		WithDirectory("/src", source, dagger.ContainerWithDirectoryOpts{
			Include: []string{"**/go.mod", "**/go.sum"},
		}).
		WithExec([]string{"go", "mod", "download"}).
		WithEnvVariable("CGO_ENABLED", "0").
		WithEnvVariable("GOOS", goos).
		WithEnvVariable("GOARCH", goarch).
		WithMountedDirectory("/src", source).
		WithExec([]string{"go", "build", "-trimpath", "-tags", tags, "-ldflags", ldflags, "-o", binName, "."}).
		File("/src/" + binName)
}
