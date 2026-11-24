# Command and mode contract

Git View provides one-shot commands and live terminal sessions. The full-screen controls below apply to the 1.1 development build.

## Status and changes

`git-view [--repo <directory>] [status|changes]` performs one read and exits. No command means `status`. `--repo` also works after the command; `--repo=<directory>` is accepted. Help (`--help`, `-h`, or `help`) and `--version` require neither Git nor a repository. Extra operands, repeated commands, unknown flags, and missing/empty repository values fail with exit 2.

Status prints repository root, branch (with unborn/detached distinction), upstream, local ahead/behind counts or `unavailable`, clean/dirty state, and staged/unstaged/untracked/conflict totals. A partially staged path contributes to both staged and unstaged totals; unmerged paths contribute only to conflicts. Changes prints index/worktree codes (`.` unchanged, `?` untracked, other letters from Git porcelain v2) and root-relative quoted paths; renames show `"source" -> "destination"`. Submodule records include Git's four-character state (`S<c><m><u>`). Ignored entries are omitted. A clean list prints `No changes.` and succeeds.

Repository metadata and paths use Go graphic string quoting: Unicode graphic characters remain readable, while control/format characters, invalid UTF-8 bytes, quotes, and backslashes are escaped. Output is plain on terminals and redirected streams. One-shot output uses no pager, ANSI styling or JSON. Each background Git invocation has a 10-second deadline and a 16-MiB cap for each of stdout/stderr. Status and changes fail with exit 1 on overflow or timeout. Interrupt cancellation exits 130. Dirty/conflicted repositories still exit 0.

Discovery resolves worktree root, Git directory, and common directory through Git. Bare/non-repositories and missing Git fail with exit 2; subsequent Git failures exit 1. Reads suppress optional locks and configured fsmonitor helpers. No fetch, staging, config changes, or index refresh writes are requested.

The MVP compatibility floor is Git 2.43.0. Status asks Git for detailed local ahead/behind counts even when `status.aheadBehind` is disabled. A branch named `(detached)` is displayed as a named branch. Git transports are disabled for reads. In a partial clone, inspection that requires a missing object fails with exit 1 and leaves stdout empty.

## Common options

`--repo <path>` selects a working tree and defaults to discovery from the current directory. Help and version work outside a repository. Diagnostics go to stderr and command results go to stdout. One-shot commands write plain text. See the [output decision](adr/0002-mvp-output-contract.md) for JSON schema versioning and path byte preservation.

## CLI mode

CLI is the default, performs one action, and exits. No arguments is equivalent to `status`.

| Command                                   | Result                                                                           |
| ----------------------------------------- | -------------------------------------------------------------------------------- |
| `git-view status`                         | Repository/branch summary and change counts.                                     |
| `git-view changes`                        | Paths with separate staged and unstaged status, including conflicts.             |
| `git-view files [-- <path>]`              | Directory listing with Git state; default is repository root.                    |
| `git-view edit -- <path>`                 | Launch configured editor for an existing worktree file.                          |
| `git-view log [--limit <n>] [--skip <n>]` | Paginated reachable commits from HEAD.                                           |
| `git-view history -- <path>`              | Paginated single-file history, following renames where Git supports it.          |
| `git-view show <commit>`                  | Commit metadata and diff.                                                        |
| `git-view diff [--staged] [-- <path>]`    | Working-tree versus index, or index versus HEAD.                                 |
| `git-view conflicts`                      | Unmerged paths and available stages.                                             |
| `git-view resolve --tool -- <path>`       | Explicitly launch configured Git mergetool.                                      |
| `git-view resolve --editor -- <path>`     | Open a conflicted worktree file without implicit staging.                        |
| `git-view stage -- <path>...`             | Preview and explicitly stage selected paths, using `--remove` for missing files. |
| `git-view unstage -- <path>...`           | Explicitly remove selected changes from the index, preserving worktree content.  |

Stage and unstage require confirmation when a terminal is available; `--yes` explicitly authorizes the displayed targets in scripted use. Non-terminal execution without `--yes` fails rather than waiting for input. Unstage must work on unborn branches without relying on an existing HEAD. Tool launches run only on explicit requests. Edit and resolve require foreground terminal ownership; a missing tool fails with actionable configuration guidance.

Diff displays Git patches with escaped control characters. Binary files use Git’s summary. Patches over 256 KiB produce a size notice. History defaults to 20 commits per page and accepts `--limit` from 1 to 100 and a nonnegative `--skip`. File listings cover one directory at a time, up to 10,000 entries. Use root-relative paths and `--` before file operands. For an untracked path the command displays its state.

