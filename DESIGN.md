# Reviewing a feature across repositories

Changing an export button and its API route takes two branches. The question at review time is whether those two edits agree. Strand groups the work for review while leaving commits, permissions, and pull requests in each repository.

## Why worktrees?

A [worktree](internal/strand/create.go) gives each project a separate working directory and index while sharing Git objects with its source checkout. The feature folder groups the worktrees under one name. Adding a third repository later uses the same layout.

## Where does the diff start?

Each repository has its own history. [Status](internal/strand/status.go) finds the merge base between the feature branch and its base in that repository. If the base moved ahead yesterday, those unrelated commits stay out of the review. [Diff](internal/strand/diff.go) includes work in progress and new files so a reviewer can catch a missing counterpart before anything is committed.

## What should a reviewer check?

For the export example, compare the URL in the web app with the route in the API. Run each project’s tests and consider deployment order. A combined diff cannot make two independent releases atomic.

A worktree organizes files. It does **not** restrict a coding agent’s permissions. Inspect the repository’s setup script and include list before creating a worktree. Use only trusted repositories, keep secrets out of copied files, and set permissions in the tool running the agent. Review the diff and CI results before merging.

## What happens at cleanup?

[Cleanup](internal/strand/remove.go) checks the repositories before removing worktrees. Untracked files, edits, or unpushed work can block removal. Ignore rules still apply, so keep your own copy of any valuable ignored files. The [lifecycle tests](internal/strand/strand_test.go) use temporary repositories to exercise creation, review, and cleanup.

Run `go test ./...` and `go vet ./...` from the repository root.
