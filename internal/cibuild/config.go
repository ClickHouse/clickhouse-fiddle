package cibuild

import "time"

// DefaultCacheTTL is how long a successfully resolved BuildSpec is cached.
// For "head" and short refs such as "26.3", it is also how often they move to a newer build.
const DefaultCacheTTL = 30 * time.Minute

type Config struct {
	// CacheTTL bounds how long resolved specs are cached. Defaults to DefaultCacheTTL.
	CacheTTL time.Duration
}
