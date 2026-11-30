package main

import (
	"os"

	"github.com/MosetiReagan/runstead/internal/gateway"
	"github.com/MosetiReagan/runstead/internal/node"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--api" {
		os.Exit(gateway.Main(os.Args[2:]))
	}
	os.Exit(node.Main())
}
