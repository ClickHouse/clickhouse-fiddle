package dockerengine

import (
	"archive/tar"
	"context"
	"io"
	"testing"

	"github.com/lodthe/clickhouse-playground/internal/cibuild"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildTarContext(t *testing.T) {
	buf, err := buildTarContext()
	require.NoError(t, err)

	modes := make(map[string]int64)
	tr := tar.NewReader(buf)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		modes[hdr.Name] = hdr.Mode
	}

	// All three vendored build-context files must be present at the root.
	assert.Contains(t, modes, dockerfileName)
	assert.Contains(t, modes, "docker_related_config.xml")
	assert.Contains(t, modes, "entrypoint.sh")

	// The entrypoint must be executable.
	assert.Equal(t, int64(0o755), modes["entrypoint.sh"])
	assert.Equal(t, int64(0o644), modes[dockerfileName])
}

func TestBuildArgs(t *testing.T) {
	args := buildArgs(cibuild.BuildSpec{Version: "26.3.14.45", BinaryURL: "https://x/clickhouse"})

	require.Contains(t, args, "single_binary_location_url")
	require.Contains(t, args, "VERSION")
	assert.Equal(t, "https://x/clickhouse", *args["single_binary_location_url"])
	assert.Equal(t, "26.3.14.45", *args["VERSION"])
}

func TestClassifyBuildStage(t *testing.T) {
	// Lines as the Docker build of the vendored Dockerfile prints them.
	cases := []struct{ line, want string }{
		{"Pulling from library/ubuntu", stagePullBase},
		{"Selecting previously unselected package wget.", stagePackages},
		{"installing from single binary url: https://x/build_amd_debug/clickhouse", stageDownload},
		{"Decompressing the binary", stageInstall},
		{"Copying ClickHouse binary to /usr/bin/clickhouse.new", stageInstall},
		{"Step 19/29 : RUN clickhouse-local -q 'SELECT * FROM system.build_options'", stageFinalizing},
		{"Creating symlink /usr/bin/clickhouse-server to /usr/bin/clickhouse.", ""},
	}

	for _, c := range cases {
		assert.Equal(t, c.want, classifyBuildStage(c.line), c.line)
	}
}

func TestWithRetry(t *testing.T) {
	results := []error{assert.AnError, assert.AnError, nil}
	calls := 0
	fn := func() error {
		calls++
		return results[calls-1]
	}

	require.NoError(t, withRetry(context.Background(), 3, 0, fn))
	assert.Equal(t, 3, calls)

	calls = 0
	require.Error(t, withRetry(context.Background(), 2, 0, fn))
	assert.Equal(t, 2, calls)
}

func TestBuildManagerDisabled(t *testing.T) {
	var m *buildManager
	assert.False(t, m.enabled())

	m = newBuildManager(context.Background(), zerolog.Nop(), nil, nil, BuildSettings{Enabled: false})
	assert.False(t, m.enabled())
}
