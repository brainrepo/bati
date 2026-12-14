package main

import (
	"errors"
	"path/filepath"
)

func cmdRm(wtArg string) error {
	wt, err := run(wtArg, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	common, err := run(wt, "git", "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	if filepath.Dir(common) == wt {
		return errors.New("refusing to remove the main checkout")
	}
	if err := runLoud(wt, "docker", "compose", "down", "-v", "--remove-orphans", "--rmi", "local"); err != nil {
		return err
	}
	// no --force: uncommitted agent work makes this fail instead of vanishing
	_, err = run(filepath.Dir(common), "git", "worktree", "remove", wt)
	return err
}
