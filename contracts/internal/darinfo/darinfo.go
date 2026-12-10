// Package darinfo inspects DAR files via dpm and renders the PACKAGE_INFO.md
// package overview. It is shared by cmd/inspect and cmd/releasezip so that the
// package overview of the release zip is generated with the same logic.
package darinfo

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	md "github.com/nao1215/markdown"
)

// skippedPrefixes lists stdlib package name prefixes that are omitted from the
// dependency tables.
var skippedPrefixes = []string{
	"daml-prim",
	"daml-stdlib",
	"ghc-stdlib",
}

// Package is a package contained in a DAR file.
type Package struct {
	Name      string
	Version   string
	PackageID string
}

// Result is the inspection result of a single DAR file.
type Result struct {
	Filename           string
	MainPackageID      string
	MainPackageName    string
	MainPackageVersion string
	Packages           []Package
}

// Inspect runs `dpm inspect-dar --json` on every file and returns the results
// sorted by filename.
func Inspect(ctx context.Context, files []string) ([]Result, error) {
	results := make([]Result, len(files))
	errs := make([]error, len(files))
	wg := sync.WaitGroup{}
	for i, file := range files {
		wg.Go(func() {
			results[i], errs[i] = inspectFile(ctx, file)
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	slices.SortFunc(results, func(a, b Result) int {
		return strings.Compare(a.Filename, b.Filename)
	})

	return results, nil
}

func inspectFile(ctx context.Context, file string) (Result, error) {
	cmd := exec.CommandContext(ctx, "dpm", "inspect-dar", "--json", file)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return Result{}, fmt.Errorf("failed to inspect file %s: %w: %s", file, err, string(out))
	}
	var output inspectOutput
	if err := json.Unmarshal(out, &output); err != nil {
		return Result{}, fmt.Errorf("failed to parse inspect output for %s: %w: %s", file, err, string(out))
	}

	result := Result{
		Filename:           filepath.Base(file),
		MainPackageID:      output.MainPackageId,
		MainPackageName:    output.Packages[output.MainPackageId].Name,
		MainPackageVersion: output.Packages[output.MainPackageId].Version,
	}
	for packageId, p := range output.Packages {
		// Remove stdlib packages
		if slices.ContainsFunc(skippedPrefixes, func(prefix string) bool {
			return strings.HasPrefix(p.Name, prefix)
		}) {
			continue
		}

		result.Packages = append(result.Packages, Package{
			Name:      p.Name,
			Version:   p.Version,
			PackageID: packageId,
		})
	}

	// Sort packages alphabetically
	slices.SortFunc(result.Packages, func(a, b Package) int {
		return strings.Compare(a.Name, b.Name)
	})

	return result, nil
}

// WriteMarkdown renders the inspection results as the PACKAGE_INFO.md document.
func WriteMarkdown(w io.Writer, results []Result) error {
	m := md.NewMarkdown(w)
	m.H1("Packages")

	for _, result := range results {
		m.H2(fmt.Sprintf(`<a name="%s"></a>%s`, result.MainPackageID, result.Filename))

		m.BulletList(
			fmt.Sprintf("Name: `%s`", result.MainPackageName),
			fmt.Sprintf("Version: `%s`", result.MainPackageVersion),
			fmt.Sprintf("Package ID: `%s`", result.MainPackageID),
		)

		m.H3("Dependencies:")
		var rows [][]string
		for _, pkg := range result.Packages {
			rows = append(rows, []string{fmt.Sprintf("`%s`", pkg.Name), fmt.Sprintf("`%s`", pkg.Version), fmt.Sprintf("[`%s`](#%s)", pkg.PackageID, pkg.PackageID)})
		}
		m.Table(md.TableSet{
			Header: []string{"Package Name", "Version", "Package ID"},
			Rows:   rows,
		})
	}

	return m.Build()
}

type inspectOutput struct {
	Files         []string `json:"files"`
	MainPackageId string   `json:"main_package_id"`
	Packages      map[string]struct {
		Name    string `json:"name"`
		Path    string `json:"path"`
		Version string `json:"version"`
	} `json:"packages"`
}
