package main

import (
	"fmt"
	"os"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Printf("feedloom %s (%s %s)\n", version, commit, date)
		return
	}
	fmt.Println("feedloom: bootstrap skeleton (see .fernflow/roadmaps/v0-mvp/roadmap.md)")
}
