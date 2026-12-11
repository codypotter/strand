---
name: strand
description: Work on a feature that spans several git repos using the strand CLI. Use when the user wants to build or change something across more than one repo (e.g. "add X to the tool and the service"), says "start a strand", "new strand", "strand add", or when the working directory (or a parent) contains a .strand.json file.
---

# Strands: one feature, many repos

A strand is a folder of git worktrees, one per repo, all on the same branch,
e.g. `~/projects/.features/invoice-export/{tool,service}`. Claude runs in the
strand folder and sees exactly the repos the feature touches. The user's main
checkouts stay untouched.

Check the CLI is installed with `strand version`. If it's missing, tell the
user to run `go install github.com/codypotter/strand@latest`. Don't
improvise the workflow with raw `git worktree` commands.

## Starting a feature

When the user wants to start cross-repo work and you aren't in a strand yet:

1. Confirm the strand name (short, kebab-case) and the repos. `strand ls`
   lists existing strands. Repo names are folders under `$STRAND_ROOT`
   (default `~/projects`).
2. Run `strand new <name> <repo>...`.
3. Tell the user to start a new Claude session in the folder it prints
   (`cd "$(strand path <name>)" && claude`). Its generated CLAUDE.md gives
   that session the layout. Don't keep working from the current directory.

## Working inside a strand

- Edit only inside the strand's worktrees. Never edit the main checkouts
  listed in the strand's CLAUDE.md, even though they're on disk.
- Each worktree is a separate repo: `cd` into it, or use `git -C <repo>`,
  for every git command. Commit in each repo separately, with messages that
  stand on their own in that repo.
- If the work turns out to need another repo, run `strand add <repo>` from
  the strand folder, then work in the new worktree.
- Use `strand status` to see what changed in every repo since its base. It
  includes commits, uncommitted edits and new files. Use `strand diff` for
  the full patch (add `--stat` for a summary) when you need to check your
  own work across repos.
- Don't push, open pull requests or run `strand done` unless the user asks.
  `strand done` removes the worktrees.

## Handing off for review

When a chunk of work is ready, give the user a short per-repo summary of what
changed and why. Point them to `strand review` (Neovim: one diff tab per repo)
or `strand diff`.
