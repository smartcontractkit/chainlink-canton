// Command releasezip builds the chainlink-ccip release zip. It packages
// exactly the DARs whose package versions are listed in
// contracts.ReleasedVersions, taking their content from the DARs embedded in
// this module (see contracts.GetDar), so retracted versions (see
// contracts.RetractedVersions) and any other unregistered file can never ship.
//
// Retracted DARs stay in dars/released (daml.yaml `upgrades:` references and
// dpm upgrade-check rely on them) but are no longer distributed.
package main

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	contracts "github.com/smartcontractkit/chainlink-canton/contracts/v2"
	"github.com/smartcontractkit/chainlink-canton/contracts/v2/internal/darinfo"
)

// packageInfoName is the name of the generated package overview entry in the
// zip.
const packageInfoName = "PACKAGE_INFO.md"

func main() {
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	ctx := context.Background()

	out := flag.String("out", "", "Output zip file path")
	flag.Parse()

	if *out == "" {
		log.Fatal().Msg("-out is required")
	}

	// Only DARs of versions marked as released are shipped, sourced from the
	// artifacts embedded in this module.
	dars, err := releasedDARs()
	if err != nil {
		log.Fatal().Err(err).Msg("failed to load released DARs")
	}
	if len(dars) == 0 {
		log.Fatal().Msg("no released DARs listed in contracts.ReleasedVersions")
	}
	names := slices.Sorted(maps.Keys(dars))

	// Materialize the DARs so dpm inspect-dar can read them.
	tmpDir, err := os.MkdirTemp("", "releasezip-dars")
	if err != nil {
		log.Fatal().Err(err).Msg("failed to create temporary directory")
	}
	defer os.RemoveAll(tmpDir)
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(tmpDir, name), dars[name], 0o600); err != nil {
			log.Fatal().Err(err).Str("file", name).Msg("failed to materialize DAR")
		}
	}

	// Generate the package overview from exactly the DARs that ship in the zip.
	packageInfo, err := buildPackageInfo(ctx, tmpDir, names)
	if err != nil {
		log.Fatal().Err(err).Msg("failed to generate package info")
	}

	contents := maps.Clone(dars)
	contents[packageInfoName] = packageInfo
	if err := writeZip(*out, contents); err != nil {
		log.Fatal().Err(err).Str("out", *out).Msg("failed to write zip")
	}

	if err := verifyZip(*out, slices.Concat(names, []string{packageInfoName})); err != nil {
		log.Fatal().Err(err).Str("out", *out).Msg("zip verification failed")
	}

	log.Info().
		Str("out", *out).
		Int("includedDars", len(dars)).
		Str("packageInfo", packageInfoName).
		Msg("Release zip created")
}

// releasedDARs returns the content of every DAR listed in
// contracts.ReleasedVersions, keyed by file name, loaded from the artifacts
// embedded in this module.
func releasedDARs() (map[string][]byte, error) {
	dars := make(map[string][]byte)
	for pkg, versions := range contracts.ReleasedVersions {
		for _, version := range versions {
			name := fmt.Sprintf("%s-%s.dar", pkg, version)
			data, err := contracts.GetDar(pkg, version)
			if err != nil {
				return nil, fmt.Errorf("released DAR %s: %w", name, err)
			}
			dars[name] = data
		}
	}

	return dars, nil
}

// buildPackageInfo renders the PACKAGE_INFO.md package overview from exactly
// the DARs that ship in the zip. Requires dpm on PATH.
func buildPackageInfo(ctx context.Context, darsDir string, included []string) ([]byte, error) {
	paths := make([]string, 0, len(included))
	for _, name := range included {
		paths = append(paths, filepath.Join(darsDir, name))
	}
	results, err := darinfo.Inspect(ctx, paths)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := darinfo.WriteMarkdown(&buf, results); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func writeZip(outPath string, files map[string][]byte) error {
	outFile, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create zip: %w", err)
	}
	defer outFile.Close()

	zw := zip.NewWriter(outFile)
	// Match the previous `zip -9` behavior.
	zw.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.BestCompression)
	})

	// Entries are stored flat (basename only), matching the previous `zip -j` behavior.
	// Method must be set explicitly: the zero value is zip.Store, which would
	// bypass compression entirely (including the registered Deflate compressor).
	for _, name := range slices.Sorted(maps.Keys(files)) {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			return fmt.Errorf("add %s to zip: %w", name, err)
		}
		if _, err := w.Write(files[name]); err != nil {
			return fmt.Errorf("write %s to zip: %w", name, err)
		}
	}

	if err := zw.Close(); err != nil {
		return fmt.Errorf("close zip writer: %w", err)
	}

	return outFile.Close()
}

// verifyZip re-opens the finished zip and asserts that its entries match the
// expected released DARs exactly: no unregistered file and no missing file.
func verifyZip(outPath string, wantNames []string) error {
	r, err := zip.OpenReader(outPath)
	if err != nil {
		return fmt.Errorf("open zip for verification: %w", err)
	}
	defer r.Close()

	got := make([]string, 0, len(r.File))
	for _, f := range r.File {
		got = append(got, f.Name)
	}
	slices.Sort(got)
	want := slices.Clone(wantNames)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		return fmt.Errorf("zip entries %v do not match expected released DARs %v", got, want)
	}

	return nil
}
