package strand

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
)

// Diff writes every repo's change since its merge base (commits, uncommitted
// edits and untracked files) as one stream, a header before each repo.
func (s *Strand) Diff(w io.Writer, color, stat bool) error {
	colorArg := "--color=never"
	if color {
		colorArg = "--color=always"
	}
	for _, st := range s.Status() {
		fmt.Fprintf(w, "\n══ %s  (%s since %s)\n", st.Name, st.Branch, st.Base)
		switch {
		case st.Missing:
			fmt.Fprintf(w, "worktree missing: %s\n", st.Path)
			continue
		case st.Error != "":
			fmt.Fprintf(w, "error: %s\n", st.Error)
			continue
		case len(st.Changed) == 0:
			fmt.Fprintln(w, "no changes")
			continue
		}
		args := []string{"-C", st.Path, "-c", "core.quotePath=false", "diff", colorArg}
		if stat {
			args = append(args, "--stat")
		}
		if err := run(w, "", append(args, st.MergeBase)...); err != nil {
			return err
		}
		for _, f := range st.Changed {
			if f.Status != "?" {
				continue
			}
			if stat {
				fmt.Fprintf(w, " %s (new, untracked)\n", f.Path)
				continue
			}
			// --no-index exits 1 when the files differ, which they always do here.
			err := run(w, st.Path, "diff", colorArg, "--no-index", "--", "/dev/null", f.Path)
			var ee *exec.ExitError
			if err != nil && !(errors.As(err, &ee) && ee.ExitCode() == 1) {
				return err
			}
		}
	}
	return nil
}

func run(w io.Writer, dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Stdout = w
	cmd.Stderr = w
	return cmd.Run()
}
