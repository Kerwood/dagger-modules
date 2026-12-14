package main

import (
	"context"
	"dagger/go/internal/dagger"
)

// Test runs `go test` against source with the race detector enabled by default.
// Returns an error if any test fails or the toolchain exits non-zero.
func (m *Go) Test(ctx context.Context,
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
	// +default="./..."
	pkg string,

	// +optional
	// +default=true
	race bool,
) error {
	args := []string{"go", "test"}
	if race {
		args = append(args, "-race")
	}
	args = append(args, pkg)

	_, err := goBase("golang:"+goVersion, ghToken, goPrivate).
		// run `go mod download` with only go.mod files (re-run only if mod files have changed)
		WithDirectory("/src", source, dagger.ContainerWithDirectoryOpts{
			Include: []string{"**/go.mod", "**/go.sum"},
		}).
		WithExec([]string{"go", "mod", "download"}).
		WithMountedDirectory("/src", source).
		WithExec(args).
		Sync(ctx)
	return err
}
