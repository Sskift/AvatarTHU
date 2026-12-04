package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCCSwitchConfigDirFollowsChangesForNewProcesses(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CC_SWITCH_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	file := filepath.Join(home, ".cc-switch", "settings.json")
	for _, name := range []string{"first", "second"} {
		writeJSON(file, M{"codexConfigDir": "~/" + name, "claudeConfigDir": filepath.Join(home, "claude")})
		for _, spec := range []struct{ tool, key, subdir string }{{"codex", "CODEX_HOME", name}, {"claude", "CLAUDE_CONFIG_DIR", "claude"}} {
			expected := spec.key + "=" + filepath.Join(home, spec.subdir)
			found := false
			for _, item := range modelEnv(spec.tool) {
				found = found || item == expected
			}
			if !found {
				t.Fatalf("%s did not use the synchronized directory", spec.tool)
			}
		}
	}
	t.Setenv("CODEX_HOME", filepath.Join(home, "explicit"))
	if _, override := ccSwitchConfigDir("codex"); override != "" {
		t.Fatal("replaced the explicit CLI directory")
	}
	writeFile(file, []byte("{broken"), 0600)
	if _, dir := ccSwitchConfigDir("claude"); dir != "" {
		t.Fatal("invalid optional settings affected the harness")
	}
}

func TestCodexPreflightUsesOnlyTheActiveProviderCredential(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.toml")
	env := []string{"CODEX_HOME=" + dir, "FIXTURE_KEY=present"}
	const providers = `
[model_providers.direct]
experimental_bearer_token = "fake"
requires_openai_auth = true
[model_providers.from_env]
env_key = "FIXTURE_KEY"
[model_providers.absent]
env_key = "MISSING_KEY"
[model_providers.oauth]
requires_openai_auth = true
[model_providers.local]
base_url = "http://127.0.0.1:15721/v1"
[model_providers.remote]
base_url = "https://example.invalid/v1"
`
	for _, tc := range []struct {
		selection string
		want      bool
	}{
		{`model_provider = "direct"`, true},
		{`model_provider = "from_env"`, true},
		{`model_provider = "absent"`, false},
		{`model_provider = "oauth"`, false},
		{`model_provider = "local"`, true},
		{`model_provider = "remote"`, false},
		{`model_provider = "openai"`, false},
		{"profile = 'review'\nmodel_provider = 'direct'\n[profiles.review]\nmodel_provider = 'oauth'", false},
		{"# model_provider = 'direct'", false},
		{"invalid toml", false},
	} {
		if err := os.WriteFile(file, []byte(tc.selection+"\n"+providers), 0600); err != nil {
			t.Fatal(err)
		}
		if codexUsesIndependentAuth(env) != tc.want {
			t.Errorf("unexpected credential check for %q", tc.selection)
		}
	}
}
