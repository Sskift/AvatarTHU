package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// CC Switch keeps device-specific CLI paths in the default directory even if
// the user moves its provider database. Explicit CLI environment settings win.
func ccSwitchConfigDir(tool string) (string, string) {
	key := "CLAUDE_CONFIG_DIR"
	if tool == "codex" {
		key = "CODEX_HOME"
	}
	if os.Getenv(key) != "" {
		return key, ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return key, ""
	}
	var prefs struct {
		Claude string `json:"claudeConfigDir"`
		Codex  string `json:"codexConfigDir"`
	}
	dir := os.Getenv("CC_SWITCH_CONFIG_DIR")
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(home, ".cc-switch")
	}
	b, err := readStateFile(filepath.Join(dir, "settings.json"))
	if err != nil || json.Unmarshal(b, &prefs) != nil {
		return key, ""
	}
	dir = prefs.Claude
	if tool == "codex" {
		dir = prefs.Codex
	}
	dir = strings.TrimSpace(dir)
	if strings.HasPrefix(dir, "~/") || strings.HasPrefix(dir, `~\`) {
		dir = filepath.Join(home, dir[2:])
	}
	if !filepath.IsAbs(dir) {
		return key, ""
	}
	return key, dir
}

// "codex login status" checks the official login store. Direct providers can
// instead authenticate with the active provider's token or named environment key.
func codexProviderAuth(env []string) bool {
	values := make(map[string]string, len(env))
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		values[key] = value
	}
	dir := values["CODEX_HOME"]
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return false
		}
		dir = filepath.Join(home, ".codex")
	}
	type selection struct {
		Provider string `toml:"model_provider"`
	}
	var cfg struct {
		Provider  string               `toml:"model_provider"`
		Profile   string               `toml:"profile"`
		Profiles  map[string]selection `toml:"profiles"`
		Providers map[string]struct {
			Token      string `toml:"experimental_bearer_token"`
			EnvKey     string `toml:"env_key"`
			OpenAIAuth bool   `toml:"requires_openai_auth"`
		} `toml:"model_providers"`
	}
	b, err := readStateFile(filepath.Join(dir, "config.toml"))
	if err != nil || toml.Unmarshal(b, &cfg) != nil {
		return false
	}
	id := cfg.Provider
	if cfg.Profile != "" {
		profile, ok := cfg.Profiles[cfg.Profile]
		if !ok {
			return false
		}
		if profile.Provider != "" {
			id = profile.Provider
		}
	}
	p, ok := cfg.Providers[id]
	if !ok || id == "" || id == "openai" || p.OpenAIAuth {
		return false
	}
	if p.EnvKey != "" {
		return strings.TrimSpace(values[p.EnvKey]) != ""
	}
	return strings.TrimSpace(p.Token) != ""
}
