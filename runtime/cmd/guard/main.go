package main

import (
	"fmt"
	"os"
)

const version = "0.1.0"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "version" {
		fmt.Println("baori guard " + version)
		return nil
	}
	return fmt.Errorf("baori guard %s: the guard is not built yet, only `guard version` works", version)
}
