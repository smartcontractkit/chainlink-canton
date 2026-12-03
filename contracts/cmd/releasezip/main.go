// Command releasezip builds the chainlink-ccip release zip from the DARs in
// dars/released, excluding retracted versions (see contracts.RetractedVersions).
//
// Retracted DARs stay in dars/released (daml.yaml `upgrades:` references and
// dpm upgrade-check rely on them) but must no longer be shipped in release
// artifacts.
package main

import (
	"archive/zip"
	"compress/flate"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	contracts "github.com/smartcontractkit/chainlink-canton/contracts/v2"
)

func main() {
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})

	darsDir := flag.String("dars", "dars/released", "Directory containing the released DARs to package")
	out := flag.String("out", "", "Output zip file path")
	flag.Parse()

	if *out == "" {
		log.Fatal().Msg("-out is required")
	}

	// Resolve retracted DAR file names and make sure each one actually exists,
	// so a typo in RetractedVersions fails the release instead of silently
	// shipping a retracted package.
	retractedNames := retractedFileNames(*darsDir)

	entries, err := os.ReadDir(*darsDir)
	if err != nil {
		log.Fatal().Err(err).Str("dir", *darsDir).Msg("failed to read dars directory")
	}

	var included []string
	for _, entry := range entries {
		if entry.IsDir() {
			log.Fatal().Str("name", entry.Name()).Msg("unexpected subdirectory in dars directory")
		}
		if retractedNames[entry.Name()] {
			continue
		}
		included = append(included, entry.Name())
	}
	slices.Sort(included)

	if err := writeZip(*out, *darsDir, included); err != nil {
		log.Fatal().Err(err).Str("out", *out).Msg("failed to write zip")
	}

	if err := verifyZip(*out, retractedNames, len(included)); err != nil {
		log.Fatal().Err(err).Str("out", *out).Msg("zip verification failed")
	}

	excluded := make([]string, 0, len(retractedNames))
	for name := range retractedNames {
		excluded = append(excluded, name)
	}
	slices.Sort(excluded)

	log.Info().
		Str("out", *out).
		Int("included", len(included)).
		Strs("excluded", excluded).
		Msg("Release zip created")
}

// retractedFileNames maps the file name of every retracted package version to
// true, failing if the file is missing from darsDir.
func retractedFileNames(darsDir string) map[string]bool {
	names := make(map[string]bool)
	for pkg, versions := range contracts.RetractedVersions {
		for _, version := range versions {
			name := fmt.Sprintf("%s-%s.dar", pkg, version)
			if _, err := os.Stat(filepath.Join(darsDir, name)); err != nil {
				log.Fatal().Err(err).Str("file", name).Msg("retracted DAR not found in dars directory")
			}
			names[name] = true
		}
	}

	return names
}

func writeZip(outPath, darsDir string, files []string) error {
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

	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(darsDir, name))
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		// Entries are stored flat (basename only), matching the previous `zip -j` behavior.
		// Method must be set explicitly: the zero value is zip.Store, which would
		// bypass compression entirely (including the registered Deflate compressor).
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			return fmt.Errorf("add %s to zip: %w", name, err)
		}
		if _, err := w.Write(data); err != nil {
			return fmt.Errorf("write %s to zip: %w", name, err)
		}
	}

	if err := zw.Close(); err != nil {
		return fmt.Errorf("close zip writer: %w", err)
	}

	return outFile.Close()
}

// verifyZip re-opens the finished zip and asserts that no retracted entry is
// present and that the entry count matches the files written.
func verifyZip(outPath string, retractedNames map[string]bool, wantEntries int) error {
	r, err := zip.OpenReader(outPath)
	if err != nil {
		return fmt.Errorf("open zip for verification: %w", err)
	}
	defer r.Close()

	if len(r.File) != wantEntries {
		return fmt.Errorf("expected %d entries, found %d", wantEntries, len(r.File))
	}
	for _, f := range r.File {
		if retractedNames[f.Name] {
			return fmt.Errorf("retracted DAR %s is present in the zip", f.Name)
		}
	}

	return nil
}
