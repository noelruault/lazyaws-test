package config

import (
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// UserConfig is the subset of lazydocker's UserConfig schema this port reads
// (contract §2.18), loaded from ConfigFilename().
type UserConfig struct {
	Gui           GuiConfig     `yaml:"gui"`
	ConfirmOnQuit bool          `yaml:"confirmOnQuit"`
	Refresh       RefreshConfig `yaml:"refresh"`
}

// GuiConfig extends the contract §2.18 example with three leaves the ported code already needed a value for (ScrollPastBottom, WrapMainPanel,
// Theme.OptionsTextColor) — the contract itself defines the schema as "only what the ported code reads", and these three were previously hardcoded behind a "ponytail: ... until s6-user-config" note, so they belong here too.
type GuiConfig struct {
	ScrollHeight           int         `yaml:"scrollHeight"`
	ScrollPastBottom       bool        `yaml:"scrollPastBottom"`
	SidePanelWidth         float64     `yaml:"sidePanelWidth"`
	ScreenMode             string      `yaml:"screenMode"` // normal|half|fullscreen
	Border                 string      `yaml:"border"`     // rounded|single|double|hidden
	ExpandFocusedSidePanel bool        `yaml:"expandFocusedSidePanel"`
	IgnoreMouseEvents      bool        `yaml:"ignoreMouseEvents"`
	ShowBottomLine         bool        `yaml:"showBottomLine"`
	WrapMainPanel          bool        `yaml:"wrapMainPanel"`
	Theme                  ThemeConfig `yaml:"theme"`
}

type ThemeConfig struct {
	ActiveBorderColor   []string `yaml:"activeBorderColor"`
	InactiveBorderColor []string `yaml:"inactiveBorderColor"`
	SelectedLineBgColor []string `yaml:"selectedLineBgColor"`
	OptionsTextColor    []string `yaml:"optionsTextColor"`
}

type RefreshConfig struct {
	ECSLogsSeconds   int `yaml:"ecsLogsSeconds"`
	EC2StatusSeconds int `yaml:"ec2StatusSeconds"`
}

// DefaultUserConfig returns the schema's documented defaults (contract §2.18's example YAML). LoadUserConfig starts from this so a missing file, or a file that only sets a few keys, still yields sane values everywhere else.
func DefaultUserConfig() UserConfig {
	return UserConfig{
		Gui: GuiConfig{
			ScrollHeight:   2,
			SidePanelWidth: 0.333,
			ScreenMode:     "normal",
			Border:         "rounded",
			ShowBottomLine: true,
			WrapMainPanel:  true,
			Theme: ThemeConfig{
				ActiveBorderColor:   []string{"green", "bold"},
				InactiveBorderColor: []string{"default"},
				SelectedLineBgColor: []string{"blue"},
				OptionsTextColor:    []string{"blue"},
			},
		},
		Refresh: RefreshConfig{
			ECSLogsSeconds:   5,
			EC2StatusSeconds: 10,
		},
	}
}

// RefreshInterval converts seconds to a time.Duration, falling back to fallbackSeconds when seconds <= 0 — a zero/misconfigured value must never reach time.NewTicker, which panics on a non-positive interval.
func RefreshInterval(seconds, fallbackSeconds int) time.Duration {
	if seconds <= 0 {
		seconds = fallbackSeconds
	}
	return time.Duration(seconds) * time.Second
}

// ConfigDir returns the directory holding lazyaws's user config. Honors
// XDG_CONFIG_HOME on every platform: os.UserConfigDir() only reads that var on
// Unix, not Darwin, but the contract asks for it regardless of OS.
func ConfigDir() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "lazyaws")
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "lazyaws")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "lazyaws")
}

// ConfigFilename is the full path to the user config YAML file, opened by the options menu's "o" (edit config) action.
func ConfigFilename() string {
	return filepath.Join(ConfigDir(), "config.yml")
}

// LoadUserConfig reads and parses the user config file. A missing file is fine (returns the defaults, no error).
func LoadUserConfig() (UserConfig, error) {
	cfg := DefaultUserConfig()

	data, err := os.ReadFile(ConfigFilename())
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}

	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}

	return cfg, nil
}
