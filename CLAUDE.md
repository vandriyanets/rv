# rv: working rules

- Requirements: docs/SPEC.md. Implement only the current stage; tasks and proposed commit messages list requirement IDs.
- Current stage plan: docs/plan-stage1.md. Take tasks in order.
- Git is not used (spec section 12, DEV-01…06): do not run git or gh, for writing or for reading
  (status, diff, log), and do not create worktrees. Only the user commits.
- End of a task: changed files, requirement IDs, check results, a proposed commit message.
  The next task starts after the user confirms.
- Revert your own change by editing the file back, not through git. If history or a diff is needed,
  ask the user to run `! git …` and send the output.
- Before finishing a task: gofmt -l . (empty), go vet ./..., go test ./..., all green.
- Go: /usr/local/go/bin/go (1.21) downloads the toolchain from go.mod by itself (GOTOOLCHAIN=auto).
  If `go` is not in PATH: export PATH=$PATH:/usr/local/go/bin.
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
