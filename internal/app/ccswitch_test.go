package app

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/ncruces/go-sqlite3"
	_ "github.com/ncruces/go-sqlite3/driver"
	"github.com/pelletier/go-toml/v2"
)

func ccSwitchFixture(t *testing.T) (*App, *sql.DB, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CC_SWITCH_CONFIG_DIR", "")
	t.Setenv("APPDATA", filepath.Join(home, "roaming"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "share"))
	device, path := ccSwitchPaths()
	mkdir(device)
	db, err := sql.Open("sqlite3", path)
	check(err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec("PRAGMA journal_mode=WAL")
	check(err)
	_, err = db.Exec(`CREATE TABLE providers (app_type TEXT, id TEXT, name TEXT, is_current INTEGER,
		sort_index INTEGER, category TEXT, meta TEXT, settings_config TEXT, PRIMARY KEY(app_type, id))`)
	check(err)
	add := func(tool, id, name string, current int, data M) {
		_, err := db.Exec(`INSERT INTO providers(app_type,id,name,is_current,settings_config) VALUES(?,?,?,?,?)`,
			tool, id, name, current, string(jsonBytes(data)))
		check(err)
	}
	add("claude", "one", "Claude A", 1, M{"env": M{"ANTHROPIC_AUTH_TOKEN": "fixture-key-a"}})
	add("claude", "two", "Claude B", 0, M{"env": M{"ANTHROPIC_API_KEY": "fixture-key-b", "ANTHROPIC_BASE_URL": "https://example.invalid", "PATH": "untrusted", "API_TIMEOUT_MS": 12000}, "model": "user-default"})
	add("codex", "one", "Codex A", 1, M{"auth": M{"OPENAI_API_KEY": "fixture-codex-key"}, "config": "model_provider = 'campus'\nmodel = 'user-default'\n[model_providers.campus]\nname = 'Campus'\nbase_url = 'https://example.invalid/v1'\n"})
	add("gemini", "other", "Other", 0, M{})
	return testApp(t), db, device
}

func TestCCSwitchCatalogAndWorkspaceSelection(t *testing.T) {
	a, db, device := ccSwitchFixture(t)
	writeJSON(filepath.Join(device, "settings.json"), M{"currentProviderClaude": "two", "currentProviderCodex": "gone", "password": "fixture-private"})
	const path = "/api/workspace/ccswitch"
	before := editorCall(t, a, path, nil)
	if before.Code != 200 || strings.Contains(before.Body.String(), "fixture-") || strings.Contains(before.Body.String(), "Other") {
		t.Fatal("catalog exposed unrelated data or failed", before.Code)
	}
	catalog := a.ccSwitchCatalog()
	groups := catalog.Tools
	if groups["claude"].Current != "two" || groups["codex"].Current != "one" || len(groups["claude"].Providers) != 2 {
		t.Fatalf("incorrect current providers or catalog: %+v / %+v (%s)", groups["claude"], groups["codex"], catalog.Message)
	}
	writeJSON(filepath.Join(device, "live-state.json"), M{"apps": M{"claude": M{"mode": "proxy", "proxy_route": "one"}}})
	if a.ccSwitchCatalog().Tools["claude"].Current != "one" {
		t.Fatal("device proxy route did not take precedence")
	}
	for tool, id := range map[string]string{"claude": "two", "codex": "one"} {
		if r := editorCall(t, a, path, M{"tool": tool, "provider": id}); r.Code != 200 {
			t.Fatal(r.Body.String())
		}
	}
	for _, in := range []M{{"tool": "codex", "provider": "two"}, {"tool": "claude"}, {"tool": "gemini", "provider": "other"}} {
		if r := editorCall(t, a, path, in); r.Code != 409 {
			t.Fatal("invalid provider change accepted", in)
		}
	}
	cfg := a.config()
	if strings.Contains(string(jsonBytes(cfg)), "fixture-") || number(cfg, "max_review_rounds", 0) != 3 ||
		str(obj(cfg, "ccswitch_providers"), "codex") != "one" || str(obj(cfg, "ccswitch_providers"), "claude") != "two" {
		t.Fatal("settings must preserve unrelated values and store only the selected IDs")
	}
	_, err := db.Exec("UPDATE providers SET name = 'Renamed' WHERE app_type = 'claude' AND id = 'two'")
	check(err)
	if a.ccSwitchCatalog().Tools["claude"].Providers[1].Name != "Renamed" {
		t.Fatal("catalog did not pick up an external edit")
	}
	_, err = db.Exec("DELETE FROM providers WHERE app_type = 'claude' AND id = 'two'")
	check(err)
	expectError(t, "已移除", func() { a.ccSwitchEnv("claude", nil) })
	a.selectCCSwitch("claude", "")
	if got := a.ccSwitchCatalog().Tools; got["claude"].Selected != "" || got["codex"].Selected != "one" {
		t.Fatal("clearing one selection changed the other")
	}
}

func TestCCSwitchIsolatedSessionsAndRotation(t *testing.T) {
	a, db, device := ccSwitchFixture(t)
	a.selectCCSwitch("claude", "two")
	orphan := a.data("ccswitch-sessions", "codex-abandoned", "auth.json")
	writeJSON(orphan, M{"OPENAI_API_KEY": "abandoned-fixture"})
	base := []string{"PATH=system", "ANTHROPIC_AUTH_TOKEN=old", "ANTHROPIC_BASE_URL=old", "CLAUDE_CODE_OAUTH_TOKEN=old"}
	env, cleanup := a.ccSwitchEnv("claude", base)
	defer cleanup()
	if !slices.Contains(env, "ANTHROPIC_API_KEY=fixture-key-b") || !slices.Contains(env, "PATH=system") ||
		strings.Contains(strings.Join(env, "\n"), "=old") || slices.Contains(env, "PATH=untrusted") {
		t.Fatal("Claude received the wrong provider environment")
	}
	_, err := db.Exec("UPDATE providers SET settings_config=? WHERE app_type='claude' AND id='two'",
		`{"env":{"ANTHROPIC_API_KEY":"rotated"}}`)
	check(err)
	next, done := a.ccSwitchEnv("claude", base)
	defer done()
	live, err := filepath.Glob(a.data("ccswitch-sessions", "claude-*", ".active"))
	check(err)
	if len(live) != 2 || exists(orphan) {
		t.Fatal("orphan cleanup touched a concurrent session or retained abandoned credentials")
	}
	if !slices.Contains(next, "ANTHROPIC_API_KEY=rotated") || slices.Contains(env, "ANTHROPIC_API_KEY=rotated") {
		t.Fatal("external rotation did not apply to the next session")
	}

	a.selectCCSwitch("codex", "one")
	codex, release := a.ccSwitchEnv("codex", []string{"CODEX_HOME=old", "OPENAI_API_KEY=old"})
	var dir string
	for _, entry := range codex {
		if value, ok := strings.CutPrefix(entry, "CODEX_HOME="); ok {
			dir = value
		}
	}
	if dir == "" || dir == "old" {
		t.Fatal("expected private Codex home")
	}
	var config M
	check(toml.Unmarshal(readBytes(filepath.Join(dir, "config.toml")), &config))
	if str(config, "model") != "user-default" || str(obj(obj(config, "model_providers"), "campus"), "env_key") != "CC_SWITCH_CODEX_API_KEY" ||
		str(readMap(filepath.Join(dir, "auth.json")), "OPENAI_API_KEY") != "fixture-codex-key" {
		t.Fatal("Codex did not receive the selected native configuration")
	}
	release()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("temporary credentials remained after cleanup")
	}

	job := filepath.Join(a.Root, "job")
	writeJSON(filepath.Join(job, "cli-fixture.json"), M{"events": "{\"type\":\"turn.completed\"}\n", "result": true, "check_ccswitch": true})
	t.Setenv("CODEX_ENGINE_TEST_CLI", "1")
	exe, err := os.Executable()
	check(err)
	a.runHarness("codex", job, "test", writerSchema, "writer", M{"codex_cli": exe})
	if matches, _ := filepath.Glob(a.data("ccswitch-sessions", "codex-*")); len(matches) > 0 {
		t.Fatal("job left provider credentials behind")
	}

	a.selectCCSwitch("codex", "")
	custom := filepath.Join(t.TempDir(), "custom-home")
	writeJSON(filepath.Join(device, "settings.json"), M{"codexConfigDir": custom})
	t.Setenv("CODEX_HOME", "")
	follow, finish := a.ccSwitchEnv("codex", modelEnv("codex"))
	defer finish()
	if !slices.Contains(follow, "CODEX_HOME="+custom) {
		t.Fatal("follow mode ignored the CC Switch CLI directory")
	}
}

