package main

import (
	"fmt"
	"os"

	"gobake/internal/cli"
)

func main() {
	if err := cli.StartInteractiveBuild(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
