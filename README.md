# fw

`fw` watches a file or directory and runs commands when something changes, using
[fsnotify](https://github.com/fsnotify/fsnotify).

## Install

```sh
go install github.com/xrzks/fw@latest
```

Requires Go 1.27 or newer.

## Usage

```text
fw [options] [path]
```

`path` defaults to `path` from the config file, then the current directory. On
every change, each `--command` runs in order.

## Options

| Flag                 | Alias | Description                                        |
| -------------------- | ----- | -------------------------------------------------- |
| `--command <cmd>`    | `-c`  | command to run on change (repeatable)              |
| `--extension <ext>`  | `-e`  | only watch files with this extension (repeatable)  |
| `--ignore <pattern>` | `-i`  | glob pattern to ignore (repeatable)                |
| `--config <path>`    | `-C`  | path to config file (default: fw.toml or .fw.toml) |
| `--no-gitignore`     |       | disable automatic .gitignore loading               |
| `--fail-fast`        | `-f`  | stop subsequent commands on first failure          |
| `--restart`          | `-r`  | run on start, restart running commands on change   |
| `--show-output`      | `-o`  | show command output, not only on failure           |
| `--debug`            | `-D`  | enable debug logging                               |
| `--help`             | `-h`  | show help                                          |
| `--version`          | `-v`  | print the version                                  |

## Examples

```sh
# watch current directory and run a command on every change
fw -c "go test ./..."

# watch a specific path
fw ./src -c "npm run build"

# run multiple commands in sequence
fw -c "go build ./..." -c "go test ./..."

# only watch .go files
fw -e .go -c "go test ./..."

# ignore a directory
fw -i vendor -c "go build ./..."

# stop on first command failure
fw -f -c "go build ./..." -c "go test ./..."

# show command output even when commands succeed
fw -o -c "go test -v ./..."

# run a long-lived process and restart it on every change
fw -r -e .go -c "go run ./cmd/server"
```

## Command output

Command output is hidden by default. When a command fails, its captured stdout
and stderr are printed to stderr. Pass `--show-output` to stream output as
commands run, stdout to stdout and stderr to stderr. fw's own status and
progress lines (`[1/2] running: …`) always go to stderr. Only the last ~1 MiB of
hidden output is kept per command, so long-running processes in restart mode
don't use more and more memory.

## Restart mode

By default, commands run to completion and changes made while they run trigger
another run afterwards. With `--restart`, commands also run once on startup, and
every change stops the running commands (SIGTERM to the whole process group,
SIGKILL after 5s) before starting them again. Use it for servers and other
processes that don't exit on their own.

## Ignoring files

Ignore rules use `.gitignore` syntax, including `**`, `!` negation and
trailing-slash directory patterns. They are applied in this order, with later
rules taking precedence:

1. `.git` (always ignored)
2. `.git/info/exclude` and every `.gitignore` in the enclosing repository that
   applies to the watched path, including nested ones (skip with
   `--no-gitignore`)
3. `ignore` from the config file
4. `--ignore` flags

Patterns from the config file and flags are relative to the watched path.

## Config file

`fw` auto-detects `fw.toml` or `.fw.toml` in the current directory. CLI flags
take precedence over config file values. Commands from both sources are merged
and run in order.

```toml
path = "."
commands = ["go test ./..."]
extensions = [".go"]
ignore = ["vendor"]
fail-fast = false
restart = false
show-output = false
no-gitignore = false
debug = false
```

## Development

```sh
just check    # golangci-lint (with gofmt and go vet), go test -race
just build    # bin/fw, stamped with git describe
```

`fw --version` reports the version Go records at install time. To stamp a
version into a local build, use `go build -ldflags "-X main.version=v1.0.0" .`.

The root `main.go` is a thin entry point that cancels on `SIGINT`/`SIGTERM`.
`internal/cli` defines the command and merges flags with the config file,
`internal/config` loads `fw.toml`, `internal/ignore` implements `.gitignore`
matching, and `internal/watcher` owns the fsnotify loop, debouncing, and process
management.

## License

MIT. See [LICENSE](LICENSE).
