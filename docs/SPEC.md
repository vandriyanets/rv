# rv spec v1.3: a terminal tool for code viewing and local review

| | |
|---|---|
| Version | 1.3 |
| Date | 2026-12-07 |
| Target environment | WSL2 (Ubuntu) in Windows Terminal, VS Code on Windows with the WSL extension |
| Development | Claude Code CLI inside WSL; git and commits are done by the user only (section 12) |
| Stack | Go, Bubble Tea v2, Lip Gloss v2, chroma v2, TOML, system git |

The document is meant for staged implementation. Every requirement has an ID (for example, `FILT-03`). Tasks, tests and commits refer to these IDs.

---

## 0. Changes since v1.2

| Section | Change |
|---|---|
| 2. Target environment | New section: WSL2, Windows Terminal, VS Code through the WSL extension, `/mnt/*` limits. |
| 5.6 FILT | New feature: the "only files from the last N commits" filter. |
| 10. Stages | Stage 1 = viewer + branch switching + last N commits filter. The git command allowlist moves to stage 1. |
| 9. Keys | The layout no longer uses keys that Windows Terminal intercepts. Back/Forward are Alt+, and Alt+. instead of Alt+←/→. Fetch is Shift+F5. Tree movement is W/A/S/D (arrows work too). |
| 5.11 SEC | New security requirements: control characters from files and git never reach the terminal; external commands run without a shell. |
| 7. NFR | Measurements are taken in WSL2 on ext4; thresholds are not guaranteed for `/mnt/*`. macOS is removed from acceptance. |
| 8. Config | New settings: `recent_commits`, `color`, `glyphs`. |
| 11. Stack | Libraries are fixed, with the rule "a new dependency only with agreement". |
| 12. Claude Code | New section: agent work rules, check commands, a `CLAUDE.md` template. Claude does not run git; only the user commits (DEV-01…06). |
| All sections | Requirements got IDs. The document, the UI and the code are in English. |

---

## 1. Purpose and scope

rv is a read-only tool for reading code and local code review in one or more Git repositories. It opens faster than the user can change their mind (first frame in 50 ms or less), needs no learning and is driven by hotkeys.

**Out of scope:**

- Editing code: changes are made in an external editor (VS Code).
- Full Git workflows: commits, merge, rebase, stash, worktree, conflict resolution. rv runs only the commands from section 6.
- Hosting APIs: PR metadata, comments, approvals.
- Review helpers: "viewed" marks, notes, copying links, hiding generated files (see open questions).
- Plugins.
- Native Windows (outside WSL) and macOS for the acceptance of stages 1–6.

---

## 2. Target environment

| ID | Requirement |
|---|---|
| ENV-01 | The main platform is WSL2 with Ubuntu (LTS) in Windows Terminal. The code uses nothing Windows-specific; rv works the same on plain Linux. |
| ENV-02 | Repositories live in the Linux file system (`~/…`). Microsoft recommends keeping files in the WSL file system when working from the Linux command line. Projects in `/mnt/*` are supported, but the section 7 thresholds are not guaranteed for them. |
| ENV-03 | If a project is in `/mnt/*`, rv shows once per session in the bottom bar: "Project is on a Windows drive: git and file reads will be slow. Better clone it into ~/". |
| ENV-04 | The default editor is `code -g {file}:{line}`. In WSL the `code` command opens VS Code on Windows through the WSL extension. If `code` is not found, rv shows a hint: install VS Code and the WSL extension on Windows and check that Windows paths are in the WSL PATH (`appendWindowsPath`). |
| ENV-05 | Color: in WSL under Windows Terminal `COLORTERM` is not set, but `WT_SESSION` is. If `COLORTERM=truecolor`/`24bit` or `WT_SESSION` is set, rv uses 24-bit color, otherwise 256 colors. The `color` setting overrides the choice. |
| ENV-06 | UI symbols are only box drawing (U+2500–257F) and `▸ ▾ ● … ↪ ↑ ↓ ← →`. No emoji and no Nerd Font icons. `glyphs = "ascii"` replaces them with ASCII. |
| ENV-07 | Line endings: CRLF is shown without `\r`. If more than half of the tracked files of a project in `/mnt/*` show as modified, rv adds a hint about `core.autocrlf` and `core.filemode` to the refusal window. This usually means the repository is used by both Windows git and WSL git. |
| ENV-08 | File changes are detected by polling (`mtime` and size once per second), not inotify: polling also works on `/mnt/*`. |

---

## 3. Terms

| Term | Meaning in rv |
|---|---|
| Project | A folder passed to rv. It can be a repository root, a subfolder of one, or a plain folder outside git. |
| Dirty tree | There are modified or staged tracked files: `git status --porcelain --untracked-files=no` is not empty. Untracked files do not make the tree dirty. |
| Main branch | `origin/HEAD`; overridden by `base_branch` in the project settings. |
| merge-base | The last common commit of HEAD and the main branch. |
| Comparison base | The commit that the diff in Changes mode is computed from (stage 3). |
| Detached HEAD | The working tree is on a commit, not on a branch. |
| PR ref | `refs/pull/<N>/head` (GitHub), `refs/merge-requests/<N>/head` (GitLab), `refs/pull-requests/<N>/from` (Bitbucket Server / Data Center). |
| Last N commits filter | A mode in which the tree and file search show only files from the last N commits of HEAD (section 5.6). |
| First frame | The moment the UI with the left panel and the bottom bar is fully drawn. |
| Key context | A set of bindings: `global`, `tree`, `viewer`, `changes`, `repos`, `modal`. |

---

## 4. User scenarios

