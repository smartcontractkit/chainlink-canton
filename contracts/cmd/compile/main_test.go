package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	contracts "github.com/smartcontractkit/chainlink-canton/contracts/v2"
)

func TestVerifyReleasedDARs(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write := func(names ...string) {
		for _, name := range names {
			require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("dar"), 0o600))
		}
	}

	var darNames []string
	for _, versionsByPkg := range []map[contracts.Package][]string{contracts.ReleasedVersions, contracts.RetractedVersions} {
		for pkg, versions := range versionsByPkg {
			for _, version := range versions {
				darNames = append(darNames, fmt.Sprintf("%s-%s.dar", pkg, version))
			}
		}
	}
	write(darNames...)
	// Non-DAR files are ignored.
	write("PACKAGE_INFO.md")

	require.NoError(t, verifyReleasedDARs(dir))

	// An unregistered DAR fails the check.
	write("bogus-unregistered-9.9.9.dar")
	err := verifyReleasedDARs(dir)
	require.ErrorContains(t, err, "bogus-unregistered-9.9.9.dar")

	// A missing directory fails the check.
	require.Error(t, verifyReleasedDARs(filepath.Join(dir, "missing")))
}
