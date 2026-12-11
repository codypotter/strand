package strand

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// setup builds STRAND_ROOT with repos cloned from bare "remotes", isolated
// from the user's git config.
func setup(t *testing.T, names ...string) Config {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitconfig := filepath.Join(base, "gitconfig")
	must(t, os.WriteFile(gitconfig, []byte("[user]\n\tname = Test\n\temail = test@example.com\n[init]\n\tdefaultBranch = main\n"), 0o644))
	t.Setenv("GIT_CONFIG_GLOBAL", gitconfig)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	root := filepath.Join(base, "projects")
	for _, n := range names {
		seed := filepath.Join(base, "seed", n)
		must(t, os.MkdirAll(seed, 0o755))
		sh(t, seed, "git", "init", "-q")
		must(t, os.WriteFile(filepath.Join(seed, "README.md"), []byte(n+"\n"), 0o644))
		must(t, os.WriteFile(filepath.Join(seed, ".gitignore"), []byte(".env\n"), 0o644))
		sh(t, seed, "git", "add", ".")
		sh(t, seed, "git", "commit", "-qm", "init")
		bare := filepath.Join(base, "remotes", n+".git")
		sh(t, base, "git", "clone", "-q", "--bare", seed, bare)
		sh(t, base, "git", "clone", "-q", bare, filepath.Join(root, n))
	}
	return Config{Root: root, Home: filepath.Join(root, ".features")}
}

func sh(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(content), 0o644))
}

func changed(st RepoStatus) map[string]string {
	m := map[string]string{}
	for _, f := range st.Changed {
		m[f.Path] = f.Status
	}
	return m
}

func TestLifecycle(t *testing.T) {
	cfg := setup(t, "tool", "service")
	s, err := Create(cfg, "invoice-export", []string{"tool", "service"}, Options{})
	must(t, err)

	for _, r := range []string{"tool", "service"} {
		wt := filepath.Join(cfg.Home, "invoice-export", r)
		if got := sh(t, wt, "git", "branch", "--show-current"); got != "invoice-export" {
			t.Fatalf("%s on branch %q", r, got)
		}
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "CLAUDE.md")); err != nil {
		t.Fatal("CLAUDE.md not written")
	}

	// In tool: one commit, one uncommitted edit, one untracked file.
	tool := filepath.Join(s.Dir, "tool")
	write(t, filepath.Join(tool, "cmd.go"), "package main\n")
	sh(t, tool, "git", "add", ".")
	sh(t, tool, "git", "commit", "-qm", "add cmd")
	write(t, filepath.Join(tool, "README.md"), "changed\n")
	write(t, filepath.Join(tool, "notes.txt"), "new\n")

	sts := s.Status()
	ts, ss := sts[0], sts[1]
	if ts.Ahead != 1 || ts.Uncommitted != 1 || ts.Untracked != 1 {
		t.Fatalf("tool status: %+v", ts)
	}
	want := map[string]string{"cmd.go": "A", "README.md": "M", "notes.txt": "?"}
	if got := changed(ts); len(got) != len(want) || got["cmd.go"] != "A" || got["README.md"] != "M" || got["notes.txt"] != "?" {
		t.Fatalf("tool changed = %v, want %v", got, want)
	}
	if ss.Ahead != 0 || len(ss.Changed) != 0 || ss.Dirty() {
		t.Fatalf("service should be clean: %+v", ss)
	}

	var buf bytes.Buffer
	must(t, s.Diff(&buf, false, false))
	for _, want := range []string{"══ tool", "+package main", "+changed", "+new", "══ service", "no changes"} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("diff missing %q:\n%s", want, buf.String())
		}
	}

	// Dirty and unpushed: refuse.
	if err := s.Remove(Options{NoFetch: true}, false); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Fatalf("expected refusal for uncommitted work, got %v", err)
	}
	sh(t, tool, "git", "add", ".")
	sh(t, tool, "git", "commit", "-qm", "more")
	if err := s.Remove(Options{NoFetch: true}, false); err == nil || !strings.Contains(err.Error(), "not pushed") {
		t.Fatalf("expected refusal for unpushed commits, got %v", err)
	}

	// Pushed: removes worktrees, deletes branches, removes folder.
	sh(t, tool, "git", "push", "-q", "-u", "origin", "invoice-export")
	must(t, s.Remove(Options{NoFetch: true}, false))
	if _, err := os.Stat(s.Dir); !os.IsNotExist(err) {
		t.Fatalf("strand dir still exists: %v", err)
	}
	for _, r := range []string{"tool", "service"} {
		if out := sh(t, filepath.Join(cfg.Root, r), "git", "branch", "--list", "invoice-export"); out != "" {
			t.Fatalf("%s: branch not deleted", r)
		}
	}
}

func TestForceKeepsUnpushedBranch(t *testing.T) {
	cfg := setup(t, "tool")
	s, err := Create(cfg, "spike", []string{"tool"}, Options{})
	must(t, err)
	wt := filepath.Join(s.Dir, "tool")
	write(t, filepath.Join(wt, "x.txt"), "x\n")
	sh(t, wt, "git", "add", ".")
	sh(t, wt, "git", "commit", "-qm", "x")

	must(t, s.Remove(Options{NoFetch: true}, true))
	if out := sh(t, filepath.Join(cfg.Root, "tool"), "git", "branch", "--list", "spike"); out == "" {
		t.Fatal("unpushed branch was deleted")
	}
}

func TestIncludesAndAdd(t *testing.T) {
	cfg := setup(t, "tool", "service")
	write(t, filepath.Join(cfg.Root, "tool", ".env"), "SECRET=1\n")
	write(t, filepath.Join(cfg.Root, "tool", ".strandinclude"), "# local config\n.env\n")

	s, err := Create(cfg, "feat", []string{"tool"}, Options{})
	must(t, err)
	if b, err := os.ReadFile(filepath.Join(s.Dir, "tool", ".env")); err != nil || string(b) != "SECRET=1\n" {
		t.Fatalf(".env not copied: %v", err)
	}

	// Add from inside a worktree subfolder, found by walking up.
	sub := filepath.Join(s.Dir, "tool", "pkg")
	must(t, os.MkdirAll(sub, 0o755))
	prev, err := os.Getwd()
	must(t, err)
	must(t, os.Chdir(sub))
	t.Cleanup(func() { _ = os.Chdir(prev) })
	found, err := Find(cfg, "")
	must(t, err)
	must(t, found.Add(cfg, []string{"service"}, Options{}))

	again, err := Find(cfg, "feat")
	must(t, err)
	if len(again.Meta.Repos) != 2 || again.Meta.Repos[1].Name != "service" {
		t.Fatalf("repos = %+v", again.Meta.Repos)
	}
	if err := again.Add(cfg, []string{"service"}, Options{}); err == nil {
		t.Fatal("adding a repo twice should fail")
	}
}

func TestCreateValidation(t *testing.T) {
	cfg := setup(t, "tool")
	if _, err := Create(cfg, "bad/name", []string{"tool"}, Options{}); err == nil {
		t.Fatal("expected invalid name error")
	}
	if _, err := Create(cfg, "ok", []string{"nope"}, Options{}); err == nil {
		t.Fatal("expected unknown repo error")
	}
	if _, err := os.Stat(filepath.Join(cfg.Home, "ok")); !os.IsNotExist(err) {
		t.Fatal("failed create left a folder behind")
	}
}
