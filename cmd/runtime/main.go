package main

import (
	"os"

	"example.org/agent-runtime/internal/gateway"
	"example.org/agent-runtime/internal/node"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--api" {
		os.Exit(gateway.Main(os.Args[2:]))
	}
	os.Exit(node.Main())
}
