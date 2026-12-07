# rv

A terminal code viewer for local review in git repositories: a file tree, a viewer with highlighting, branch switching and a "files from the last N commits" filter. Works in WSL2 and Windows Terminal. Requirements: [docs/SPEC.md](docs/SPEC.md); stage 1 status: [docs/plan-stage1.md](docs/plan-stage1.md).

## Build and install

You need Go (the toolchain from `go.mod` is downloaded automatically) and git 2.23+.

```sh
CGO_ENABLED=0 go build -o bin/rv ./cmd/rv
install -m 755 bin/rv ~/.local/bin/rv     # ~/.local/bin must be in PATH
```

## Running

```sh
rv                       # the current folder
rv ~/work/api ~/work/web # several projects in one tree
rv api                   # an alias from [projects] in the config
rv main.go               # open a file
rv ~/work/api feature/x  # a project, switching to a branch right away
```

## Keys

| Keys | Action |
|---|---|
| W/A/S/D or arrows | move through the tree, expand and collapse folders |
| Enter | open a file |
| Tab | focus: tree or file |
| Alt+B | branches: type to search, Enter switches |
| Alt+C / Alt+N | filter by the last N commits / set N |
| Ctrl+E | open in the editor at the cursor line |
| Ctrl+G | go to line |
| Alt+0 | hide the tree |
| F1 | all keys |
| Ctrl+Q | quit |

rv does not change files: with modified files the branch is not switched; rv lists them and touches nothing.

## Settings

`~/.config/rv/config.toml`. A sample with all default values:

```sh
mkdir -p ~/.config/rv && rv --print-config > ~/.config/rv/config.toml
```

The default editor is `code -g {file}:{line}` (VS Code with the WSL extension). Keys are rebound in `[keys.<context>]`.
