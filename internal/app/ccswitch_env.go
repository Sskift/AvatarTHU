package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// All model entry points, including the login probe, resolve the saved ID at
// process start. Credentials never enter an assignment plan or job directory.
func (a *App) ccSwitchEnv(tool string, base []string) ([]string, func()) {
	id := str(obj(a.config(), "ccswitch_providers"), tool)
	dirKey := "CLAUDE_CONFIG_DIR"
	if tool == "codex" {
		dirKey = "CODEX_HOME"
	}
	if id == "" {
		// Follow the native files CC Switch updates, including a custom CLI home.
		home, err := os.UserHomeDir()
		var settings ccSwitchDevice
		if err == nil && ccSwitchJSON(filepath.Join(home, ".cc-switch", "settings.json"), &settings) == nil {
			dir := settings.ClaudeDir
			if tool == "codex" {
				dir = settings.CodexDir
			}
			if path := ccSwitchExpand(dir, home); filepath.IsAbs(path) {
				base = append(slices.Clone(base), dirKey+"="+path)
			}
		}
		return base, func() {}
	}

	profile := a.ccSwitchProfile(tool, id)
	parent := a.data("ccswitch-sessions")
	mkdir(parent)
	dir, err := os.MkdirTemp(parent, tool+"-")
	check(err)
	cleanup := func() { _ = os.RemoveAll(dir) }
	// Register cleanup here as well as at the caller so a partial write cannot
	// leave an auth file behind.
	ready := false
	defer func() {
		if !ready {
			cleanup()
		}
	}()

	env := slices.DeleteFunc(slices.Clone(base), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		key = strings.ToUpper(key)
		if tool == "claude" {
			return strings.HasPrefix(key, "ANTHROPIC_") || strings.HasPrefix(key, "CLAUDE_CODE_USE_") ||
				key == "CLAUDE_CODE_OAUTH_TOKEN" || key == "CLAUDE_CONFIG_DIR"
		}
		return strings.HasPrefix(key, "OPENAI_") || key == "CODEX_HOME" || key == "CODEX_API_KEY" || key == "CC_SWITCH_CODEX_API_KEY"
	})
	env = append(env, dirKey+"="+dir)
	if tool == "claude" {
		for key, value := range profile.Env {
			if strings.HasPrefix(key, "ANTHROPIC_") && !strings.ContainsAny(key, "=\x00") && !strings.ContainsRune(value, '\x00') {
				env = append(env, key+"="+value)
			}
		}
		if len(profile.Model) != 0 {
			writeJSON(filepath.Join(dir, "settings.json"), M{"model": profile.Model})
		}
	} else {
		writeFile(filepath.Join(dir, "config.toml"), []byte(profile.Config), 0600)
		writeJSON(filepath.Join(dir, "auth.json"), M{"OPENAI_API_KEY": profile.Auth.Key})
		env = append(env, "OPENAI_API_KEY="+profile.Auth.Key, "CC_SWITCH_CODEX_API_KEY="+profile.Auth.Key)
	}
	ready = true
	return env, cleanup
}
