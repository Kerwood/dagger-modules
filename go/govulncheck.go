package main

import (
	"context"
	"dagger/go/internal/dagger"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// Govulncheck runs the official Go vulnerability scanner (`govulncheck ./...`)
// against source. Errors if vulnerabilities are found in code that is called.
//
// The result depends on the vulnerability database, which govulncheck fetches at
// run time and Dagger cannot see. To pick up newly published vulnerabilities, the
// function result is cached for at most 24h and the scan step is re-run once a day.
// +cache="24h"
func (m *Go) Govulncheck(ctx context.Context,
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

	// govulncheckVersion is the version of govulncheck to install (e.g. "v1.11.0").
	// Pinned by default: "latest" would be cached by Dagger and never refresh.
	// +optional
	// +default="v1.11.0"
	govulncheckVersion string,

	// excludeIds is a list of OSV vulnerability IDs (e.g. "GO-2026-5377") to
	// ignore. Only use for confirmed false positives; document the reason next
	// to each excluded ID in the calling repo.
	// +optional
	excludeIds []string,
) error {
	ctr := goBase("golang:"+goVersion, ghToken, goPrivate)

	ctr = ctr.
		WithExec([]string{"go", "install", "golang.org/x/vuln/cmd/govulncheck@" + govulncheckVersion}).
		WithMountedDirectory("/src", source).
		// Changes daily, so the cached scan step expires and the database is fetched again.
		WithEnvVariable("GOVULNCHECK_SCAN_DATE", time.Now().UTC().Format(time.DateOnly))

	if len(excludeIds) > 0 {
		return govulncheckFiltered(ctx, ctr, excludeIds)
	}

	ctr = ctr.WithExec([]string{"govulncheck", "./..."}, dagger.ContainerWithExecOpts{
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

	return fmt.Errorf("govulncheck found issues (exit %d):\nstdout:\n%s\nstderr:\n%s", exitCode, stdout, stderr)
}

// govulncheckMessage is one object in the govulncheck JSON output stream.
// Only the fields needed for filtering are mapped.
type govulncheckMessage struct {
	OSV     *govulncheckOSV     `json:"osv,omitempty"`
	Finding *govulncheckFinding `json:"finding,omitempty"`
}

type govulncheckOSV struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
}

type govulncheckFinding struct {
	OSV   string `json:"osv"`
	Trace []struct {
		Function string `json:"function"`
	} `json:"trace"`
}

// govulncheckFiltered runs govulncheck in JSON mode and fails only on
// symbol-level findings whose OSV ID is not in excludeIds. A symbol-level
// finding (as opposed to a module-level one) means the vulnerable function is
// actually reachable from the scanned code, which is what makes govulncheck
// exit non-zero in its default text mode.
func govulncheckFiltered(ctx context.Context, ctr *dagger.Container, excludeIds []string) error {
	// Redirect to a file to prevent the raw JSON from streaming to the terminal.
	// In JSON mode govulncheck exits 0 even when vulnerabilities are found, so a
	// non-zero exit means the scan itself failed (build error, module fetch, ...).
	ctr = ctr.WithExec([]string{"sh", "-c", "govulncheck -format json ./... > /tmp/vuln.json"}, dagger.ContainerWithExecOpts{
		Expect: dagger.ReturnTypeAny,
	})

	exitCode, err := ctr.ExitCode(ctx)
	if err != nil {
		return err
	}
	if exitCode != 0 {
		stderr, err := ctr.Stderr(ctx)
		if err != nil {
			return err
		}
		return fmt.Errorf("govulncheck failed to run (exit %d):\n%s", exitCode, stderr)
	}

	output, err := ctr.File("/tmp/vuln.json").Contents(ctx)
	if err != nil {
		return err
	}

	summaries := map[string]string{}
	called := map[string]bool{}

	dec := json.NewDecoder(strings.NewReader(output))
	for {
		var msg govulncheckMessage
		if err := dec.Decode(&msg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return fmt.Errorf("parsing govulncheck JSON output: %w", err)
		}

		if msg.OSV != nil {
			summaries[msg.OSV.ID] = msg.OSV.Summary
		}

		// A non-empty function in the first trace element means the vulnerable
		// symbol is actually called, which is the govulncheck definition of a
		// Symbol Result (as opposed to a module-level informational finding).
		if msg.Finding != nil && len(msg.Finding.Trace) > 0 && msg.Finding.Trace[0].Function != "" {
			called[msg.Finding.OSV] = true
		}
	}

	var failures []string
	for id := range called {
		if slices.Contains(excludeIds, id) {
			continue
		}
		failures = append(failures, fmt.Sprintf("%s: %s (https://pkg.go.dev/vuln/%s)", id, summaries[id], id))
	}

	if len(failures) == 0 {
		return nil
	}

	slices.Sort(failures)
	return fmt.Errorf("govulncheck found %d vulnerabilit%s not in the exclude list:\n%s",
		len(failures), map[bool]string{true: "y", false: "ies"}[len(failures) == 1],
		strings.Join(failures, "\n"))
}
