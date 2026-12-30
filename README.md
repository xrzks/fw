# fw

`fw` watches a file or directory and runs commands when something changes, using
[fsnotify](https://github.com/fsnotify/fsnotify).

## Install

```sh
go install github.com/xrzks/fw@latest
```

Requires Go 1.27 or newer.

For tab completion, install the completion script:

```sh
# fish
fw completion fish > ~/.config/fish/completions/fw.fish
# bash, in ~/.bashrc
source <(fw completion bash)
# zsh, in ~/.zshrc, after compinit
source <(fw completion zsh)
```

## Usage

```text
fw [options] [path]
fw completion <bash|zsh|fish>
```

`path` defaults to `path` from the config file, then the current directory. On
every change, each `--command` runs in order; output is shown only when one
fails. `.gitignore` rules apply.

## Options

| Flag                 | Alias | Description                                            |
| -------------------- | ----- | ------------------------------------------------------ |
| `--command <cmd>`    | `-c`  | command to run on change (repeatable)                  |
| `--extension <ext>`  | `-e`  | only watch files with this extension (repeatable)      |
| `--ignore <pattern>` | `-i`  | glob pattern to ignore (repeatable)                    |
| `--config <path>`    | `-C`  | path to config file (default: `fw.toml` or `.fw.toml`) |
| `--no-gitignore`     |       | disable automatic `.gitignore` loading                 |
| `--fail-fast`        | `-f`  | stop subsequent commands on first failure              |
| `--restart`          | `-r`  | run on start, restart running commands on change       |
| `--show-output`      | `-o`  | show command output, not only on failure               |
| `--debug`            | `-D`  | enable debug logging                                   |
| `--help`             | `-h`  | show help                                              |
| `--version`          | `-v`  | print the version                                      |

## Examples

```sh
# watch current directory and run a command on every change
fw -c "go test ./..."

# only watch .go files, build then test, stop at the first failure
fw -e .go -f -c "go build ./..." -c "go test ./..."

# run a long-lived process and restart it on every change
fw -r -e .go -c "go run ./cmd/server"
```

## Commands

### `completion`

Prints the completion script for `bash`, `zsh` or `fish` (see Install). To watch
a path named `completion`, write `./completion`.

## Configuration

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

## License

MIT. See [LICENSE](LICENSE).
