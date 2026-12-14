package main

import "dagger/go/internal/dagger"

// goBase returns a container from image with the shared Go module and build
// caches mounted, and, when ghToken is set, git configured to fetch private
// modules matching goPrivate. Lowercase, so Dagger doesn't expose it.
func goBase(image string, ghToken *dagger.Secret, goPrivate string) *dagger.Container {
	ctr := dag.Container().
		From(image).
		WithWorkdir("/src").
		WithMountedCache("/go/pkg/mod", dag.CacheVolume("go-mod")).
		WithEnvVariable("GOMODCACHE", "/go/pkg/mod").
		WithMountedCache("/go/build-cache", dag.CacheVolume("go-build")).
		WithEnvVariable("GOCACHE", "/go/build-cache")

	if ghToken != nil {
		ctr = ctr.
			WithEnvVariable("GOPRIVATE", goPrivate).
			WithSecretVariable("GH_TOKEN", ghToken).
			WithExec([]string{"sh", "-c",
				`git config --global url."https://x-access-token:${GH_TOKEN}@github.com/".insteadOf "https://github.com/"`,
			})
	}
	return ctr
}