In all scenarios rv changes the working tree only when the tree is clean; when it is dirty, rv refuses and shows which files are in the way.

### Scenario 1. Project overview and branch switching (stage 1)

1. The user runs `rv` in a project folder, `rv <alias>` or `rv <file>`.
2. The file tree opens on the left; on the right, a hint or the chosen file.
3. The user moves through the tree, opens files and reads code with highlighting and line numbers.
4. Alt+B opens the branch list sorted by last commit date. The user finds a branch by search and switches. With a dirty tree rv refuses and lists the files.
5. Ctrl+E opens the current file in VS Code at the cursor line; rv stays open.

### Scenario 2. What changed recently (stage 1)

1. The user presses Alt+C. The tree shows only files from the last N commits of the current branch, with all folders expanded.
2. Alt+N sets another N.
3. After a branch switch the list is recomputed for the new branch.
4. Pressing Alt+C again returns the full tree with the previously expanded folders.

### Scenario 3. Search and navigation (stage 2)

The user searches for a file by name (Ctrl+P) or for text across the project (Ctrl+F), jumps to a result and goes back through history (Alt+, / Alt+.). With the last N commits filter on, file search looks only among those files.

### Scenario 4. Local review of a branch (stage 3)

1. rv fetches in the background if more than `fetch_interval_min` has passed since the last fetch.
2. The user switches to a branch.
3. Changes mode shows the files changed in the last commit. To see the whole branch, the user picks a base commit in the log; the merge-base is highlighted.
4. A file opens in full with change markers; F7/Shift+F7 jump between hunks, Ctrl+D shows a unified diff.

### Scenario 5. Review from a PR/MR link (stage 4)

```mermaid
flowchart TD
    A["rv https://…/pull/123"] --> B{"Is there a URL rule?"}
    B -- no --> E1["Error: hosting not supported<br/>for example, Bitbucket Cloud"]
    B -- yes --> C{"Folder found<br/>by remote URL?"}
    C -- no --> E2["Error: add the folder to roots or an alias"]
    C -- "yes (several: choose)" --> D{"Is the tree clean?"}
    D -- no --> E3["Refusal: list of files,<br/>nothing changes in the folder"]
    D -- yes --> F["fetch the PR ref and the main branch"]
    F -- error --> E4["Fetch error: hint<br/>about ssh-agent / credential helper"]
    F --> G["git switch --detach FETCH_HEAD"]
    G --> H["Changes, base is the merge-base"]
```

After exit the folder stays in detached HEAD; rv prints the command to return to the original branch.

### Scenario 6. Several projects (stage 5)

The user opens several repositories. Repos mode shows the branch, dirtiness, ahead/behind and the state of background operations. Fetch, pull (fast-forward only) and checkout of a shared branch run on the marked projects, and a log is shown at the end.

---

## 5. Functional requirements

"Default" values are overridden in the config (section 8). The "Stage" column gives the stage in which the requirement must be met.

### 5.1. Startup (RUN)

| ID | Stage | Requirement |
|---|---|---|
| RUN-01 | 1 | `rv` opens the current folder. |
| RUN-02 | 1 | `rv <path>...` opens one or more folders; duplicates collapse. |
| RUN-03 | 1 | `rv <file>` opens the project of the file (its repository root or the file folder) and the file itself. |
| RUN-04 | 1 | `rv <alias>` opens the project from `[projects.<alias>]`. An existing path with the same name takes priority. |
| RUN-05 | 1 | `rv <project> <branch>`: if the second argument is not an existing path, rv switches to the branch after startup by the rules BR-03…BR-05. |
| RUN-06 | 1 | Flags: `--config <path>`, `--print-config`, `--startup-trace`, `--version`, `-h/--help`. An unknown flag is an error with a hint. |
| RUN-07 | 1 | If stdin or stdout is not a terminal, rv prints a clear error and exits with code 1. The `--help`, `--version` and `--print-config` flags draw no UI and work without a terminal. |
| RUN-08 | 1 | A project in a repository subfolder: the tree shows only that subfolder, and git commands run in it. Paths from `git log` are taken with `--relative`. |
| RUN-09 | 1 | `--startup-trace` draws the first frame, prints to stderr the time from process start to the first frame, and exits. |
| RUN-10 | 4 | `rv <PR/MR link>` is scenario 5. |

### 5.2. Screen (UI)

| ID | Stage | Requirement |
|---|---|---|
| UI-01 | 1 | Top bar: project, branch or `detached @ <sha>` (in warning style), number of modified files, the "last N commits" filter badge; on the right, the file path and `line/total`. |
| UI-02 | 1 | Left panel (about 30% of the width, 22 to 48 columns), a separator, the viewer. A key hides the panel; focus switches between the panel and the file. |
| UI-03 | 1 | Bottom bar: the main actions of the current context with keys from the current layout. Messages (the result of an action, an error) are shown in it for 5 seconds. |
| UI-04 | 1 | Errors that need attention (a refused switch, config problems) are shown in a window over the screen. |
| UI-05 | 1 | Themes `dark` and `light`. |
| UI-06 | 1 | Minimum size 80×24. In a smaller window rv shows "Window too small" and does not crash. Resizing is handled at once. |
| UI-07 | 3 | Switching left panel modes: Tree, Changes, Repos (Repos is stage 5). |

### 5.3. File tree (TREE)

