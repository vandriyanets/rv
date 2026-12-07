# Stage 1 plan: viewer, branches, last N commits filter

Order from spec section 12: packages without UI first, then the model and windows. Normally Claude runs the checks and reports after each task (DEV-04), the user commits, and only then the next task starts.

At the user's request, tasks 2–15 were done in one pass without stops, with one report. Commit messages are proposed per task, so the history can be split the same way.

| # | Task | Requirements | Tests | Status |
|---|---|---|---|---|
| 1 | Scaffold: `go.mod`, `cmd/rv` with flag parsing, `CLAUDE.md`, `.claude/settings.json`, `.gitignore`, the spec in `docs/`, this plan | RUN-06, RUN-07, DEV-06 | Flag parsing: all flags, `--config=x` and `--config x`, unknown flag with a hint, flags after paths, `--`; terminal check | done |
| 2 | Output sanitizer `internal/sanitize` | SEC-01, VIEW-06 | ESC, OSC, C1 and DEL are replaced with `�`; tabs, non-Latin text and CJK are kept; CRLF, BOM, invalid UTF-8 | done |
| 3 | git package: running through exec, environment, timeout, allowlist; `internal/testgit` helpers | GIT-01…03, section 6, SEC-02, SEC-03 | `reset`, `stash`, `checkout --`, `--force` are rejected before running; environment; timeout; git error text | done |
| 4 | Repository state: finding the root, HEAD without git (including the `.git` file), project in a subfolder, dirty tree, file list | GIT-04, RUN-08, TREE-01 (git) | Temporary repositories: plain, worktree, detached, empty, subfolder | done |
| 5 | Branches and switching | BR-01…05, BR-08 | Sorting by date; a remote branch with a local pair is hidden; dirty tree gives a refusal without changes; an untracked file does not block; `--track` | done |
| 6 | Files from the last N commits | FILT-02, FILT-05 | N=2 gives exactly the files of two non-merge commits; deleted ones skipped; a renamed file has the new path; subfolder; empty repository | done |
| 7 | Config and `--print-config` | CFG-01…05, section 8, RUN-04 (aliases) | No file; broken TOML; invalid value; unknown key; keys of later stages silently; `--print-config` output parses without warnings | done |
| 8 | Key layout | KEY-01…04, KEY-06…09, section 9 | Parsing entries; contexts; `"none"`; unreliable keys and keys taken by Windows Terminal; duplicates; W/A/S/D with Caps Lock | done |
| 9 | File tree | TREE-01 (outside git), TREE-02…07, FILT-01, FILT-04, FILT-07, FILT-08 | Sorting; navigation; expansion; rebuild keeping expansion and the cursor; filter on/off; 200,000 limit | done |
| 10 | Document and viewer: loading, wrapping, cursor, scrolling | VIEW-03…07 | Wrapping and scrolling a long line; tabs; CJK; binary file; size thresholds | done |
| 11 | Highlighting, themes, color, UI symbols | VIEW-01, UI-05, ENV-05, ENV-06 | Language by name and shebang; truecolor/256 choice; `glyphs = "ascii"` | done |
| 12 | Bubble Tea model: screen, panels, focus, bars, startup, `--startup-trace` | RUN-01…05, RUN-09, UI-01…04, UI-06, TREE-05, VIEW-02, VIEW-10, KEY-08, NFR-01, NFR-02 | Golden: empty viewer, open file with wrapping; window smaller than 80×24 | done |
| 13 | Windows: branches, refusal, help, go to line, entering N, config warnings | BR-01, BR-04, BR-06, FILT-03, FILT-06, KEY-05, CFG-04, ENV-07, VIEW-07 | Golden: branch window, refusal window, help, filtered tree | done |
| 14 | Change polling, external editor, `/mnt` warning | ENV-02…04, ENV-08, VIEW-08, VIEW-09, BR-07 | File changed and deleted on disk; HEAD changed outside; editor template with spaces in the path | done |
| 15 | Stage acceptance | ENV-01, NFR-03…05, NFR-08…12, section 10 | Benchmarks; startup measurement; manual checklist in Windows Terminal | done, except the manual check in Windows Terminal |

