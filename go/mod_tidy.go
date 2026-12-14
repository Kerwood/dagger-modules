package main

import (
	"context"
	"dagger/go/internal/dagger"
	"fmt"
)

// ModTidy runs `go mod tidy -diff` and errors if go.mod or go.sum would change.
// Use as a CI gate to ensure dependencies are tidy.
func (m *Go) ModTidy(ctx context.Context,
	// source is the directory containing the Go source code
	// +required
	source *dagger.Directory,

	// ghToken is a GitHub token with read access to any private modules
	// imported by the source. Omit for repos with only public deps.
	// +optional
	ghToken *dagger.Secret,

	// +optional
	// +default="1"
	goVersion string,

	// goPrivate is the value for the GOPRIVATE env var inside the
	// container. Only applied when ghToken is set.
	// +optional
	// +default="github.com/kerwood/*"
	goPrivate string,
) error {
	ctr := goBase("golang:"+goVersion, ghToken, goPrivate)

	ctr = ctr.
		WithMountedDirectory("/src", source).
		WithExec([]string{"go", "mod", "tidy", "-diff"}, dagger.ContainerWithExecOpts{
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

	return fmt.Errorf("go.mod/go.sum are not tidy, run `go mod tidy` (exit %d):\nstdout:\n%s\nstderr:\n%s", exitCode, stdout, stderr)
}
