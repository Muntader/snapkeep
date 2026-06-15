package git

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

type Info struct {
	Branch string
	Commit string
}

const gitTimeout = 30 * time.Second

// needs git on PATH and read access to the repo
func GetInfo(repoPath string) *Info {
	info := &Info{}

	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()

	branch, err := exec.CommandContext(ctx, "git", "-C", repoPath, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err == nil {
		info.Branch = strings.TrimSpace(string(branch))
	}

	commit, err := exec.CommandContext(ctx, "git", "-C", repoPath, "rev-parse", "--short", "HEAD").Output()
	if err == nil {
		info.Commit = strings.TrimSpace(string(commit))
	}

	return info
}
