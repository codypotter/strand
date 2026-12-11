// Command strand manages features that span several repos: one folder of git
// worktrees per feature, all on the same branch, reviewed as one change.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/codypotter/strand/internal/strand"
)

var version = "dev"

const usage = `strand: one feature, many repos.

Usage:
  strand new <name> <repo>...   create a strand: a worktree per repo on branch <name>
  strand add <repo>...          add repos to the current strand (or --to <strand>)
  strand status [strand]        what changed in each repo since its base (--json)
  strand diff [strand]          full diff across all repos, in your git pager (--stat)
  strand review [strand]        open the cross-repo review in Neovim (:StrandReview)
  strand ls                     list strands (-q for names only)
  strand path [strand]          print a strand's folder: cd "$(strand path x)"
  strand done [strand]          remove a strand's worktrees; refuses if work would be lost (--force)

[strand] is a strand name or path; it defaults to the strand containing the
current directory. Repos are names under $STRAND_ROOT, or paths.

Per repo (optional, both committed to the repo):
  .strandinclude   globs of gitignored files to copy into new worktrees (e.g. .env)
  .strand-setup    executable run inside each new worktree (install deps, etc)

Environment:
  STRAND_ROOT           where your repos live (default ~/projects)
  STRAND_HOME           where strands live (default $STRAND_ROOT/.features)
  STRAND_BRANCH_PREFIX  prefix for branch names, e.g. "cody/"
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "strand:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	case "version", "--version":
		fmt.Println(version)
		return nil
	}
	cfg, err := strand.LoadConfig()
	if err != nil {
		return err
	}
	switch cmd {
	case "new":
		return cmdNew(cfg, rest)
	case "add":
		return cmdAdd(cfg, rest)
	case "status", "st":
		return cmdStatus(cfg, rest)
	case "diff":
		return cmdDiff(cfg, rest)
	case "review":
		return cmdReview(cfg, rest)
	case "ls", "list":
		return cmdList(cfg, rest)
	case "path":
		return cmdPath(cfg, rest)
	case "done", "rm":
		return cmdDone(cfg, rest)
	}
	return fmt.Errorf("unknown command %q (see strand help)", cmd)
}

func cmdNew(cfg strand.Config, args []string) error {
	pos, fl, err := parse(args, spec{"no-fetch": false})
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return fmt.Errorf("usage: strand new <name> <repo>...")
	}
	s, err := strand.Create(cfg, pos[0], pos[1:], strand.Options{Out: os.Stdout, NoFetch: fl.has("no-fetch")})
	if err != nil {
		return err
	}
	fmt.Printf("\nnext:  cd %s && claude\n", shellQuote(tilde(s.Dir)))
	return nil
}

func cmdAdd(cfg strand.Config, args []string) error {
	pos, fl, err := parse(args, spec{"no-fetch": false, "to": true})
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return fmt.Errorf("usage: strand add <repo>... [--to <strand>]")
	}
	s, err := strand.Find(cfg, fl["to"])
	if err != nil {
		return err
	}
	return s.Add(cfg, pos, strand.Options{Out: os.Stdout, NoFetch: fl.has("no-fetch")})
}

func cmdStatus(cfg strand.Config, args []string) error {
	pos, fl, err := parse(args, spec{"json": false})
	if err != nil {
		return err
	}
	s, err := strand.Find(cfg, first(pos))
	if err != nil {
		return err
	}
	sts := s.Status()
	if fl.has("json") {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{
			"name": s.Meta.Name, "dir": s.Dir, "branch": s.Meta.Branch, "repos": sts,
		})
	}
	fmt.Printf("%s  %s  (branch %s)\n", s.Meta.Name, tilde(s.Dir), s.Meta.Branch)
	for _, r := range sts {
		fmt.Printf("\n  %s  %s\n", r.Name, summary(r))
		for _, f := range r.Changed {
			fmt.Printf("      %s %s\n", f.Status, f.Path)
		}
	}
	return nil
}

func summary(r strand.RepoStatus) string {
	if r.Missing {
		return "worktree missing"
	}
	if r.Error != "" {
		return "error: " + r.Error
	}
	pos := fmt.Sprintf("%d ahead", r.Ahead)
	if r.Behind > 0 {
		pos += fmt.Sprintf(", %d behind", r.Behind)
	}
	parts := []string{pos + " of " + r.Base, plural(len(r.Changed), "file") + " changed"}
	if r.Dirty() {
		parts = append(parts, fmt.Sprintf("%d uncommitted", r.Uncommitted+r.Untracked))
	}
	switch {
	case r.Ahead == 0:
	case r.Pushed():
		parts = append(parts, "pushed")
	case r.Upstream != "":
		parts = append(parts, fmt.Sprintf("%d unpushed", r.Unpushed))
	default:
		parts = append(parts, "not pushed")
	}
	return strings.Join(parts, " · ")
}

func cmdDiff(cfg strand.Config, args []string) error {
	pos, fl, err := parse(args, spec{"stat": false})
	if err != nil {
		return err
	}
	s, err := strand.Find(cfg, first(pos))
	if err != nil {
		return err
	}
	return withPager(func(w io.Writer, color bool) error { return s.Diff(w, color, fl.has("stat")) })
}

func cmdReview(cfg strand.Config, args []string) error {
	pos, _, err := parse(args, spec{})
	if err != nil {
		return err
	}
	s, err := strand.Find(cfg, first(pos))
	if err != nil {
		return err
	}
	nvim, err := exec.LookPath("nvim")
	if err != nil {
		return fmt.Errorf("review needs Neovim with the strand plugin; use `strand diff` instead")
	}
	return syscall.Exec(nvim, []string{"nvim", "-c", "StrandReview " + s.Dir}, os.Environ())
}

func cmdList(cfg strand.Config, args []string) error {
	_, fl, err := parse(args, spec{"q": false})
	if err != nil {
		return err
	}
	all, err := strand.List(cfg)
	if err != nil {
		return err
	}
	for _, s := range all {
		if fl.has("q") {
			fmt.Println(s.Meta.Name)
			continue
		}
		files, dirty := 0, false
		names := make([]string, 0, len(s.Meta.Repos))
		for _, r := range s.Status() {
			files += len(r.Changed)
			dirty = dirty || r.Dirty()
			names = append(names, r.Name)
		}
		state := ""
		if dirty {
			state = " · uncommitted work"
		}
		fmt.Printf("%-24s %s · %s changed%s\n", s.Meta.Name, strings.Join(names, ", "), plural(files, "file"), state)
	}
	if len(all) == 0 && !fl.has("q") {
		fmt.Printf("no strands in %s (start one with strand new)\n", tilde(cfg.Home))
	}
	return nil
}

func cmdPath(cfg strand.Config, args []string) error {
	pos, _, err := parse(args, spec{})
	if err != nil {
		return err
	}
	s, err := strand.Find(cfg, first(pos))
	if err != nil {
		return err
	}
	fmt.Println(s.Dir)
	return nil
}

func cmdDone(cfg strand.Config, args []string) error {
	pos, fl, err := parse(args, spec{"force": false, "f": false, "no-fetch": false})
	if err != nil {
		return err
	}
	s, err := strand.Find(cfg, first(pos))
	if err != nil {
		return err
	}
	if err := s.Remove(strand.Options{Out: os.Stdout, NoFetch: fl.has("no-fetch")}, fl.has("force") || fl.has("f")); err != nil {
		return err
	}
	fmt.Printf("strand %s done\n", s.Meta.Name)
	return nil
}

// withPager sends output through git's configured pager (so delta etc. apply)
// when stdout is a terminal.
func withPager(fn func(w io.Writer, color bool) error) error {
	if fi, err := os.Stdout.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return fn(os.Stdout, false)
	}
	out, _ := exec.Command("git", "var", "GIT_PAGER").Output()
	pager := strings.TrimSpace(string(out))
	if pager == "" || pager == "cat" {
		return fn(os.Stdout, true)
	}
	cmd := exec.Command("sh", "-c", pager)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = os.Environ()
	if os.Getenv("LESS") == "" {
		cmd.Env = append(cmd.Env, "LESS=FRX")
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fn(os.Stdout, true)
	}
	fnErr := fn(in, true)
	in.Close()
	waitErr := cmd.Wait()
	if fnErr != nil && waitErr == nil {
		// Quitting the pager early breaks the pipe; that isn't an error.
		if _, isExit := fnErr.(*exec.ExitError); !isExit {
			return fnErr
		}
	}
	return nil
}

// spec maps flag names to whether they take a value. Flags may appear
// anywhere, as -x, --x, --x=v or --x v.
type spec map[string]bool

type flags map[string]string

func (f flags) has(name string) bool { _, ok := f[name]; return ok }

func parse(args []string, sp spec) ([]string, flags, error) {
	var pos []string
	fl := flags{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimLeft(a, "-"), "=")
		takes, known := sp[name]
		if !known {
			return nil, nil, fmt.Errorf("unknown flag %s", a)
		}
		switch {
		case takes && !hasVal:
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("flag %s needs a value", a)
			}
			i++
			val = args[i]
		case !takes && hasVal:
			return nil, nil, fmt.Errorf("flag %s doesn't take a value", a)
		}
		fl[name] = val
	}
	return pos, fl, nil
}

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func tilde(p string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, p); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.Join("~", rel)
		}
	}
	return p
}

func shellQuote(s string) string {
	if !strings.ContainsAny(s, " '\"$`\\") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
