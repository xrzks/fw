# fw - file watcher

CLI tool that watches directories or files for changes and executes commands.
Built with Go, powered by [fsnotify](https://github.com/fsnotify/fsnotify) and
[urfave/cli](https://github.com/urfave/cli).

## Installation

```bash
go install github.com/xrzks/fw@latest
```

## Usage

```bash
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

## Options

| Flag                 | Alias | Description                                       |
| -------------------- | ----- | ------------------------------------------------- |
| `--command <cmd>`    | `-c`  | Command to run on change (repeatable)             |
| `--extension <ext>`  | `-e`  | Only watch files with this extension (repeatable) |
| `--ignore <pattern>` | `-i`  | Glob pattern to ignore (repeatable)               |
| `--config <path>`    | `-C`  | Path to config file                               |
| `--no-gitignore`     |       | Disable automatic `.gitignore` loading            |
| `--fail-fast`        | `-f`  | Stop subsequent commands on first failure         |
| `--restart`          | `-r`  | Run on start, restart running commands on change  |
| `--show-output`      | `-o`  | Show command output, not only on failure          |
| `--debug`            | `-D`  | Enable debug logging                              |

## Command output

Command output is hidden by default. When a command fails, its captured stdout
and stderr are printed to stderr. Pass `--show-output` to stream output as
commands run. Only the last ~1 MiB of hidden output is kept per command, so
long-running processes in restart mode don't use more and more memory.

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

## License

[MIT](LICENSE)
