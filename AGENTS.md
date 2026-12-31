# fw

- `just check` must pass before every commit.
- Commands live in `internal/cli`, one file per subcommand; other logic goes in
  its own package under `internal/`.
- Return errors; only `main` prints them. Usage errors point to `--help`.
- Config and state paths come from `internal/config` (XDG).
- Update the README with every flag or command change.
- Anything that starts processes must give them their own process group
  (`internal/watcher/proc_unix.go`), so a restart kills the whole tree.
- Flags override `fw.toml`; commands from both are merged in order.
- The `fw.toml` here is the watch config for developing fw itself.
