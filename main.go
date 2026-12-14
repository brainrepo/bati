// bati creates a git worktree with its own isolated docker compose stack:
// own project name (=> own networks), own host ports, and volumes cloned
// from the source checkout (Postgres data, uploads, Redis, ...).
//
//	bati new <source-path> <branch>
//	bati rm  <worktree-path>
//	bati ports <worktree-path>
package main

import (
	"errors"
	"fmt"
	"os"
)

func main() {
	var err error
	switch {
	case len(os.Args) == 4 && os.Args[1] == "new":
		err = cmdNew(os.Args[2], os.Args[3])
	case len(os.Args) == 3 && os.Args[1] == "rm":
		err = cmdRm(os.Args[2])
	case len(os.Args) == 3 && os.Args[1] == "ports":
		err = cmdPorts(os.Args[2])
	default:
		err = errors.New("usage: bati new <source-path> <branch> | bati rm <worktree-path> | bati ports <worktree-path>")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bati:", err)
		os.Exit(1)
	}
}
