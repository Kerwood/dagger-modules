package main

import (
	"context"
	"dagger/go/internal/dagger"
	"fmt"
)

// Fmt checks that all Go source files are formatted, errors if any are not.
func (m *Go) Fmt(ctx context.Context,
	// source is the directory containing the Go source code
	// +required
	source *dagger.Directory,

	// +optional
	// +default="1"
	goVersion string,
) error {

	output, err := dag.Container().
		From("golang:"+goVersion).
		WithMountedDirectory("/src", source).
		WithWorkdir("/src").
		WithExec([]string{"gofmt", "-s", "-d", "."}).
		Stdout(ctx)
	if err != nil {
		return err
	}
	if output != "" {
		return fmt.Errorf("the following files need formatting:\n%s", output)
	}
	return nil
}
