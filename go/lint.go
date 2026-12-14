package main

import (
	"context"
	"dagger/go/internal/dagger"
	"fmt"
)

// Lint runs `golangci-lint run ./...` against source using the official
// golangci/golangci-lint image. A .golangci.yml/.yaml/.toml at the source
// root is picked up automatically. Errors if any findings are reported.
func (m *Go) Lint(ctx context.Context,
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

	// golangciVersion is the tag of the golangci/golangci-lint image (e.g. "v1.64.5").
	// +optional
	// +default="latest"
	golangciVersion string,
) error {
	ctr := goBase("golangci/golangci-lint:"+golangciVersion, ghToken, goPrivate).
		WithMountedCache("/root/.cache/golangci-lint", dag.CacheVolume("golangci-lint")).
		WithEnvVariable("GOLANGCI_LINT_CACHE", "/root/.cache/golangci-lint")

	ctr = ctr.
		WithMountedDirectory("/src", source).
		WithExec([]string{"golangci-lint", "run", "./..."}, dagger.ContainerWithExecOpts{
			Expect: dagger.ReturnTypeAny,
		})

	exitCode, err := ctr.ExitCode(ctx)
	if err != nil {
		return err
	}
	if exitCode == 0 {
		return nil
	}

	stdout, err := ctr.Stdout(ctx)
	if err != nil {
		return err
	}
	stderr, err := ctr.Stderr(ctx)
	if err != nil {
		return err
	}
	return fmt.Errorf("golangci-lint reported issues (exit %d):\nstdout:\n%s\nstderr:\n%s", exitCode, stdout, stderr)
}