| ID | Stage | Requirement |
|---|---|---|
| TREE-01 | 1 | In a git project the file list is `git ls-files -z --cached --others --exclude-standard`, so `.gitignore` is respected. Outside git, the folder is walked without the folders from `ignore`, at most 200,000 files; above that, a warning. |
| TREE-02 | 1 | Folders first, then files; case-insensitive sorting. |
| TREE-03 | 1 | Navigation: up/down (W/S), page, top/bottom, expand (D), collapse or go to the parent (A), open a file or expand a folder. Arrows duplicate W/A/S/D. |
| TREE-04 | 1 | One project: the root is not shown. Several: each has its own root with name and branch. |
| TREE-05 | 1 | For the first frame only the top level of the folder is read, already with the `ignore` rules from the config (so `node_modules` does not flash). The full list arrives asynchronously; a rebuild keeps expanded folders and the cursor position. |
| TREE-06 | 1 | The open file is highlighted. A file opened outside the tree (from an argument or search) is revealed in the tree. |
| TREE-07 | 1 | After a branch switch or a HEAD change the tree is rebuilt, keeping expanded folders. |

### 5.4. File viewer (VIEW)

| ID | Stage | Requirement |
|---|---|---|
| VIEW-01 | 1 | Highlighting with chroma: the language by file name, then by content (shebang). Colors come from the rv theme. |
| VIEW-02 | 1 | Line numbers, a line cursor, the cursor line highlighted when focus is on the file. |
| VIEW-03 | 1 | Long lines always wrap. The number is printed on the first screen row. The cursor moves by file lines. A line longer than the screen can be scrolled through: "down" scrolls it first, then moves to the next line. |
| VIEW-04 | 1 | Tabs are `tab_width` wide (4 by default). Wide characters (CJK) take two columns. |
| VIEW-05 | 1 | A binary file (a zero byte in the first 8 KB) shows a placeholder with the size. Larger than `highlight_max_kb` (1024): no highlighting, with a note. Larger than `open_max_mb` (50): not opened, a placeholder. |
| VIEW-06 | 1 | CRLF without `\r`, the BOM is not shown, invalid UTF-8 shows as `�`. |
| VIEW-07 | 1 | Navigation: line, page, start and end of the file, go to a line by number. |
| VIEW-08 | 1 | The file is reloaded when it changes on disk (ENV-08); the cursor stays in place. If the file is deleted or absent in the new branch, the placeholder "File is not on disk" is shown. |
| VIEW-09 | 1 | Opening in an editor uses the `editor` template with the substitutions `{file}` (absolute path), `{line}`, `{col}`. If the template has no `{file}`, the path is added as the last argument. The editor starts asynchronously, without a shell and without a terminal, and rv stays open. So stage 1 supports GUI editors (VS Code and similar); terminal editors come later. A start error shows a message with a hint (ENV-04). |
| VIEW-10 | 1 | With no file open, the viewer shows a hint with keys from the current layout. |
| VIEW-11 | 3 | "Full file with markers" mode: added / modified / deleted in the left margin; deleted lines are expanded with a key. |
| VIEW-12 | 3 | Unified diff mode with `diff_context` lines of context (3 by default); switching keeps the cursor on the same file line. |
| VIEW-13 | 3 | Jumps between changed hunks and changed files. |

### 5.5. Branches (BR)

| ID | Stage | Requirement |
|---|---|---|
| BR-01 | 1 | Branch window: local and remote branches by last commit date (newest first), the current one marked, fuzzy search, each with the age and subject of its last commit. |
| BR-02 | 1 | A remote branch that has a local branch with the same name is not shown. |
| BR-03 | 1 | Before a switch the tree is checked for changes again, not by a cached status. |
| BR-04 | 1 | A dirty tree gives a refusal window: what was not done, the first 20 files and "… and K more", the phrase "rv changed nothing". For `/mnt/*`, the hint from ENV-07. |
| BR-05 | 1 | A local branch: `git switch <branch>`. A remote one without a local branch: `git switch --track <remote>/<branch>`. A refusal by git itself (for example, an untracked file would be overwritten) is shown with its message. |
| BR-06 | 1 | After a switch: the file list, dirtiness and the filter are recomputed, the open file is reloaded, and the bottom bar shows "Switched to branch X". |
| BR-07 | 1 | Once per second rv compares the size and modification time of `.git/HEAD`, `.git/logs/HEAD` and the index; git does not run for this. If HEAD or `logs/HEAD` changed (for example, `git switch` or a new commit in another terminal), the state is refreshed as in BR-06, including the last N commits filter. If only the index changed, the modified files and the file list are recomputed. The same happens when focus returns to the terminal window. |
| BR-08 | 1 | Stage 1 does not fetch: remote branches are shown as of the last fetch, and the branch window says so. |
| BR-09 | 4 | On exit, if rv put the folder into detached HEAD, it prints `<project>: PR #N, return with: git switch <original branch>`. |

### 5.6. The "files from the last N commits" filter (FILT)

| ID | Stage | Requirement |
|---|---|---|
| FILT-01 | 1 | A key turns the filter on and off. When it is on, the tree of a git project shows only files from the last N commits of HEAD, with all folders expanded. |
| FILT-02 | 1 | Commits: `git log -n <N> --no-merges` in git log order; files: `--name-only --no-renames --relative`. Only files that exist in the working tree now are taken: deleted ones are skipped, renamed ones keep the new path. If the project is a repository subfolder, only commits that touched that subfolder count (`-- .`). |
| FILT-03 | 1 | The default N is `recent_commits` (10). A separate key opens a window to enter N (an integer from 1 to 10000); the entered N turns the filter on and lasts until the end of the session. |
| FILT-04 | 1 | While the filter is on, the top bar shows the "last N commits" badge. If there are no files, the panel shows "No files in last N commits"; in an empty repository, "No commits yet". |
| FILT-05 | 1 | The filter is computed for each project separately. Projects outside git are shown in full. If there are no git projects, the filter does not turn on, and rv says why. |
| FILT-06 | 1 | The filter is recomputed after a branch switch, a HEAD change outside rv and a refresh (F5). |
| FILT-07 | 1 | Turning it off returns the full tree with the previously expanded folders; expansion of the filtered tree is not remembered. The cursor stays on the same file if it is in the tree. |
| FILT-08 | 1 | The open file is not closed when the filter turns on, even if it is not in the list. |
| FILT-09 | 2 | File search by name with the filter on looks only among the filter files; the search window title says so. |
| FILT-10 | 3 | The filter does not apply in Changes mode (it has its own base choice). |

