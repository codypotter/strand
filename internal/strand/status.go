package strand

import (
	"os"
	"strconv"
	"strings"
)

type FileChange struct {
	Status string `json:"status"` // A, M, D, R, C, T, or ? for untracked
	Path   string `json:"path"`
}

// RepoStatus is one worktree's change relative to its base. Changed covers
// everything since the merge base: commits, uncommitted edits and new files.
type RepoStatus struct {
	Name        string       `json:"name"`
	Path        string       `json:"path"`
	Source      string       `json:"source"`
	Branch      string       `json:"branch"`
	Base        string       `json:"base"`
	MergeBase   string       `json:"merge_base"`
	Ahead       int          `json:"ahead"`
	Behind      int          `json:"behind"`
	Changed     []FileChange `json:"changed"`
	Uncommitted int          `json:"uncommitted"`
	Untracked   int          `json:"untracked"`
	Upstream    string       `json:"upstream,omitempty"`
	Unpushed    int          `json:"unpushed"`
	Missing     bool         `json:"missing,omitempty"`
	Error       string       `json:"error,omitempty"`
}

func (r RepoStatus) Dirty() bool  { return r.Uncommitted+r.Untracked > 0 }
func (r RepoStatus) Pushed() bool { return r.Upstream != "" && r.Unpushed == 0 }

func (s *Strand) Status() []RepoStatus {
	out := make([]RepoStatus, 0, len(s.Meta.Repos))
	for _, r := range s.Meta.Repos {
		out = append(out, s.repoStatus(r))
	}
	return out
}

func (s *Strand) repoStatus(r RepoRef) RepoStatus {
	st := RepoStatus{Name: r.Name, Path: s.WorktreePath(r), Source: r.Source, Base: r.Base, Changed: []FileChange{}}
	if _, err := os.Stat(st.Path); err != nil {
		st.Missing = true
		return st
	}
	p := st.Path
	var err error
	if st.Branch, err = git(p, "rev-parse", "--abbrev-ref", "HEAD"); err != nil {
		st.Error = err.Error()
		return st
	}
	if st.MergeBase, err = git(p, "merge-base", r.Base, "HEAD"); err != nil {
		st.Error = err.Error()
		return st
	}
	if lr, err := git(p, "rev-list", "--left-right", "--count", r.Base+"...HEAD"); err == nil {
		if f := strings.Fields(lr); len(f) == 2 {
			st.Behind, _ = strconv.Atoi(f[0])
			st.Ahead, _ = strconv.Atoi(f[1])
		}
	}
	ns, err := git(p, "diff", "--name-status", st.MergeBase)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	for _, l := range lines(ns) {
		f := strings.Split(l, "\t")
		if len(f) < 2 || f[0] == "" {
			continue
		}
		st.Changed = append(st.Changed, FileChange{Status: f[0][:1], Path: f[len(f)-1]})
	}
	if ut, err := git(p, "ls-files", "--others", "--exclude-standard"); err == nil {
		for _, l := range lines(ut) {
			st.Changed = append(st.Changed, FileChange{Status: "?", Path: l})
		}
	}
	if porcelain, err := git(p, "status", "--porcelain"); err == nil {
		for _, l := range lines(porcelain) {
			if strings.HasPrefix(l, "??") {
				st.Untracked++
			} else {
				st.Uncommitted++
			}
		}
	}
	if up, err := git(p, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err == nil {
		st.Upstream = up
		if n, err := git(p, "rev-list", "--count", "@{u}..HEAD"); err == nil {
			st.Unpushed, _ = strconv.Atoi(n)
		}
	}
	return st
}
