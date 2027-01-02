package main

import (
	"fmt"
	"os"

	"tsdo/cmd"
)

func main() {
	if err := cmd.NewRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "tsdo:", err)
		os.Exit(cmd.ExitCode(err))
	}
}
