package strand

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// git runs a git command in dir and returns stdout without the trailing newline.
func git(dir string, args ...string) (string, error) {
	full := append([]string{"-C", dir, "-c", "core.quotePath=false"}, args...)
	cmd := exec.Command("git", full...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func gitOK(dir string, args ...string) bool {
	_, err := git(dir, args...)
	return err == nil
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// defaultBase picks the ref a new strand branch starts from: the remote's
// default branch if known, else main/master.
func defaultBase(repo string) (string, error) {
	if ref, err := git(repo, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil {
		return ref, nil
	}
	for _, b := range []string{"origin/main", "origin/master", "main", "master"} {
		if gitOK(repo, "rev-parse", "--verify", "--quiet", b+"^{commit}") {
			return b, nil
		}
	}
	return "", fmt.Errorf("%s: can't find a base branch (no origin/HEAD, main or master)", repo)
}

func hasRemote(repo, name string) bool {
	return gitOK(repo, "remote", "get-url", name)
}
