// Package cli defines the fw command-line interface and resolves its flags
// and config file into watcher options.
package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/xrzks/fw/internal/config"
	"github.com/xrzks/fw/internal/ignore"
	"github.com/xrzks/fw/internal/logger"
	"github.com/xrzks/fw/internal/watcher"
)

// New builds the fw command. version is reported by --version.
func New(version string) *cli.Command {
	return &cli.Command{
		Name:      "fw",
		Usage:     "watch files and run commands on change",
		Version:   version,
		ArgsUsage: "[path]",
		Flags: []cli.Flag{
			&cli.StringSliceFlag{
				Name:    "command",
				Aliases: []string{"c"},
				Usage:   "command to run on change (repeatable)",
			},
			&cli.StringSliceFlag{
				Name:    "extension",
				Aliases: []string{"e"},
				Usage:   "only watch files with this extension (repeatable)",
			},
			&cli.StringSliceFlag{
				Name:    "ignore",
				Aliases: []string{"i"},
				Usage:   "glob pattern to ignore (repeatable)",
			},
			&cli.StringFlag{
				Name:    "config",
				Aliases: []string{"C"},
				Usage:   "path to config file (default: fw.toml or .fw.toml)",
			},
			&cli.BoolFlag{
				Name:  "no-gitignore",
				Usage: "disable automatic .gitignore loading",
			},
			&cli.BoolFlag{
				Name:    "fail-fast",
				Aliases: []string{"f"},
				Usage:   "stop subsequent commands on first failure",
			},
			&cli.BoolFlag{
				Name:    "restart",
				Aliases: []string{"r"},
				Usage:   "run on start, restart running commands on change",
			},
			&cli.BoolFlag{
				Name:    "show-output",
				Aliases: []string{"o"},
				Usage:   "show command output, not only on failure",
			},
			&cli.BoolFlag{
				Name:    "debug",
				Aliases: []string{"D"},
				Usage:   "enable debug logging",
			},
		},
		Arguments: []cli.Argument{
			&cli.StringArg{
				Name:      "path",
				UsageText: "The path to watch",
			},
		},
		// Adds the `completion` command; see completion.go.
		EnableShellCompletion:           true,
		ConfigureShellCompletionCommand: configureCompletionCommand,
		ShellComplete:                   completeRoot,
		// Having a command makes urfave add a help command, which exits the
		// process (status 3) for an unknown topic; --help covers it.
		HideHelpCommand: true,
		// Return usage errors instead of printing them with the full help; main
		// prints the returned error, so this keeps it to a single line.
		OnUsageError: func(_ context.Context, _ *cli.Command, err error, _ bool) error {
			return fmt.Errorf("%w (see fw --help)", err)
		},
		Action: runRoot,
	}
}

func runRoot(ctx context.Context, cmd *cli.Command) error {
	// The path is the only argument; urfave keeps the rest as plain args.
	if cmd.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q (see fw --help)", cmd.Args().First())
	}
	cfg, cfgFile, err := loadConfig(cmd)
	if err != nil {
		return err
	}

	log := newLogger(cmd, cfg)

	path := resolvePath(cmd, cfg)
	ignorer, err := resolveIgnore(cmd, cfg, path, log)
	if err != nil {
		return err
	}
	opts := watcher.WatchOptions{
		Path:       path,
		Commands:   resolveCommands(cmd, cfg),
		Extensions: resolveExtensions(cmd, cfg),
		Ignorer:    ignorer,
		Logger:     log,
		Stdout:     cmd.Root().Writer,
		Stderr:     cmd.Root().ErrWriter,
		FailFast:   resolveBool(cmd, "fail-fast", cfg != nil && cfg.FailFast),
		Restart:    resolveBool(cmd, "restart", cfg != nil && cfg.Restart),
		ShowOutput: resolveBool(cmd, "show-output", cfg != nil && cfg.ShowOutput),
	}

	logSettings(log, cfgFile, opts, resolveIgnorePatterns(cmd, cfg), resolveBool(cmd, "no-gitignore", cfg != nil && cfg.NoGitignore))

	return watcher.Watch(ctx, opts)
}

// loadConfig returns the config and the file it was loaded from. Both are
// empty when no config file is given or found.
func loadConfig(cmd *cli.Command) (*config.Config, string, error) {
	file := cmd.String("config")
	if file == "" {
		file = config.Find()
	}
	if file == "" {
		return nil, "", nil
	}
	cfg, err := config.Load(file)
	return cfg, file, err
}

// logSettings logs every setting that differs from its default, so it's clear
// what fw is about to do without reading the config file and flags.
func logSettings(log *logger.Logger, cfgFile string, opts watcher.WatchOptions, ignore []string, noGitignore bool) {
	if cfgFile != "" {
		log.Infof("Config: %s", cfgFile)
	}
	for _, c := range opts.Commands {
		log.Infof("Command: %s", c)
	}
	if len(opts.Extensions) > 0 {
		log.Infof("Extensions: %s", strings.Join(opts.Extensions, ", "))
	}
	if len(ignore) > 0 {
		log.Infof("Ignore: %s", strings.Join(ignore, ", "))
	}
	if noGitignore {
		log.Info("Gitignore: off")
	}
	if opts.Restart {
		log.Info("Restart: on")
	}
	if opts.FailFast {
		log.Info("Fail fast: on")
	}
	if opts.ShowOutput {
		log.Info("Show output: on")
	}
	if log.Level() == logger.DebugLevel {
		log.Info("Debug: on")
	}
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

// resolveIgnorePatterns returns the user-supplied ignore patterns from the
// config file and --ignore flags.
func resolveIgnorePatterns(cmd *cli.Command, cfg *config.Config) []string {
	var patterns []string
	if cfg != nil {
		patterns = append(patterns, cfg.Ignore...)
	}
	patterns = append(patterns, cmd.StringSlice("ignore")...)
	return patterns
}

// resolveIgnore builds the matcher for path. Patterns are applied in order of
// increasing priority: the built-in .git, .gitignore files, the config file,
// then --ignore flags.
func resolveIgnore(cmd *cli.Command, cfg *config.Config, path string, log *logger.Logger) (*ignore.Matcher, error) {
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
		log.Debug(".gitignore loading disabled")
	} else {
		n, err := m.AddGitignore()
		if err != nil {
			log.Warnf("Failed to read .gitignore files: %v", err)
		}
		log.Debugf("Loaded %d .gitignore patterns for %s", n, root)
	}

	m.Add(resolveIgnorePatterns(cmd, cfg))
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

func newLogger(cmd *cli.Command, cfg *config.Config) *logger.Logger {
	debug := cmd.Bool("debug")
	if !debug && cfg != nil {
		debug = cfg.Debug
	}

	level := logger.InfoLevel
	if debug {
		level = logger.DebugLevel
	}
	return logger.New(cmd.Root().ErrWriter, level)
}
