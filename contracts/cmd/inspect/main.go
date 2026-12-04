package main

import (
	"context"
	"flag"
	"io"
	"os"
	"path/filepath"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/smartcontractkit/chainlink-canton/contracts/v2/internal/darinfo"
)

func main() {
	ctx := context.Background()
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})

	output := flag.String("output", "", "Optional output Markdown file to write the output to")
	flag.Parse()

	arguments := flag.Args()
	if len(arguments) == 0 {
		log.Fatal().Msg("No files to inspect provided")
	}

	var files []string
	for _, argument := range arguments {
		matches, err := filepath.Glob(argument)
		if err != nil {
			log.Fatal().Err(err).Str("argument", argument).Msg("failed to glob argument")
		}
		files = append(files, matches...)
	}

	log.Info().Strs("files", files).Msg("Inspecting files")

	results, err := darinfo.Inspect(ctx, files)
	if err != nil {
		log.Fatal().Err(err).Msg("failed to inspect files")
	}

	var writer io.Writer
	if *output != "" {
		// Write to file
		file, err := os.Create(*output)
		if err != nil {
			log.Fatal().Err(err).Str("file", *output).Msg("failed to create output file")
		}
		writer = file
		defer file.Close()
	} else {
		// Print
		writer = os.Stdout
	}

	if err := darinfo.WriteMarkdown(writer, results); err != nil {
		log.Fatal().Err(err).Msg("failed to build markdown")
	}
}
