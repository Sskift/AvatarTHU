package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ncruces/go-sqlite3"
	"github.com/pelletier/go-toml/v2"
)

type ccSwitchProvider struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ccSwitchTool struct {
	Current   string             `json:"current"`
	Selected  string             `json:"selected"`
	Providers []ccSwitchProvider `json:"providers"`
}

type ccSwitchCatalog struct {
	Tools   map[string]*ccSwitchTool `json:"tools"`
	Message string                   `json:"message,omitempty"`
}

type ccSwitchDevice struct {
	CurrentClaude string `json:"currentProviderClaude"`
	CurrentCodex  string `json:"currentProviderCodex"`
}

func ccSwitchJSON(path string, dest any) error {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dest)
}

func ccSwitchExpand(path, home string) string {
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		return filepath.Join(home, path[2:])
	}
	return path
}

// CC Switch keeps device settings in ~/.cc-switch even when the database
// moves. Its Tauri store records the database directory override.
func ccSwitchPaths() (device, database string) {
	if dir := os.Getenv("CC_SWITCH_CONFIG_DIR"); filepath.IsAbs(dir) {
		return dir, filepath.Join(dir, "cc-switch.db")
	}
	home, err := os.UserHomeDir()
	check(err)
	device = filepath.Join(home, ".cc-switch")
	appData, _ := os.UserConfigDir()
	if runtime.GOOS == "linux" {
		appData = os.Getenv("XDG_DATA_HOME")
		if appData == "" {
			appData = filepath.Join(home, ".local", "share")
		}
	}
	dir := device
	var paths struct {
		Override string `json:"app_config_dir_override"`
	}
	if appData != "" {
		check(ccSwitchJSON(filepath.Join(appData, "com.ccswitch.desktop", "app_paths.json"), &paths))
		custom := ccSwitchExpand(paths.Override, home)
		if filepath.IsAbs(custom) {
			if info, err := os.Stat(custom); err == nil && info.IsDir() {
				dir = custom
			}
		}
	}
	return device, filepath.Join(dir, "cc-switch.db")
}

