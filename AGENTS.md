# fw

Watches files and runs commands on change, on urfave/cli v3 and fsnotify.

- `just check` (golangci-lint, rumdl, `go test -race`) must pass before every
  commit.
- `main.go` only runs `internal/cli`. Commands live in `internal/cli`, one file
  per subcommand; logic beyond flag handling goes in its own package under
  `internal/`.
- Return errors instead of printing them: `main` prints one `error:` line. Usage
  errors end with a pointer to `--help`.
- Config and state paths come from `internal/config` (XDG); never hardcode
  `~/.config`.
- Command tests go through the `run` helper in `internal/cli/root_test.go`.
- Update the README's Usage, Options and Commands with every flag or command
  change.

## Gotchas

- Commands run in their own process group (`internal/watcher/proc_unix.go`), so
  a restart kills the whole tree, e.g. the binary `go run` started. Keep that
  for anything that starts processes.
- Flags override `fw.toml`; commands from both are merged in order.
- The `fw.toml` in this repo is the watch config for developing fw itself.
