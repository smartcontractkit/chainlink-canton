package contracts

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRetractedVersionsAreNotDistributed(t *testing.T) {
	t.Parallel()
	for pkg, versions := range RetractedVersions {
		for _, v := range versions {
			require.NotContainsf(t, ReleasedVersions[pkg], v, "retracted version %s %s must not be listed in ReleasedVersions", pkg, v)
			require.NotContainsf(t, Versions[pkg], v, "retracted version %s %s must not be listed in Versions", pkg, v)

			_, err := GetDar(pkg, v)
			require.ErrorContainsf(t, err, "retracted", "GetDar must reject retracted version %s %s", pkg, v)
		}
	}
}

func TestRetractedDarFilesRemainInReleasedDir(t *testing.T) {
	t.Parallel()
	// Retracted DARs are no longer distributed, but their files must stay in
	// dars/released: daml.yaml `upgrades:` references and dpm upgrade-check
	// rely on them.
	for pkg, versions := range RetractedVersions {
		for _, v := range versions {
			content, err := Dars.ReadFile(darPath(pkg, v))
			require.NoErrorf(t, err, "retracted DAR file must remain in dars/released for package %s version %s", pkg, v)
			require.NotEmptyf(t, content, "DAR content is empty for package %s version %s", pkg, v)
		}
	}
}

func TestEmbeddedArtifacts(t *testing.T) {
	t.Parallel()
	// This test checks that all embedded artifacts do actually exist by iterating over them and checking that the corresponding .dar file exists
	for pkg, versions := range Versions {
		for _, v := range versions {
			content, err := GetDar(pkg, v)
			require.NoErrorf(t, err, "failed to get DAR for package %s version %s", pkg, v)
			require.NotEmptyf(t, content, "DAR content is empty for package %s version %s", pkg, v)
		}
	}
	for pkg, versions := range LegacyVersions {
		for _, v := range versions {
			content, err := GetLegacyDar(pkg, v)
			require.NoErrorf(t, err, "failed to get legacy DAR for package %s version %s", pkg, v)
			require.NotEmptyf(t, content, "legacy DAR content is empty for package %s version %s", pkg, v)
		}
	}
}