func (a *App) openCCSwitch(path string) (*sqlite3.Conn, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	db, err := sqlite3.OpenFlags(path, sqlite3.OPEN_READONLY)
	if err != nil {
		return nil, err
	}
	db.SetInterrupt(a.Ctx)
	if err := db.BusyTimeout(1500 * time.Millisecond); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func (a *App) ccSwitchCatalog() ccSwitchCatalog {
	selected := obj(a.config(), "ccswitch_providers")
	catalog := ccSwitchCatalog{Tools: map[string]*ccSwitchTool{}}
	for _, tool := range []string{"claude", "codex"} {
		catalog.Tools[tool] = &ccSwitchTool{Selected: str(selected, tool), Providers: []ccSwitchProvider{}}
	}
	err := attempt(func() {
		device, path := ccSwitchPaths()
		db, err := a.openCCSwitch(path)
		check(err)
		defer db.Close()

		var settings ccSwitchDevice
		check(ccSwitchJSON(filepath.Join(device, "settings.json"), &settings))
		var live struct {
			Apps map[string]struct {
				Mode  string `json:"mode"`
				Route string `json:"proxy_route"`
			} `json:"apps"`
		}
		check(ccSwitchJSON(filepath.Join(device, "live-state.json"), &live))
		// The catalog query deliberately excludes credentials, endpoints and notes.
		rows, _, err := db.Prepare(`SELECT app_type, id, name, is_current FROM providers
			WHERE app_type IN ('claude', 'codex') ORDER BY app_type, sort_index IS NULL, sort_index, name, id`)
		check(err)
		defer rows.Close()
		for rows.Step() {
			provider := ccSwitchProvider{ID: rows.ColumnText(1), Name: rows.ColumnText(2)}
			group := catalog.Tools[rows.ColumnText(0)]
			group.Providers = append(group.Providers, provider)
			if rows.ColumnBool(3) {
				group.Current = provider.ID
			}
		}
		check(rows.Err())
		for tool, direct := range map[string]string{"claude": settings.CurrentClaude, "codex": settings.CurrentCodex} {
			group := catalog.Tools[tool]
			state := live.Apps[tool]
			for _, p := range group.Providers {
				if state.Mode == "proxy" && p.ID == state.Route {
					group.Current = p.ID
					break
				}
				if p.ID == direct {
					group.Current = p.ID
				}
			}
		}
	})
	if err != nil {
		for _, tool := range catalog.Tools {
			tool.Providers = []ccSwitchProvider{}
			tool.Current = ""
		}
		catalog.Message = "暂时无法读取 CC Switch 配置，请检查 CC Switch 能否打开配置库。"
		if errors.Is(err, os.ErrNotExist) {
			catalog.Message = "未找到本机 CC Switch 配置库。安装 CC Switch 并添加服务商后，这里会自动显示。"
		}
	}
	return catalog
}

type ccSwitchProfile struct {
	Env    M               `json:"env"`
	Model  json.RawMessage `json:"model"`
	Config string          `json:"config"`
	Auth   struct {
		Key string `json:"OPENAI_API_KEY"`
	} `json:"auth"`
}

func (p ccSwitchProfile) claudeEnv(key string) string {
	value, _ := p.Env[key].(string)
	return value
}

func ccSwitchFailure(tool, reason string) error {
	return &toolFailure{Tool: tool, Category: "configuration", Reason: reason, Action: "在设置与状态中重新选择服务商，或在 CC Switch 启用后选择跟随。"}
}

func (a *App) ccSwitchProfile(tool, id string) ccSwitchProfile {
	_, path := ccSwitchPaths()
	db, err := a.openCCSwitch(path)
	if err != nil {
		panic(ccSwitchFailure(tool, "无法打开已选服务商的 CC Switch 配置库"))
	}
	defer db.Close()
	row, _, err := db.Prepare(`SELECT settings_config, COALESCE(NULLIF(meta, ''), '{}'), COALESCE(category, '')
		FROM providers WHERE app_type = ? AND id = ?`)
	if err != nil {
		panic(ccSwitchFailure(tool, "无法读取已选的 CC Switch 服务商配置"))
	}
	defer row.Close()
	check(row.BindText(1, tool))
	check(row.BindText(2, id))
	if !row.Step() {
		if row.Err() != nil {
			panic(ccSwitchFailure(tool, "无法读取已选的 CC Switch 服务商配置"))
		}
		panic(ccSwitchFailure(tool, "已选的 CC Switch 配置已移除"))
	}
	data, meta, category := row.ColumnText(0), row.ColumnText(1), row.ColumnText(2)
	var p ccSwitchProfile
	var info struct {
		APIFormat    string `json:"apiFormat"`
		ProviderType string `json:"providerType"`
		AuthBinding  struct {
			Source string `json:"source"`
		} `json:"authBinding"`
	}
	if json.Unmarshal([]byte(data), &p) != nil || json.Unmarshal([]byte(meta), &info) != nil {
		panic(ccSwitchFailure(tool, "无法读取已选的 CC Switch 服务商配置"))
	}
	direct := category != "official" && info.AuthBinding.Source != "managed_account"
	switch info.ProviderType {
	case "codex_oauth", "github_copilot", "xai_oauth":
		direct = false
	}
	if tool == "claude" {
		direct = direct && (info.APIFormat == "" || info.APIFormat == "anthropic") &&
			(p.claudeEnv("ANTHROPIC_AUTH_TOKEN") != "" || p.claudeEnv("ANTHROPIC_API_KEY") != "")
	} else {
		direct = direct && (info.APIFormat == "" || info.APIFormat == "openai_responses" || info.APIFormat == "responses") &&
			p.prepareCodexConfig()
	}
	if !direct {
		panic(ccSwitchFailure(tool, "此配置需要使用 CC Switch 的实时配置，无法固定为独立的直连 API Key 配置"))
	}
	return p
}

// A CC Switch card can store its key separately from the provider's TOML.
// Give Codex a session-local env_key on the selected route without placing
// the key on the command line or changing the card's model settings.
func (p *ccSwitchProfile) prepareCodexConfig() bool {
	var config M
	if strings.TrimSpace(p.Config) == "" || toml.Unmarshal([]byte(p.Config), &config) != nil {
		return false
	}
	provider := str(config, "model_provider")
	if name := str(config, "profile"); name != "" {
		provider = strDefault(obj(obj(config, "profiles"), name), "model_provider", provider)
	}
	route, ok := obj(config, "model_providers")[provider].(M)
	if !ok {
		return (provider == "" || provider == "openai") && p.Auth.Key != ""
	}
	if p.Auth.Key == "" {
		p.Auth.Key, _ = route["experimental_bearer_token"].(string)
	}
	if p.Auth.Key == "" {
		return false
	}
	delete(route, "experimental_bearer_token")
	route["env_key"] = "CC_SWITCH_CODEX_API_KEY"
	encoded, err := toml.Marshal(config)
	if err != nil {
		return false
	}
	p.Config = string(encoded)
	return true
}

func (a *App) selectCCSwitch(tool, id string) {
	ensure(validHarness(tool), "请选择 Claude 或 Codex")
	defer a.lock("settings", true)()
	if id != "" {
		a.ccSwitchProfile(tool, id)
	}
	cfg := a.config()
	selected := obj(cfg, "ccswitch_providers")
	if id == "" {
		delete(selected, tool)
	} else {
		selected[tool] = id
	}
	if len(selected) == 0 {
		delete(cfg, "ccswitch_providers")
	} else {
		cfg["ccswitch_providers"] = selected
	}
	a.saveConfig(cfg)
}
