package strand

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var nameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

type Options struct {
	Out     io.Writer // progress output; nil discards it
	NoFetch bool      // skip `git fetch origin` before branching
}

func (o Options) out() io.Writer {
	if o.Out == nil {
		return io.Discard
	}
	return o.Out
}

// Create makes a new strand with one worktree per repo.
func Create(cfg Config, name string, repos []string, o Options) (*Strand, error) {
	if !nameRE.MatchString(name) {
		return nil, fmt.Errorf("invalid strand name %q: use letters, digits, '.', '_' and '-'", name)
	}
	branch := cfg.BranchPrefix + name
	if err := exec.Command("git", "check-ref-format", "--branch", branch).Run(); err != nil {
		return nil, fmt.Errorf("%q isn't a valid branch name", branch)
	}
	if len(repos) == 0 {
		return nil, fmt.Errorf("a strand needs at least one repo")
	}
	sources, err := resolveRepos(cfg, repos)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(cfg.Home, name)
	if _, err := os.Stat(dir); err == nil {
		return nil, fmt.Errorf("strand %q already exists at %s (use strand add)", name, dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Strand{Dir: dir, Meta: Meta{
		Name:    name,
		Branch:  branch,
		Created: time.Now().UTC().Truncate(time.Second),
		Repos:   []RepoRef{},
	}}
	if err := s.Save(); err != nil {
		return nil, err
	}
	fmt.Fprintf(o.out(), "strand %s → %s\n", name, dir)
	for _, src := range sources {
		if err := s.addSource(src, o); err != nil {
			return s, err
		}
	}
	return s, nil
}

// Add brings more repos into an existing strand.
func (s *Strand) Add(cfg Config, repos []string, o Options) error {
	sources, err := resolveRepos(cfg, repos)
	if err != nil {
		return err
	}
	for _, src := range sources {
		if err := s.addSource(src, o); err != nil {
			return err
		}
	}
	return nil
}

// resolveRepos turns repo names (looked up under cfg.Root) or paths into
// main-checkout paths, failing before anything is created.
func resolveRepos(cfg Config, repos []string) ([]string, error) {
	out := make([]string, 0, len(repos))
	for _, repo := range repos {
		p := repo
		if !filepath.IsAbs(p) && !strings.ContainsRune(p, filepath.Separator) {
			p = filepath.Join(cfg.Root, p)
		}
		p, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		top, err := git(p, "rev-parse", "--show-toplevel")
		if err != nil {
			return nil, fmt.Errorf("%s isn't a git repo (repo names are looked up in %s)", repo, cfg.Root)
		}
		out = append(out, top)
	}
	return out, nil
}

func (s *Strand) addSource(src string, o Options) error {
	w := o.out()
	name := filepath.Base(src)
	for _, r := range s.Meta.Repos {
		if r.Name == name {
			return fmt.Errorf("%s is already in strand %s", name, s.Meta.Name)
		}
	}
	wt := filepath.Join(s.Dir, name)
	if _, err := os.Stat(wt); err == nil {
		return fmt.Errorf("%s already exists", wt)
	}
	if !o.NoFetch && hasRemote(src, "origin") {
		if _, err := git(src, "fetch", "--quiet", "origin"); err != nil {
			fmt.Fprintf(w, "  %s: fetch failed, using local refs (%v)\n", name, err)
		}
	}
	base, err := defaultBase(src)
	if err != nil {
		return err
	}
	branch := s.Meta.Branch
	if gitOK(src, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch) {
		if _, err := git(src, "worktree", "add", "--quiet", wt, branch); err != nil {
			return err
		}
		fmt.Fprintf(w, "  %-22s existing branch %s\n", name, branch)
	} else {
		if _, err := git(src, "worktree", "add", "--quiet", "--no-track", "-b", branch, wt, base); err != nil {
			return err
		}
		fmt.Fprintf(w, "  %-22s new branch %s from %s\n", name, branch, base)
	}
	if err := copyIncludes(src, wt, w); err != nil {
		fmt.Fprintf(w, "    warning: %v\n", err)
	}
	runSetup(src, wt, s.Meta.Name, w)
	s.Meta.Repos = append(s.Meta.Repos, RepoRef{Name: name, Source: src, Base: base})
	return s.Save()
}

// copyIncludes copies files a fresh worktree lacks (usually gitignored, like
// .env) from the main checkout. Patterns come from the repo's .strandinclude,
// one glob per line, relative to the repo root.
func copyIncludes(src, dst string, w io.Writer) error {
	b, err := os.ReadFile(filepath.Join(src, ".strandinclude"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(b), "\n") {
		pat := strings.TrimSpace(line)
		if pat == "" || strings.HasPrefix(pat, "#") {
			continue
		}
		matches, err := filepath.Glob(filepath.Join(src, pat))
		if err != nil {
			return fmt.Errorf(".strandinclude: bad pattern %q", pat)
		}
		for _, m := range matches {
			rel, err := filepath.Rel(src, m)
			if err != nil || strings.HasPrefix(rel, "..") {
				continue
			}
			d := filepath.Join(dst, rel)
			if _, err := os.Lstat(d); err == nil {
				continue // already present, e.g. tracked
			}
			info, err := os.Lstat(m)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(d), 0o755); err != nil {
				return err
			}
			if info.IsDir() {
				err = os.CopyFS(d, os.DirFS(m))
			} else {
				err = copyFile(m, d, info.Mode())
			}
			if err != nil {
				return fmt.Errorf("copying %s: %w", rel, err)
			}
			fmt.Fprintf(w, "    copied %s\n", rel)
		}
	}
	return nil
}

func copyFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// runSetup runs the repo's optional .strand-setup script inside the new
// worktree (install deps, etc). Failure is reported but not fatal.
func runSetup(src, wt, name string, w io.Writer) {
	script := filepath.Join(wt, ".strand-setup")
	info, err := os.Stat(script)
	if err != nil || info.IsDir() {
		return
	}
	if info.Mode()&0o111 == 0 {
		fmt.Fprintf(w, "    skipping .strand-setup: not executable\n")
		return
	}
	fmt.Fprintf(w, "    running .strand-setup\n")
	cmd := exec.Command(script)
	cmd.Dir = wt
	cmd.Stdout, cmd.Stderr = w, w
	cmd.Env = append(os.Environ(), "STRAND_NAME="+name, "STRAND_SOURCE="+src)
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(w, "    warning: .strand-setup failed: %v\n", err)
	}
}
