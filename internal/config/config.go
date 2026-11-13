package config

import (
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Path        string   `toml:"path" json:"path"`
	Commands    []string `toml:"commands" json:"commands"`
	Extensions  []string `toml:"extensions" json:"extensions"`
	Ignore      []string `toml:"ignore" json:"ignore"`
	Debug       bool     `toml:"debug" json:"debug"`
	NoGitignore bool     `toml:"no-gitignore" json:"noGitignore"`
	FailFast    bool     `toml:"fail-fast" json:"failFast"`
	Restart     bool     `toml:"restart" json:"restart"`
	ShowOutput  bool     `toml:"show-output" json:"showOutput"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	return &cfg, nil
}

// Find returns the first config file found in the working directory, or ""
// if there is none.
func Find() string {
	candidates := []string{"fw.toml", ".fw.toml"}
	for _, name := range candidates {
		if _, err := os.Stat(name); err == nil {
			return name
		}
	}
	return ""
}

func FindAndLoad() (*Config, error) {
	if name := Find(); name != "" {
		return Load(name)
	}
	return nil, nil
}
