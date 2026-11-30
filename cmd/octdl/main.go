package main

import (
	"fmt"
	"os"

	"github.com/overcumatosis/octdl/internal/cli"
)

var version = "dev"

func main() {
	if err := cli.Execute(version); err != nil {
		fmt.Fprintf(os.Stderr, "octdl: %v\n", err)
		os.Exit(1)
	}
}
