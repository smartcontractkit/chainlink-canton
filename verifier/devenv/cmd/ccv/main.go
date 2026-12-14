package main

import (
	"github.com/smartcontractkit/chainlink-ccv/build/devenv/cli"

	_ "github.com/smartcontractkit/chainlink-canton/verifier/devenv" // register all canton-related devenv components
)

func main() {
	cli.RunCLI()
}