## Watch mode

```sh
git-view watch --views status,changes
git-view --repo /path/to/repo watch --views status,commits,conflicts
```

`--views` accepts a comma-separated, deduplicated list from `status`, `changes`, `files`, `commits`, and `conflicts`; default is `status,changes`. Reject unknown or empty values before starting. `files` watches the root directory listing; filtered/path-specific live views can be added in later specifications.

Reconcile selected views every two seconds. Display the latest successful refresh and a stale/error indication when Git is busy or unavailable. Preserve the last valid snapshot instead of pretending stale data is current. Ctrl+C exits and restores terminal state. Watch does not accept mutation actions. Redirected output produces a clear terminal-required error in the initial release rather than emitting redraw control sequences.

Watch opens the selected panels in the full-screen interface. Tab changes focus, `?` opens the focused panel’s menu, `p` pauses or resumes, `r` refreshes and `q` exits. In the dashboard, `w` opens Watch and Esc returns to the previous panel, directory and commit page. Use the command dialog to choose different Watch views.

## Interactive mode

```sh
git-view interactive
git-view dashboard --repo /path/to/repo
```

The dashboard combines Status, Changes, Files, Commits and Conflicts. Wide windows show two columns. Narrow windows stack panels or show the focused panel when height is limited. The header displays live, loading, refreshing, paused or stale state. Each successful refresh retains the selected path or commit when it still exists. A failed panel keeps its previous rows and displays a diagnostic.

| Control            | Action                                                                                                                                      |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `1`–`6`            | Open Dashboard, Status, Changes, Files, Commits or Conflicts.                                                                               |
| Tab / Shift+Tab    | Focus the next or previous panel.                                                                                                           |
| `f`                | Expand the focused dashboard panel or return to the dashboard.                                                                              |
| ↑ / ↓, PgUp / PgDn | Select a row or move a page at a time.                                                                                                      |
| `?` / F1           | Open the focused panel’s shortcut menu. Choose with arrows and Enter, press the action key, or click a menu entry.                          |
| Enter              | Open the selected directory, commit, conflict stages or diff where available.                                                               |
| `:`                | Enter a Git View command. Type `help` for the command reference. Use double-quoted Go strings for paths containing spaces or escaped bytes. |
| Esc                | Dismiss a dialog or return from interactive Watch.                                                                                          |
| `p`, `r`, `q`      | Pause or resume updates, refresh now, or quit.                                                                                              |

The footer shows actions available for the focused row. For a changed file, these can include `s` to stage, `u` to unstage, `x` to stage a deletion, or `e` to edit. Index changes show the exact paths for explicit confirmation with Y. In Files, Enter opens a directory, Backspace goes up, and `h` opens file history. In Commits, `]` and `[` move between pages. In Conflicts, `m` launches the configured mergetool. Editors and mergetools receive the foreground terminal. Closing the tool restores the session and displays the resulting index state.

Click a tab, row, footer shortcut or menu entry to select it. A focus marker, selection marker and text labels remain visible with `NO_COLOR=1`. Live sessions require terminal input and output.

### Scrolling sessions

`git-view interactive --line` and `git-view watch --line --views status,changes` use the 1.0 line presentation. At the interactive prompt, enter a command and press Return. Type `help` to list commands, `watch` to enter live mode, `pause` or `resume` to control it, `back` to restore the initiating view, or `quit` to leave.

## Editor configuration

Set `GIT_VIEW_EDITOR` to a JSON array of executable and arguments, for example `["code","--wait"]`. The selected absolute file path is appended as one argument. Alternatively set `VISUAL` or `EDITOR` to a single executable name or path. A configured Git editor executable is the final fallback. Use the JSON array for multi-argument commands.

## Exit codes

| Code | Meaning                                                                                                 |
| ---- | ------------------------------------------------------------------------------------------------------- |
| 0    | Requested action completed, including empty results and clean status.                                   |
| 1    | Git, filesystem, editor, or other runtime operation failed.                                             |
| 2    | Invalid arguments/configuration, missing prerequisite, unsupported terminal, or no usable working tree. |
| 130  | User cancellation, normalized consistently across supported platforms.                                  |

A dirty repository or unresolved conflict listing is data, not an execution failure. Do not expose Git's raw exit code as the application's public contract; include useful Git diagnostics without leaking environment secrets.
