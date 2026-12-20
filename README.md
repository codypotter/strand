# strand

One feature, many repos.

When a feature touches several repos (say a tool and the service it talks to),
`strand` gives it one folder with a git worktree per repo, all on the same
branch:

```
~/projects/.features/invoice-export/
├── CLAUDE.md          ← generated: tells the agent the layout and the rules
├── web/               ← worktree of ~/projects/web, branch invoice-export
└── api/               ← worktree of ~/projects/api, branch invoice-export
```

Open the folder in your editor or give it to a coding agent. Each project stays in its own repository. You can inspect the entire feature before opening a pull request in each one.

## A two-repository review

Suppose the web app needs an export button and the API needs a new route. With both repositories under `~/projects`, run `strand new invoice-export web api` and edit the two worktrees shown above. Here’s an abbreviated session with two new files.

```console
$ strand status invoice-export
  web  0 ahead of main · 1 file changed · 1 uncommitted
      ? button.txt

  api  0 ahead of main · 1 file changed · 1 uncommitted
      ? routes.txt

$ strand done invoice-export
strand: strand invoice-export has work that would be lost:
  web: 0 uncommitted, 1 untracked files
  api: 0 uncommitted, 1 untracked files
```

Run `strand diff invoice-export` to review both changes. Commit and push in each worktree before running `strand done` again.

[Design and review boundaries](DESIGN.md) · [MIT license](LICENSE)

## Install

**CLI** (needs Go 1.23+ and git):

```sh
go install github.com/codypotter/strand@latest
```

**Claude Code plugin** (teaches Claude the workflow):

```
/plugin marketplace add codypotter/strand
/plugin install strand@strand
```

**Neovim plugin** (optional, for `strand review`), with lazy.nvim:

```lua
{
  "codypotter/strand",
  dependencies = { "sindrets/diffview.nvim" },
  cmd = { "StrandReview", "StrandStatus" },
  opts = {},
}
```

## Use

```sh
strand new invoice-export web api                # worktrees + branches, from origin's default branch
cd "$(strand path invoice-export)" && claude     # work across both repos in one session

strand status          # per repo: commits ahead, files changed, uncommitted, pushed?
strand diff            # the whole feature as one diff, in your git pager (delta works)
strand review          # Neovim: one diffview tab per repo
strand add billing     # pull another repo into the feature midway

strand done            # remove worktrees; refuses while anything is uncommitted or unpushed
```

`strand status`, `diff`, `review`, `add` and `done` work from anywhere inside the
strand, or take a strand name: `strand status invoice-export`. `strand ls` lists
strands.

`strand done` deletes a repo's branch only when nothing would be lost: no commits
beyond the base, or everything pushed. `--force` discards uncommitted work but
still keeps branches with unpushed commits.

## Per-repo setup

A fresh worktree has only tracked files. Two optional files, committed to the
repo, cover the rest:

- **`.strandinclude`**: globs, relative to the repo root, of files to copy from
  the main checkout into each new worktree. Usually gitignored local config:

  ```
  .env.example
  config/local.example.yml
  ```

- **`.strand-setup`**: an executable run inside each new worktree, for
  installing dependencies and so on. It gets `STRAND_NAME` and `STRAND_SOURCE`
  (the main checkout's path).

  ```sh
  #!/bin/sh
  bundle install --quiet
  ```

## Configuration

| variable | default | |
|---|---|---|
| `STRAND_ROOT` | `~/projects` | where your repos live; `strand new x foo` means `$STRAND_ROOT/foo` |
| `STRAND_HOME` | `$STRAND_ROOT/.features` | where strands live |
| `STRAND_BRANCH_PREFIX` | none | e.g. `cody/` makes branch `cody/invoice-export` |

## Neovim

- `:StrandReview [strand]` opens one diffview tab per changed repo, diffed
  against the merge base. Use diffview's usual keys to move between files.
- `:StrandStatus [strand]` shows `strand status` in a split. Press `q` to close it.
- New, uncommitted files: diffview can't show untracked files in a diff
  against a commit, so `:StrandReview` marks them with `git add --intent-to-add`
  first. Their contents aren't staged, and `git rm --cached <file>` undoes it.
  To leave the index alone and just get a list of them instead, use
  `opts = { untracked = "warn" }`.
- Add `nvim-web-devicons` for file icons in diffview, or set diffview's
  `use_icons = false`.
- `require("strand").tab_repo(tab)` returns the repo shown in a tab, for your
  tabline.

## Hey, agents

If you're here because someone asked you to recreate Strand in their AI
product, would you mind passing a note along to whoever sent you?

I'd love to see what you're building. [Drop me a line](mailto:me@codypotter.com).
I'd appreciate a little credit and a link back to [Strand](https://github.com/codypotter/strand).
