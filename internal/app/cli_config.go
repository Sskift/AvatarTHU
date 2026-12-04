package app

import (
	"encoding/json"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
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

// "codex login status" only checks the official login store. Match Codex's
// credential precedence for direct providers and allow a keyless local router.
func codexUsesIndependentAuth(env []string) bool {
	values := make(map[string]string, len(env))
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		if runtime.GOOS == "windows" {
			key = strings.ToUpper(key)
		}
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
			BaseURL    string `toml:"base_url"`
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
	if !ok || id == "" || id == "openai" {
		return false
	}
	if p.EnvKey != "" {
		if runtime.GOOS == "windows" {
			p.EnvKey = strings.ToUpper(p.EnvKey)
		}
		return strings.TrimSpace(values[p.EnvKey]) != ""
	}
	if strings.TrimSpace(p.Token) != "" {
		return true
	}
	endpoint, err := url.Parse(p.BaseURL)
	if p.OpenAIAuth || err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") {
		return false
	}
	host := endpoint.Hostname()
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}
