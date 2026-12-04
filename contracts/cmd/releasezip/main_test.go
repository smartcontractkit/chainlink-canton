package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	contracts "github.com/smartcontractkit/chainlink-canton/contracts/v2"
)

// retractedDARNames returns the file names of all versions listed in
// contracts.RetractedVersions.
func retractedDARNames() []string {
	var names []string
	for pkg, versions := range contracts.RetractedVersions {
		for _, version := range versions {
			names = append(names, fmt.Sprintf("%s-%s.dar", pkg, version))
		}
	}
	slices.Sort(names)

	return names
}

func TestReleasedDARs(t *testing.T) {
	t.Parallel()

	dars, err := releasedDARs()
	require.NoError(t, err)
	require.NotEmpty(t, dars)
	for name, data := range dars {
		require.NotEmptyf(t, data, "DAR %s is empty", name)
	}
	// Retracted versions were removed from ReleasedVersions and must not ship.
	for _, name := range retractedDARNames() {
		require.NotContains(t, dars, name)
	}
}

func TestWriteZipAndVerifyZip(t *testing.T) {
	t.Parallel()

	contents := map[string][]byte{
		"PACKAGE_INFO.md":     []byte("# Packages\n"),
		"link-2.1.0.dar":      []byte("dar"),
		"mcms-core-2.0.0.dar": []byte("dar"),
	}

	out := filepath.Join(t.TempDir(), "release.zip")
	require.NoError(t, writeZip(out, contents))
	require.NoError(t, verifyZip(out, []string{"PACKAGE_INFO.md", "link-2.1.0.dar", "mcms-core-2.0.0.dar"}))

	// A zip whose entries do not match the expected files must fail verification.
	require.Error(t, verifyZip(out, []string{"PACKAGE_INFO.md"}))
}

func TestBuildPackageInfo(t *testing.T) {
	if _, err := exec.LookPath("dpm"); err != nil {
		t.Skip("dpm not installed")
	}
	t.Parallel()

	// Materialize one released DAR from the embed, like main does.
	dars, err := releasedDARs()
	require.NoError(t, err)
	require.NotEmpty(t, dars)
	names := slices.Sorted(maps.Keys(dars))

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, names[0]), dars[names[0]], 0o600))

	info, err := buildPackageInfo(context.Background(), dir, names[:1])
	require.NoError(t, err)
	require.Contains(t, string(info), "# Packages")
	require.Contains(t, string(info), names[0])
}