### 5.7. Search and navigation (SRCH)

| ID | Stage | Requirement |
|---|---|---|
| SRCH-01 | 2 | Fuzzy file search by name across all projects: bonuses for path segment starts and the file name, matched characters highlighted, at most 500 results in the list. |
| SRCH-02 | 2 | Content search: ripgrep if it is in PATH, otherwise a built-in Go search with the same ignore rules. Results stream in (file, line, snippet). Smart case, regex by a key, at most `max_results` from `[search]` (5000). |
| SRCH-03 | 2 | Search for the word under the cursor, whole word. |
| SRCH-04 | 2 | Back / Forward history: an entry on a file change, a jump to a search result and a jump of more than one screen; depth `history_size` (100). |
| SRCH-05 | 6 | File symbols and go to definition through universal-ctags if it is installed; without it the feature is hidden. |

### 5.8. Working with Git (GIT)

| ID | Stage | Requirement |
|---|---|---|
| GIT-01 | 1 | All git calls go through one package with an allowlist (section 6). |
| GIT-02 | 1 | The environment of every call: `GIT_TERMINAL_PROMPT=0`, `GIT_OPTIONAL_LOCKS=0`, `LC_ALL=C`, `GIT_PAGER=cat`, `-c core.quotepath=off`, `-c color.ui=false`; `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE` and similar are removed from the environment. git runs without a controlling terminal (a new session, stdin from `/dev/null`), so it cannot ask for a password. `GIT_SSH_COMMAND` is not set: it would override the user's `core.sshCommand` (in WSL often `ssh.exe`). |
| GIT-03 | 1 | All calls are asynchronous; the UI does not wait for git. The read timeout is 30 s. Changing commands (`switch`) are not interrupted by a timeout: an interrupted switch would leave the tree half switched. Quitting during such a command waits for it to finish. |
| GIT-04 | 1 | The branch for the first frame is read from `.git/HEAD` without running git. The `.git` file (`gitdir: …`) of worktrees and submodules is supported. |
| GIT-05 | 3 | Fetch on opening a project if more than `fetch_interval_min` (10) has passed since the last one; the time comes from `.git/FETCH_HEAD`; manual fetch by a key. |
| GIT-06 | 3 | Changes mode: the bases "last commit" and "commit from the log", with the merge-base highlighted in the log. |
| GIT-07 | 4 | Opening a PR: fetch the PR ref and the main branch, then `git switch --detach FETCH_HEAD`; the base is the merge-base. |
| GIT-08 | 4 | A link is matched to a folder by the normalized remote URL, with an index in `~/.cache/rv/repos.json`. Bitbucket Cloud is not supported. |
| GIT-09 | 5 | Group operations (at most `parallel_jobs` at a time): fetch; pull fast-forward only; checkout of a shared branch (no local branch but one on the server: create it with tracking; none anywhere: skip). A log with one line per repository. |

### 5.9. Hotkeys (KEY)

