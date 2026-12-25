// Package cibuild finds the binary that ClickHouse CI built for a version and build type.
// It handles only debug and sanitizer builds. Release builds come from Docker Hub.
//
// The resolver maps the version to a commit sha. The CI report of that commit contains
// the URL of the binary. The playground builds a Docker image from that binary.
package cibuild

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/lodthe/clickhouse-playground/internal/buildtype"
	"github.com/lodthe/clickhouse-playground/internal/dockertag"
	"github.com/lodthe/clickhouse-playground/pkg/chspec"
	"github.com/lodthe/clickhouse-playground/pkg/clickhousebuilds"

	"github.com/pkg/errors"
	"github.com/rs/zerolog"
)

// fullVersionRe matches a fully qualified release version like "26.3.14.45".
var fullVersionRe = regexp.MustCompile(`^\d+\.\d+\.\d+\.\d+$`)

// maxCandidateCommits bounds how many recent branch commits are probed for a build.
const maxCandidateCommits = 10

// BuildSpec describes how to build a ClickHouse image for a non-release build type.
type BuildSpec struct {
	// Version is the ClickHouse version, passed as the VERSION Docker build arg.
	Version string
	// URL of the clickhouse binary that CI built.
	BinaryURL string
}

// Resolver maps a (version, build type) pair to a BuildSpec.
// The version is a Docker tag for example "latest", "head" or "26.3-alpine".
type Resolver interface {
	Resolve(ctx context.Context, version string, bt buildtype.BuildType) (BuildSpec, error)
}

// buildsClient is the subset of clickhousebuilds.Client the resolver depends on.
type buildsClient interface {
	ResolveCommitSHA(ctx context.Context, ref string) (string, error)
	GetRecentCommitSHAs(ctx context.Context, ref string, limit int) ([]string, error)
	GetReport(ctx context.Context, ref, sha string) (*clickhousebuilds.Report, error)
}

// tagLister is the subset of dockertag.Cache the resolver depends on.
type tagLister interface {
	GetAll() []dockertag.Image
}

type cacheEntry struct {
	spec      BuildSpec
	expiresAt time.Time
}

type resolver struct {
	cli    buildsClient
	tags   tagLister
	logger zerolog.Logger
	ttl    time.Duration

	mu    sync.Mutex
	cache map[string]cacheEntry
}

// NewResolver creates a Resolver backed by the given client.
func NewResolver(logger zerolog.Logger, cli buildsClient, tags tagLister, cfg Config) Resolver {
	ttl := cfg.CacheTTL
	if ttl <= 0 {
		ttl = DefaultCacheTTL
	}

	return &resolver{
		cli:    cli,
		tags:   tags,
		logger: logger,
		ttl:    ttl,
		cache:  make(map[string]cacheEntry),
	}
}

func (r *resolver) Resolve(ctx context.Context, version string, bt buildtype.BuildType) (BuildSpec, error) {
	if bt.IsRelease() {
		return BuildSpec{}, errors.New("release builds are served from Docker Hub, not built locally")
	}

	version, ref, err := r.resolveVersion(version)
	if err != nil {
		return BuildSpec{}, err
	}

	// Aliases of one version share a cache entry.
	key := version + "/" + bt.String()
	if spec, ok := r.cached(key); ok {
		return spec, nil
	}

	shas, err := r.candidateSHAs(ctx, version, ref)
	if err != nil {
		return BuildSpec{}, err
	}

	// Probe candidate commits newest-first until one has a successful build for the variant.
	var lastErr error
	for _, sha := range shas {
		report, err := r.cli.GetReport(ctx, ref, sha)
		if err != nil {
			lastErr = err
			continue
		}

		job, found := report.AMDBuildJob(bt.String())
		if !found {
			lastErr = errors.Errorf("no successful amd64 %s build at %s@%s", bt, ref, sha)
			continue
		}

		binaryURL, found := job.BinaryURL()
		if !found {
			lastErr = errors.Errorf("the amd64 %s build at %s@%s has no clickhouse binary", bt, ref, sha)
			continue
		}

		spec := BuildSpec{Version: version, BinaryURL: binaryURL}
		r.store(key, spec)

		r.logger.Info().
			Str("version", version).
			Str("build_type", bt.String()).
			Str("ref", ref).
			Str("sha", sha).
			Msg("resolved CI build")

		return spec, nil
	}

	if lastErr == nil {
		lastErr = errors.Errorf("no commits found for %s", ref)
	}

	return BuildSpec{}, errors.Wrapf(lastErr, "no %s build available for %s", bt, version)
}

// resolveVersion maps a Docker tag to its ClickHouse version and its CI branch.
func (r *resolver) resolveVersion(version string) (resolved, ref string, err error) {
	// "26.3-alpine" holds the same build as "26.3".
	resolved, _, _ = strings.Cut(version, "-")

	switch resolved {
	case "head":
		return resolved, clickhousebuilds.MasterRef, nil
	case "latest":
		resolved = r.newestRelease()
	}

	ref, err = releaseBranchRef(resolved)

	return resolved, ref, err
}

// newestRelease returns the newest release among the Docker tags. "latest" points to it.
func (r *resolver) newestRelease() string {
	newest := ""
	for _, img := range r.tags.GetAll() {
		if fullVersionRe.MatchString(img.Tag) && chspec.IsGreater(chspec.Parse(img.Tag), chspec.Parse(newest)) {
			newest = img.Tag
		}
	}

	return newest
}

// candidateSHAs returns the commit shas to probe for a version, newest-first. A fully
// qualified version is mapped to its "-stable" tag commit; short refs (and tag-resolution
// failures) fall back to the most recent commits on the branch.
func (r *resolver) candidateSHAs(ctx context.Context, version, ref string) ([]string, error) {
	var shas []string

	if fullVersionRe.MatchString(version) {
		tag := "v" + version + "-stable"
		sha, err := r.cli.ResolveCommitSHA(ctx, tag)
		if err == nil {
			shas = append(shas, sha)
		} else {
			r.logger.Debug().Err(err).Str("tag", tag).Msg("tag resolution failed; falling back to recent branch commits")
		}
	}

	recent, err := r.cli.GetRecentCommitSHAs(ctx, ref, maxCandidateCommits)
	if err != nil {
		if len(shas) > 0 {
			// We still have the tagged commit to try.
			return shas, nil
		}
		return nil, errors.Wrapf(err, "failed to list commits for %s", ref)
	}

	// Append recent commits, skipping the tagged sha if already present.
	for _, sha := range recent {
		if len(shas) == 0 || shas[0] != sha {
			shas = append(shas, sha)
		}
	}

	if len(shas) == 0 {
		return nil, errors.Errorf("no commits found for branch %s", ref)
	}

	return shas, nil
}

func (r *resolver) cached(key string) (BuildSpec, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.cache[key]
	if !ok || time.Now().After(entry.expiresAt) {
		return BuildSpec{}, false
	}

	return entry.spec, true
}

func (r *resolver) store(key string, spec BuildSpec) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.cache[key] = cacheEntry{spec: spec, expiresAt: time.Now().Add(r.ttl)}
}

// releaseBranchRef extracts the "<major>.<minor>" release-branch ref from a version.
func releaseBranchRef(version string) (string, error) {
	parts := strings.Split(version, ".")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", errors.Errorf("version %q is not a fully qualified release version", version)
	}

	return parts[0] + "." + parts[1], nil
}
