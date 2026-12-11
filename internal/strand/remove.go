package strand

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Remove deletes a strand's worktrees and folder. Without force it refuses if
// any repo has uncommitted work or commits that exist only locally. Branches
// are deleted only when nothing on them would be lost (no commits beyond the
// base, or everything pushed); otherwise they're kept.
func (s *Strand) Remove(o Options, force bool) error {
	w := o.out()
	if !o.NoFetch {
		for _, r := range s.Meta.Repos {
			if hasRemote(r.Source, "origin") {
				_, _ = git(r.Source, "fetch", "--quiet", "origin")
			}
		}
	}
	statuses := s.Status()
	var problems []string
	for _, st := range statuses {
		switch {
		case st.Missing:
		case st.Error != "":
			problems = append(problems, fmt.Sprintf("%s: %s", st.Name, st.Error))
		default:
			if st.Dirty() {
				problems = append(problems, fmt.Sprintf("%s: %d uncommitted, %d untracked files", st.Name, st.Uncommitted, st.Untracked))
			}
			if st.Ahead > 0 && !st.Pushed() {
				noun := "commits"
				if st.Ahead == 1 {
					noun = "commit"
				}
				problems = append(problems, fmt.Sprintf("%s: %d %s not pushed", st.Name, st.Ahead, noun))
			}
		}
	}
	if len(problems) > 0 && !force {
		return fmt.Errorf("strand %s has work that would be lost:\n  %s\n"+
			"commit and push it, or use --force (discards uncommitted work; unpushed branches are kept)",
			s.Meta.Name, strings.Join(problems, "\n  "))
	}

	for i, r := range s.Meta.Repos {
		st := statuses[i]
		wt := s.WorktreePath(r)
		if _, err := os.Stat(wt); err == nil {
			args := []string{"worktree", "remove"}
			if force {
				args = append(args, "--force")
			}
			if _, err := git(r.Source, append(args, wt)...); err != nil {
				return err
			}
		}
		_, _ = git(r.Source, "worktree", "prune")
		ref := "refs/heads/" + s.Meta.Branch
		if !gitOK(r.Source, "rev-parse", "--verify", "--quiet", ref) {
			fmt.Fprintf(w, "  %-22s worktree removed\n", r.Name)
			continue
		}
		if st.Error == "" && !st.Missing && (st.Ahead == 0 || st.Pushed()) {
			if _, err := git(r.Source, "branch", "-D", s.Meta.Branch); err != nil {
				return err
			}
			fmt.Fprintf(w, "  %-22s worktree removed, branch %s deleted\n", r.Name, s.Meta.Branch)
		} else {
			fmt.Fprintf(w, "  %-22s worktree removed, branch %s kept (has unpushed commits)\n", r.Name, s.Meta.Branch)
		}
	}

	for _, f := range []string{MetaFile, contextFile} {
		if err := os.Remove(filepath.Join(s.Dir, f)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Remove(s.Dir); err != nil {
		fmt.Fprintf(w, "  left %s in place: it still contains other files\n", s.Dir)
	}
	return nil
}
