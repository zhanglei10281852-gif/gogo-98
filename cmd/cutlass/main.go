// Command cutlass is the Cutlass entry point.
package main

import (
	"os"

	"Cutlass/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