## Questions to settle before a task

All proposals were accepted and written into the spec (the requirements are in the last column).

| Before task | Question | Proposal | Decision |
|---|---|---|---|
| 2 | Should text direction controls (U+202A–202E, U+2066–2069) be shown? With them code can read differently from how it runs. | Replace them with a visible mark, like other control characters. | accepted, SEC-01 |
| 3 | `GIT_SSH_COMMAND` overrides the user's `core.sshCommand` (in WSL often `ssh.exe`). Stage 1 has no network, but the environment is set from the start. | Do not set `GIT_SSH_COMMAND`; run git without a controlling terminal (`setsid`, stdin from `/dev/null`). | accepted, GIT-02 |
| 3 | Timeout and quitting during `git switch`: an interrupted switch leaves the tree half switched. | Timeout only for reads; changing commands are not interrupted, and rv waits for them on quit. | accepted, GIT-03 |
| 6 | In a subfolder `git log -n N --relative` counts commits of the whole repository. | Count only the commits that touched the subfolder (`-- .`). | accepted, FILT-02 |
| 9, 12 | The first frame reads the folder directly: ignored folders (`node_modules`) flash until the git list arrives. | Apply `ignore` from the config to the first frame. | accepted, TREE-05 |
| 14 | BR-07 watches only `.git/HEAD`, and a new commit on the current branch does not change it: the last N commits filter goes stale. | Also watch `.git/logs/HEAD` and compare `rev-parse HEAD`. | accepted in a simpler form: the size and time of `HEAD`, `logs/HEAD` and the index are compared without running git; BR-07 |
| 14 | VIEW-09: asynchronous start suits only GUI editors. | Stage 1 supports GUI editors only (VS Code); terminal editors later. | accepted, VIEW-09 |

## Other implementation decisions

| What | Where in the spec |
|---|---|
| `--help`, `--version`, `--print-config` work without a terminal | RUN-07 |
| `--print-config` sample: `projects`, `url_rules`, `keys` are commented out, so the output reads without warnings | CFG-05 |
| `git version` added to the allowlist (checking version ≥ 2.23); the list of forbidden flags extended; a branch name cannot start with `-` | section 6 |
| The search setting is `max_results` in `[search]`, as in the config sample | SRCH-02 |
| Opening a file keeps focus in the tree, so you can move on through files; Tab moves focus to the file | UI-02 |
| When focus returns to the terminal window, modified files are recomputed (after edits in the editor) | BR-07 |
| Action titles do not use `↔`: the character is not in the ENV-06 list | ENV-06, section 9 |
| Golden tests compare `View()` directly, without teatest; Bubbles was not needed | section 11 |
| The project is in English: UI text, documents, code comments, commit messages; the spec moved from `docs/TZ.md` to `docs/SPEC.md` | sections 11, 12, 13 |

## Manual check (task 15), done by the user

In Windows Terminal with the WSL profile, window at least 80×24:

- [ ] `rv` in your project: W/A/S/D and arrows move through the tree, also with Caps Lock on.
- [ ] Alt+B opens the branch window; typing searches; Enter switches (on a clean tree).
- [ ] Alt+C toggles the last N commits filter; Alt+N sets N; Alt+0 hides and shows the tree.
- [ ] Ctrl+E opens VS Code at the cursor line.
- [ ] Colors are 24-bit (smooth shades, no banding).
- [ ] `git switch` in a neighboring tab is picked up within a second, and the bottom bar shows "Switched to branch".
- [ ] A project in `/mnt/c/…` gives the ENV-03 warning.
- [ ] The same inside tmux (NFR-12): if colors or Alt keys do not work, `~/.tmux.conf` needs `set -g default-terminal "tmux-256color"` and `set -as terminal-features ",*:RGB"`.