func TestCCSwitchCanReturnToFollowWithoutDatabase(t *testing.T) {
	a, db, device := ccSwitchFixture(t)
	a.selectCCSwitch("claude", "one")
	_, err := db.Exec("UPDATE providers SET meta=? WHERE id='two' AND app_type='claude'", `{"apiFormat":"openai_chat"}`)
	check(err)
	expectError(t, "实时配置", func() { a.selectCCSwitch("claude", "two") })
	check(db.Close())
	check(os.Rename(filepath.Join(device, "cc-switch.db"), filepath.Join(device, "moved.db")))
	catalog := a.ccSwitchCatalog()
	if catalog.Message == "" || catalog.Tools["claude"].Selected != "one" {
		t.Fatal("missing database hid the pinned selection")
	}
	expectError(t, "无法打开", func() { a.ccSwitchEnv("claude", nil) })
	a.selectCCSwitch("claude", "")
	env, done := a.ccSwitchEnv("claude", []string{"PATH=system"})
	defer done()
	if !slices.Equal(env, []string{"PATH=system"}) || exists(filepath.Join(device, "cc-switch.db")) {
		t.Fatal("following without CC Switch changed the environment or created a database")
	}
}

func TestCCSwitchCustomDatabaseDirectory(t *testing.T) {
	a, writer, device := ccSwitchFixture(t)
	check(writer.Close())
	custom := filepath.Join(t.TempDir(), "cloud folder #1")
	mkdir(custom)
	dbPath := filepath.Join(custom, "cc-switch.db")
	check(os.Rename(filepath.Join(device, "cc-switch.db"), dbPath))
	store, err := os.UserConfigDir()
	check(err)
	if runtime.GOOS == "linux" {
		store = os.Getenv("XDG_DATA_HOME")
	}
	writeJSON(filepath.Join(store, "com.ccswitch.desktop", "app_paths.json"), M{"app_config_dir_override": custom})
	writeJSON(filepath.Join(device, "settings.json"), M{"currentProviderClaude": "two"})

	reader, err := a.openCCSwitch(dbPath)
	if err != nil {
		t.Fatal("opening a native read-only path", err)
	}
	defer reader.Close()
	if err := reader.Exec("UPDATE providers SET name='changed' WHERE id='two'"); !errors.Is(err, sqlite3.READONLY) {
		t.Fatalf("catalog connection accepted a write or returned the wrong error: %v", err)
	}
	if got := a.ccSwitchCatalog(); got.Message != "" || got.Tools["claude"].Current != "two" {
		t.Fatal("custom catalog did not use the device-local current provider", got.Message)
	}
}