| ID | Stage | Requirement |
|---|---|---|
| KEY-01 | 1 | Contexts `global`, `tree`, `viewer`, `modal` (from stage 3 `changes`, from stage 5 `repos`). A context binding overrides the global one. In windows only `modal` bindings and quit work; printable characters go to the input field. |
| KEY-02 | 1 | The default layout is section 9. It has no keys that the terminal cannot tell apart or that Windows Terminal intercepts. |
| KEY-03 | 1 | User bindings from `[keys.<context>]` extend the default layout; `"none"` removes a binding. |
| KEY-04 | 1 | Validation on load: an unknown context or action, an unreadable key, two entries for one key, an unreliable key (KEY-06), a key taken by Windows Terminal (KEY-07). An invalid binding is skipped; the others work. |
| KEY-05 | 1 | The help window (F1 or `?`) is built from the current bindings; it also shows the config path. |
| KEY-06 | 1 | Unreliable: Ctrl+I (= Tab), Ctrl+M (= Enter), Ctrl+H (= Backspace), Ctrl+[ (= Esc), Ctrl+J, Ctrl+Shift+letter (= Ctrl+letter), Ctrl+digit and Ctrl+symbol, Ctrl+B and Ctrl+A (tmux and screen prefixes), Ctrl+Z. |
| KEY-07 | 1 | Taken by Windows Terminal by default: Alt+arrows, Alt+Shift+arrows, Alt+Shift+D / − / +, Ctrl+Alt+←, Ctrl+Tab, Ctrl+Shift+Tab, Ctrl+Alt+1…8, Ctrl+Shift+1…9, Ctrl+Shift+T / D / W / F / A / M / C / V / Space / , / ↑ / ↓ / PgUp / PgDn / Home / End, Ctrl+V, Ctrl+Insert, Shift+Insert, Ctrl++ / − / 0, Ctrl+, and Ctrl+Alt+,, Alt+Space, Alt+Enter, F11, Alt+F4. The warning says the key can be freed in the Windows Terminal settings. |
| KEY-08 | 1 | Alt+key and a single Esc are told apart reliably. |
| KEY-09 | 1 | A letter without a modifier also works in upper case: with Caps Lock on, W/A/S/D work the same in the tree. |

### 5.10. Configuration (CFG)

| ID | Stage | Requirement |
|---|---|---|
| CFG-01 | 1 | Path: `--config`, otherwise `$XDG_CONFIG_HOME/rv/config.toml`, otherwise `~/.config/rv/config.toml`. |
| CFG-02 | 1 | No file: default values without warnings. The file does not parse as TOML: all default values and a warning. An invalid value: the default for that setting and a warning. |
| CFG-03 | 1 | An unknown key gives a warning. Keys of later stages (section 8) are accepted silently. |
| CFG-04 | 1 | Warnings are shown at startup in a window as one list. |
| CFG-05 | 1 | `--print-config` prints the sample from section 8; the `projects`, `url_rules` and `keys` examples in it are commented out, so the output reads without warnings: `rv --print-config > ~/.config/rv/config.toml`. |

### 5.11. Security (SEC)

| ID | Stage | Requirement |
|---|---|---|
| SEC-01 | 1 | Control characters (C0, ESC included but tab excluded; DEL; C1), text direction characters (U+202A–202E, U+2066–2069) and invalid UTF-8 from file contents, file names, branch names, commit subjects and git messages are replaced with `�` before drawing. A file with escape sequences cannot control the terminal, and direction characters cannot make code look different from how it runs. |
| SEC-02 | 1 | External commands (git, the editor, rg, ctags) run through `exec` with an argument list, without `sh -c`. The editor template is split into arguments before `{file}` is substituted, so spaces and quotes in the path are safe. |
| SEC-03 | 1 | rv never deletes or overwrites uncommitted changes (section 6). |

---

## 6. Git safety model

rv runs only the commands from the table, and runs commands that change the working tree only when the tree is clean.

| Command | Used for | Changes the working tree | Condition | Stage |
|---|---|---|---|---|
| `status`, `rev-parse`, `log`, `ls-files`, `for-each-ref`, `show`, `diff`, `merge-base`, `remote get-url`, `rev-list`, `version` | Reading state, checking the git version | No | — | 1 (`diff`, `merge-base`: 3) |
| `switch <branch>`, `switch --track <remote branch>` | Branches, group checkout | Yes | Clean tree | 1 |
| `fetch` | Background, manual, PR, group | No | — | 3 |
| `switch --detach FETCH_HEAD` | PR | Yes | Clean tree | 4 |
| `pull --ff-only` | Group pull | Yes | Clean tree, has upstream, not detached | 5 |

- All other commands are forbidden, including `reset`, `clean`, `stash`, `restore`, `checkout -- <path>`, `rebase`, `merge`, `commit`, `push`, `branch -D`, `worktree`, and the flags `--force`, `-f`, `--discard-changes`, `--merge`, `-m`, `--orphan`, `-c`/`-C`/`--create`/`--force-create` of `switch`, `--hard`, `--exec`, `--upload-pack`, `--output`, `--ignore-other-worktrees`.
- A branch or ref name in the arguments cannot start with `-`: git would read such a name as a flag.
- The git package rejects a command outside the list before running it; a test covers this.
- Cleanliness is checked right before the command.
- The minimum git version is 2.23 (the `switch` command).

---

## 7. Non-functional requirements

Measurements: WSL2, a project in the Linux file system (ext4), up to 50,000 files, warm cache, median of 20 runs. Thresholds are not guaranteed for projects in `/mnt/*` (ENV-02).

| ID | Requirement | Threshold | How it is checked |
|---|---|---|---|
| NFR-01 | First frame | ≤ 50 ms | `--startup-trace` in a pseudo-terminal: `script -qc "rv --startup-trace" /dev/null` |
| NFR-02 | Input response | ≤ 33 ms to the next frame, also during background git operations | Model test with a simulated slow git |
| NFR-03 | Opening a file up to 1 MB | ≤ 100 ms until the text is shown; highlighting may come later | Benchmark |
| NFR-04 | Turning on the last N commits filter (N ≤ 100) | ≤ 300 ms | Integration test on a generated repository |
| NFR-05 | Branch list (up to 1000 branches) | ≤ 300 ms | Integration test |
| NFR-06 | Changes list for a PR with 500 files | ≤ 1 s after fetch | Stages 3–4 |
| NFR-07 | First content search results | ≤ 300 ms with ripgrep | Stage 2 |
| NFR-08 | Memory | ≤ 200 MB RSS with a 1 MB file open | Integration test |
| NFR-09 | Local changes are safe | 0 changed user files after any operation | A test on a dirty repository for each section 6 command |
| NFR-10 | Delivery | One static binary for linux/amd64 (and linux/arm64), no cgo | CI build |
| NFR-11 | Dependencies | Only git 2.23+ is required. ripgrep, universal-ctags, VS Code are optional | Tests without the optional tools in PATH |
| NFR-12 | Terminal | Windows Terminal with a WSL profile, at least 80×24; tmux inside WSL is also checked | Manual check by the stage checklist |

---

## 8. Configuration

```toml
# ~/.config/rv/config.toml: default values

editor = "code -g {file}:{line}"   # {file}, {line}, {col}
theme = "dark"                     # dark | light
color = "auto"                     # auto | truecolor | 256
glyphs = "unicode"                 # unicode | ascii
tab_width = 4
recent_commits = 10                # N for the "files from the last N commits" filter
ignore = [".git", "node_modules", "vendor", "dist", "build", "target"]  # for folders outside git
roots = ["~/src"]                  # stage 4: where to look for repositories of PR links
scan_depth = 3                     # stage 4

# Top-level keys go before the first [table]: after it they end up inside the table.

[viewer]
highlight_max_kb = 1024            # larger files: no highlighting
open_max_mb = 50                   # larger files: not opened
diff_context = 3                   # stage 3

[git]                              # stages 3–5
fetch_interval_min = 10
parallel_jobs = 8

[search]                           # stage 2
max_results = 5000
history_size = 100

# Short project names: rv api
[projects.api]
path = "~/src/backend/api"
base_branch = "develop"            # stage 3; instead of origin/HEAD

[[url_rules]]                      # stage 4
name = "corp-gitlab"
pattern = '^https://gitlab\.corp\.example/(?P<repo>.+?)/-/merge_requests/(?P<number>\d+)'
remote = "gitlab.corp.example/{repo}"
pr_ref = "refs/merge-requests/{number}/head"

[keys.global]                      # section 9; "none" removes a binding
"ctrl+q" = "quit"
```

---

## 9. Default key layout

An IDE-style layout without the keys from KEY-06 and KEY-07. The tree is navigated with W/A/S/D, and arrows duplicate them. Every key can be rebound in the config.

### global

| Action | Action ID | Keys | Stage |
|---|---|---|---|
| Quit | `quit` | Ctrl+Q, Ctrl+C | 1 |
| Help | `help` | F1, ? | 1 |
| Show/hide the panel | `toggle_sidebar` | Alt+0 | 1 |
| Focus: panel / file | `switch_focus` | Tab | 1 |
| Switch branch | `pick_branch` | Alt+B | 1 |
| Last N commits filter on/off | `recent_toggle` | Alt+C | 1 |
| Set N | `recent_set` | Alt+N | 1 |
| Refresh (tree, git state, file) | `refresh` | F5 | 1 |
| Open in editor | `open_in_editor` | Ctrl+E | 1 |
| Tree mode | `mode_tree` | Alt+1 | 3 |
| Changes mode | `mode_changes` | Alt+2 | 3 |
| Repos mode | `mode_repos` | Alt+3 | 5 |
| Find file | `find_file` | Ctrl+P | 2 |
| Search file contents | `search_text` | Ctrl+F | 2 |
| Search word under cursor | `search_word_under_cursor` | Shift+F12 | 2 |
| Back / Forward | `history_back` / `history_forward` | Alt+, / Alt+. | 2 |
| Fetch | `fetch` | Shift+F5 | 3 |

### tree

| Action | ID | Keys |
|---|---|---|
| Up / down | `up` / `down` | W / S, ↑ / ↓ |
| Page | `page_up` / `page_down` | PgUp / PgDn |
| Top / bottom | `top` / `bottom` | Home / End |
| Expand | `expand` | D, → |
| Collapse / to parent | `collapse` | A, ← |
| Open file / expand folder | `open` | Enter, Space |

### viewer

| Action | ID | Keys | Stage |
|---|---|---|---|
| Line / page | `up` `down` `page_up` `page_down` | ↑ ↓ PgUp PgDn | 1 |
| Start / end of file | `top` / `bottom` | Home / End, Ctrl+Home / Ctrl+End | 1 |
| Go to line | `goto_line` | Ctrl+G | 1 |
| Next / previous hunk | `next_hunk` / `prev_hunk` | F7 / Shift+F7 | 3 |
| Next / previous changed file | `next_changed_file` / `prev_changed_file` | F8 / Shift+F8 | 3 |
| Full file / diff | `toggle_diff` | Ctrl+D | 3 |
| Show deleted lines | `toggle_deleted_lines` | Space | 3 |

### changes (stage 3)

| Action | ID | Keys |
|---|---|---|
| Base: commit from the log | `pick_base_from_log` | Ctrl+L |
| Base: last commit | `base_last_commit` | Ctrl+K |

### repos (stage 5)

| Action | ID | Keys |
|---|---|---|
| Mark | `toggle_mark` | Space |
| Mark all | `mark_all` | Alt+A |
| Fetch / Pull / Checkout | `group_fetch` / `group_pull` / `group_checkout` | Ctrl+R / Ctrl+U / Ctrl+O |

### modal

| Action | ID | Keys |
|---|---|---|
| Move in the list | `up` `down` `page_up` `page_down` | ↑ ↓ PgUp PgDn |
| Select / close | `accept` / `cancel` | Enter / Esc |
| Input field (cannot be rebound) | — | Backspace, Ctrl+U clears, Ctrl+W deletes a word |

---

## 10. Stages and acceptance criteria

A stage is closed when all requirements with its number are met and the "Done when" items pass. The multi-project model and the git package with the allowlist are laid down in stage 1, so later stages need no rework.

### Stage 1. Viewer, branches, last N commits filter

**Requirements:** ENV-01…08, RUN-01…09, UI-01…06, TREE-01…07, VIEW-01…10, BR-01…08, FILT-01…08, GIT-01…04, KEY-01…09, CFG-01…05, SEC-01…03, NFR-01…05, NFR-08…12.

**Done when:**

- [x] `go build ./...`, `go vet ./...`, `go test ./...` pass; `gofmt -l` is empty.
- [x] `script -qc "rv --startup-trace" /dev/null` on a project with up to 50,000 files in `~/` shows ≤ 50 ms (median of 20 runs).
- [x] Test: on a dirty tree a branch switch is refused, the modified file content does not change, the window lists the file.
- [x] Test: an untracked file does not block a switch.
- [x] Test: a remote branch without a local one is switched to with a tracking branch created.
- [x] Test: the filter with N=2 shows exactly the files of the last two non-merge commits, without deleted files; in a subfolder, paths are relative to the subfolder.
- [x] Test: turning the filter off restores the expansion of the full tree.
- [x] Test: the git package rejects `reset`, `stash`, `checkout --` and the `--force` flag before running them.
- [x] Test: a file with `\x1b[2J` and `\x1b]0;…\x07` is drawn without ESC in the output.
- [x] Test: a broken config and a config with an unknown action give warnings, and rv starts.
- [x] Golden frame tests: empty viewer, open file with wrapping, filtered tree, branch window, refusal window, help.
- [x] Test: in the tree w/a/s/d, W/A/S/D (Caps Lock) and arrows do the same.
- [ ] Manual check in Windows Terminal (WSL): W/A/S/D in the tree, Alt+B, Alt+C, Alt+N, Alt+0 work; Ctrl+E opens VS Code at the right line; colors are 24-bit; `git switch` in a neighboring tab is picked up within a second; a project in `/mnt/c` gives the ENV-03 warning.

### Stage 2. Search and navigation

**Requirements:** SRCH-01…04, FILT-09, NFR-07.
**Done when:** file search respects the filter; content search works without ripgrep; history returns to the same file and line; golden tests of the search windows.

### Stage 3. Code review loop

**Requirements:** UI-07, VIEW-11…13, GIT-05, GIT-06, FILT-10, KEY-01 (`changes`).
**Done when:** a key passphrase prompt does not break the screen and gives a hint; the "last commit" and "commit from the log" bases give the right lists on a test repository; switching "full file / diff" keeps the line.

### Stage 4. Links and mapping

**Requirements:** RUN-10, BR-09, GIT-07, GIT-08, NFR-06.
**Done when:** links from GitHub, GitLab with nested groups and Bitbucket Server open; Bitbucket Cloud gives a clear error; the return command is printed after exit.

### Stage 5. Several repositories

**Requirements:** UI-07 (Repos), GIT-09, KEY-01 (`repos`).
**Done when:** on a set of 20 repositories (dirty, diverged, without upstream) each gets the right status in the log, and input does not lag.

### Stage 6. Symbols

**Requirements:** SRCH-05.
**Done when:** with ctags there is a symbol list and go to definition; without ctags the feature is hidden and everything else works.

---

## 11. Stack and architecture

### Libraries

| Purpose | Library |
|---|---|
| TUI | Bubble Tea v2 (`charm.land/bubbletea/v2`) |
| Styles | Lip Gloss v2 (`charm.land/lipgloss/v2`) |
| Components (input field and the like) | Bubbles v2 (`charm.land/bubbles/v2`) if needed; stage 1 did not need it (its own single-line field) |
| Highlighting | chroma v2 (`github.com/alecthomas/chroma/v2`) |
| TOML | `github.com/BurntSushi/toml` (unknown keys are found through `MetaData.Undecoded()`) |
| Character width | `github.com/charmbracelet/x/ansi` (comes with Bubble Tea): wcwidth width, as the terminal sees it |
| Color profile | `github.com/charmbracelet/colorprofile` (comes with Bubble Tea): the type for `tea.WithColorProfile`, truecolor/256 choice (ENV-05) |
| Fuzzy search | own implementation (`internal/fuzzy`) |
| UI tests | golden frames: direct comparison of `View()` (without escape sequences) with a file in `testdata/`; update with `go test ./internal/app -update` |

A new dependency is added only with the project owner's agreement.

### Repository layout

```text
cmd/rv/            entry point, argument parsing
internal/app/      Bubble Tea model: Update, View, windows
internal/config/   loading and validating the config
internal/keymap/   contexts, layout, binding validation
internal/git/      the only place that calls git, the allowlist
internal/tree/     file tree, filter
internal/viewer/   document, line wrapping, cursor, scrolling
internal/highlight/ chroma wrapper, themes
internal/fuzzy/    fuzzy search
internal/sanitize/ cleaning text before it reaches the screen (SEC-01)
internal/testgit/  test helpers: temporary repositories in t.TempDir
docs/SPEC.md       this document
docs/plan-stage1.md  stage 1 plan and task status
CLAUDE.md          rules for Claude Code
.claude/settings.json  git ban for Claude Code (section 12)
```

### Principles

- All git and file work is done in Bubble Tea commands (asynchronously); `Update` never blocks.
- The model is tested without a terminal: a test feeds messages to `Update` and compares `View` with a golden file.
- Line wrapping and scrolling live in `internal/viewer`, separate from drawing, with unit tests.
- Highlighting is computed in the background when a file loads; it is skipped for files larger than `highlight_max_kb`.
- The UI, documents, code comments and commit messages are in English.

---

## 12. Development in Claude Code

### Environment

- WSL2 Ubuntu, the latest stable Go, git 2.23+, ripgrep (optional).
- The rv repository is `~/va-release-review/rv` (the Linux file system, not `/mnt/c`).
- The Bash tool in Claude Code has no TTY. Checks that need a terminal run through `script -qc "<command>" /dev/null`. The interactive check is manual, by the stage checklist.

### Git is for the user only

Claude Code writes code and runs checks but does not work with git. The user makes the commits and keeps the whole history of the rv repository.

| ID | Rule |
|---|---|
| DEV-01 | Claude does not run `git` or `gh`: not in the rv repository, not in the user's other repositories, not in temp folders. This covers both commands that change a repository (`add`, `commit`, `push`, `pull`, `fetch`, `switch`, `checkout`, `restore`, `reset`, `stash`, `branch`, `tag`, `merge`, `rebase`) and reading (`status`, `diff`, `log`, `show`, `blame`). Claude Code agents do not create worktrees either. |
| DEV-02 | git started by the code under test does not count as Claude working with git: `go test` (repositories in `t.TempDir`, `internal/testgit` helpers) and `bin/rv`. For the startup measurement (NFR-01), rv opens an existing user repository in `~/` read-only. |
| DEV-03 | Claude keeps its own list of its changes instead of taking it from `git status`. Claude reverts its own change by editing the file back, not with `git restore`, `checkout` or `stash`. The user can revert all changes of a session with `/rewind`. |
| DEV-04 | A task ends with a report: changed, new and deleted files; requirement IDs; check results; a proposed commit message with IDs. The user reviews the changes and commits. Claude starts the next task after the user confirms, so changes of different tasks do not mix. |
| DEV-05 | If the work needs git (file history, a diff with an earlier version, the content of another branch), Claude asks the user to run the command and send the output. The easiest way is `!` in the Claude Code input line: `! git diff`, `! git log --oneline -20`. |
| DEV-06 | The rule is written in `CLAUDE.md` and enforced by a deny rule in `.claude/settings.json` (below). The file lives in the repository; the user commits it. |

`.claude/settings.json`:

```json
{
  "includeGitInstructions": false,
  "permissions": {
    "deny": ["Bash(git *)", "Bash(gh *)"]
  }
}
```

The deny rule applies to commands that Claude runs in Bash. It does not affect git started by `go test` and `bin/rv`. `includeGitInstructions: false` removes the built-in commit and PR instructions from the Claude Code system prompt.

### Check commands

```bash
test -z "$(gofmt -l .)" && go vet ./... && go test ./...
go build -o bin/rv ./cmd/rv
script -qc "bin/rv --startup-trace" /dev/null
```

### CLAUDE.md template

```markdown
# rv: working rules

- Requirements: docs/SPEC.md. Implement only the current stage; tasks and proposed commit messages list requirement IDs.
- Git is not used (spec section 12, DEV-01…06): do not run git or gh, for writing or for reading
  (status, diff, log), and do not create worktrees. Only the user commits.
- End of a task: changed files, requirement IDs, check results, a proposed commit message.
  The next task starts after the user confirms.
- Revert your own change by editing the file back, not through git. If history or a diff is needed,
  ask the user to run `! git …` and send the output.
- Before finishing a task: gofmt -l . (empty), go vet ./..., go test ./..., all green.
- rv code calls git only from internal/git; new git commands and flags only from spec section 6.
  Temporary test repositories are built by the internal/testgit helpers; for setup they may use
  init, add, commit, branch, switch, clone, rev-parse, only in t.TempDir, never in the rv repository.
- New dependencies only after agreement.
- External commands: exec with an argument list, no sh -c.
- Everything printed on screen from files and git goes through the sanitizer (SEC-01).
- git tests run on temporary repositories (t.TempDir) with a fixed author and dates
  and GIT_CONFIG_GLOBAL=/dev/null; no network.
- UI tests are golden frames: `View()` compared with `internal/app/testdata/*.golden`; update them
  (`go test ./internal/app -update`) only on purpose, with an explanation in the description.
- Everything is in English: UI text, documents, code comments, identifiers, commit messages.
- Startup check: script -qc "bin/rv --startup-trace" /dev/null.
  Acceptance on 50,000 files: RV_BIN=$PWD/bin/rv go test -run TestStartupLargeProject -v ./cmd/rv.
```

### Work order for a stage

1. Stage plan: a list of tasks with requirement IDs and tests for each.
2. First the packages without UI (git, config, keymap, tree, viewer) with tests, then the model and windows.
3. After each task, a full check run and a report (DEV-04). The user commits, then Claude takes the next task.
4. At the end of the stage, the "Done when" items from section 10 and the manual checklist in Windows Terminal.

---

## 13. Risks and open questions

### Risks

| Risk | Consequence | Mitigation |
|---|---|---|
| Windows Terminal intercepts keys | The key never reaches rv | A layout without KEY-07, a warning on config validation |
| Project in `/mnt/*` | git and file reads are many times slower | ENV-02, ENV-03 |
| The repository is used by both Windows git and WSL git | All files are "modified", branch switching is always refused | The ENV-07 hint |
| 50 ms startup budget | Any external process before the first frame eats the budget | Before the first frame, only file reads (TREE-05, GIT-04) |
| Detached HEAD after exit (stage 4) | A commit made in this state is easy to lose track of | A warning in the top bar and the return command (BR-09) |
| Checkout changes files under an open VS Code | The editor shows the files of another branch | Accepted for simplicity; described in help |
| Bitbucket Cloud | A PR link does not open | A clear error (GIT-08) |
| Changes of several tasks pile up without a commit | Hard to review and revert one task | Claude stops after each task (DEV-04); the user commits |

### Open questions

- [ ] Is macOS needed as an acceptance platform?
- [ ] Last N commits filter: keep `--no-merges` in git log order, or count N commits along the first-parent line only (`--first-parent`, merge commits counted as a whole)?
- [ ] Confirm the NFR thresholds other than 50 ms.
- [ ] Approve the key layout (section 9).
- [ ] Are encodings other than UTF-8 needed (for example, windows-1251)? Invalid UTF-8 is shown as `�` now.
- [ ] Are review helpers needed ("viewed" marks, copying `path:line`, hiding generated files, notes)?
- [ ] Is an "uncommitted changes" base needed for a self-check before committing?
- [ ] Should the session be kept between runs (last file, position, filter)?
- [x] Language of the code, UI and documents: English (decided 2026-12-07).
