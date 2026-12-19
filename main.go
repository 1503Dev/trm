package main

import (
	"fmt"
	"os"

	"1503dev/trm/internal/cli"
	"1503dev/trm/internal/daemon"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "__daemon" {
		if err := daemon.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "trm daemon:", err)
			os.Exit(1)
		}
		return
	}
	os.Exit(cli.Run(os.Args[1:]))
}
