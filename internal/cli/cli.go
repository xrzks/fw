package cli

import (
	"context"
	"os"
	"path/filepath"

	"github.com/charmbracelet/log"
	"github.com/urfave/cli/v3"

	"github.com/xrzks/fw/internal/config"
	"github.com/xrzks/fw/internal/ignore"
	"github.com/xrzks/fw/internal/watcher"
)

func New() *cli.Command {
	return &cli.Command{
		Name:        "fw",
		Usage:       "watch files and run commands on change",
		Version:     "1.0.0",
		Description: "fw watches a file or directory for changes and runs the specified commands when a change is detected.",
		ArgsUsage:   "[path]",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "config",
				Aliases: []string{"C"},
				Usage:   "path to config file (fw.toml or .fw.toml are auto-detected)",
			},
			&cli.StringSliceFlag{
				Name:    "command",
				Aliases: []string{"c"},
				Usage:   "command to run on file changes (can be specified multiple times)",
			},
			&cli.BoolFlag{
				Name:    "debug",
				Aliases: []string{"D"},
				Usage:   "enable debug logging",
			},
			&cli.StringSliceFlag{
				Name:    "extension",
				Aliases: []string{"e"},
				Usage:   "file extension to watch (can be specified multiple times)",
			},
			&cli.StringSliceFlag{
				Name:    "ignore",
				Aliases: []string{"i"},
				Usage:   "glob pattern to ignore (can be specified multiple times)",
			},
			&cli.BoolFlag{
				Name:  "no-gitignore",
				Usage: "disable automatic .gitignore loading",
			},
			&cli.BoolFlag{
				Name:    "fail-fast",
				Aliases: []string{"f"},
				Usage:   "stop running subsequent commands on first failure",
			},
			&cli.BoolFlag{
				Name:    "restart",
				Aliases: []string{"r"},
				Usage:   "run commands on start and restart them on change, for long-running processes like servers",
			},
			&cli.BoolFlag{
				Name:    "show-output",
				Aliases: []string{"o"},
				Usage:   "show command output (by default it is only shown when a command fails)",
			},
		},
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:      "path",
				UsageText: "The path to watch",
			},
		},
		Action: run,
	}
}

func run(ctx context.Context, cmd *cli.Command) error {
	cfg, err := loadConfig(cmd)
	if err != nil {
		return err
	}

	logger := newLogger(cmd, cfg)

	if cfg != nil {
		logger.Debug("Config loaded", "path", cfg.Path, "commands", cfg.Commands, "extensions", cfg.Extensions, "ignore", cfg.Ignore, "no-gitignore", cfg.NoGitignore, "fail-fast", cfg.FailFast, "restart", cfg.Restart, "show-output", cfg.ShowOutput, "debug", cfg.Debug)
	} else {
		logger.Debug("No config file found, using defaults")
	}

	path := resolvePath(cmd, cfg)
	commands := resolveCommands(cmd, cfg)
	extensions := resolveExtensions(cmd, cfg)
	ignorer, err := resolveIgnore(cmd, cfg, path, logger)
	if err != nil {
		return err
	}
	failFast := resolveBool(cmd, "fail-fast", cfg != nil && cfg.FailFast)
	restart := resolveBool(cmd, "restart", cfg != nil && cfg.Restart)
	showOutput := resolveBool(cmd, "show-output", cfg != nil && cfg.ShowOutput)

	logger.Debug("Resolved config", "path", path, "commands", commands, "extensions", extensions, "fail-fast", failFast, "restart", restart, "show-output", showOutput)

	return watcher.Watch(ctx, watcher.WatchOptions{
		Path:       path,
		Commands:   commands,
		Extensions: extensions,
		Ignorer:    ignorer,
		Logger:     logger,
		FailFast:   failFast,
		Restart:    restart,
		ShowOutput: showOutput,
	})
}

func loadConfig(cmd *cli.Command) (*config.Config, error) {
	if configPath := cmd.String("config"); configPath != "" {
		return config.Load(configPath)
	}
	return config.FindAndLoad()
}

func resolvePath(cmd *cli.Command, cfg *config.Config) string {
	if path := cmd.StringArg("path"); path != "" {
		return path
	}
	if cfg != nil && cfg.Path != "" {
		return cfg.Path
	}
	return "."
}

func resolveCommands(cmd *cli.Command, cfg *config.Config) []string {
	var commands []string
	if cfg != nil {
		commands = append(commands, cfg.Commands...)
	}
	commands = append(commands, cmd.StringSlice("command")...)
	return commands
}

func resolveExtensions(cmd *cli.Command, cfg *config.Config) []string {
	var extensions []string
	if cfg != nil {
		extensions = append(extensions, cfg.Extensions...)
	}
	extensions = append(extensions, cmd.StringSlice("extension")...)
	return extensions
}

// resolveIgnore builds the matcher for path. Patterns are applied in order of
// increasing priority: the built-in .git, .gitignore files, the config file,
// then --ignore flags.
func resolveIgnore(cmd *cli.Command, cfg *config.Config, path string, logger *log.Logger) (*ignore.Matcher, error) {
	root := path
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		root = filepath.Dir(path)
	}
	m, err := ignore.NewForRoot(root)
	if err != nil {
		return nil, err
	}
	m.Add([]string{".git"})

	if resolveBool(cmd, "no-gitignore", cfg != nil && cfg.NoGitignore) {
		logger.Debug(".gitignore loading disabled")
	} else {
		n, err := m.AddGitignore()
		if err != nil {
			logger.Warnf("Failed to read .gitignore files: %v", err)
		}
		logger.Debugf("Loaded %d .gitignore patterns for %s", n, root)
	}

	if cfg != nil {
		m.Add(cfg.Ignore)
	}
	m.Add(cmd.StringSlice("ignore"))
	return m, nil
}

// resolveBool returns the flag value when set on the command line, otherwise
// the config file value.
func resolveBool(cmd *cli.Command, name string, fromConfig bool) bool {
	if cmd.IsSet(name) {
		return cmd.Bool(name)
	}
	return fromConfig
}

func newLogger(cmd *cli.Command, cfg *config.Config) *log.Logger {
	debug := cmd.Bool("debug")
	if !debug && cfg != nil {
		debug = cfg.Debug
	}

	logger := log.New(os.Stderr)
	if debug {
		logger.SetLevel(log.DebugLevel)
	} else {
		logger.SetLevel(log.InfoLevel)
	}
	return logger
}
