package dockerengine

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/lodthe/clickhouse-playground/internal/buildtype"
)

func FullImageName(repository, version string) string {
	return fmt.Sprintf("%s:%s", repository, version)
}

func PlaygroundImageName(repository, digest string) string {
	return fmt.Sprintf("chp-%s:%s", repository, strings.TrimPrefix(digest, "sha256:"))
}

// PlaygroundBuildImageName builds a deterministic, content-addressed name for a locally
// built (debug/sanitizer) image. The binary-URL hash in the tag makes the name change
// whenever the underlying build changes, so the same name can be safely reused as a cache
// key across requests and restarts. The "chp-" prefix keeps it subject to the same image GC
// as pulled images (see IsPlaygroundImageName).
func PlaygroundBuildImageName(bt buildtype.BuildType, version, binaryURL string) string {
	repo := fmt.Sprintf("chp-build-%s-%s", bt, sanitizeRef(version))

	return fmt.Sprintf("%s:%s", repo, hashURL(binaryURL))
}

func IsPlaygroundImageName(name string) bool {
	return strings.HasPrefix(name, "chp-")
}

// hashURL returns a short hex digest of the URL, usable as a Docker image tag.
func hashURL(url string) string {
	sum := sha256.Sum256([]byte(url))

	return hex.EncodeToString(sum[:])[:32]
}

// sanitizeRef replaces characters that are invalid in a Docker image name component with '-'.
func sanitizeRef(s string) string {
	s = strings.ToLower(s)

	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			return r
		default:
			return '-'
		}
	}, s)
}
