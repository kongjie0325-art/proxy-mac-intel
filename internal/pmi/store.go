package pmi

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kongjie0325-art/proxy-mac-intel/internal/i18n"
)

// State 保存在配置目录里，记录用户选择与运行状态（不记录订阅地址，避免泄露）。
type State struct {
	Core     string            `json:"core"`     // mihomo | singbox | xray
	Selected map[string]string `json:"selected"` // 各内核下选中的节点名
	Mode     string            `json:"mode"`     // rule | global | direct
	Tun      bool              `json:"tun"`
	ClashSub bool              `json:"clash_sub"` // 订阅本身就是 Clash 配置，直接当 mihomo 用
	Lang     string            `json:"lang"`      // 界面语言：en | zh-CN（空 = 按环境自动识别）
}

// CurrentLang 返回当前界面语言。
func CurrentLang() string { return i18n.Lang() }

// AvailableLangs 返回内嵌的语言列表。
func AvailableLangs() []string { return i18n.Available() }

// SetLang 切换界面语言并持久化到 state.json。
func SetLang(tag string) (string, error) {
	n := i18n.Normalize(tag)
	if n == "" {
		return "", fmt.Errorf("%s", i18n.T("cli.lang.unknown", tag, strings.Join(AvailableLangs(), ", ")))
	}
	st := loadState()
	st.Lang = n
	if err := saveState(st); err != nil {
		return "", err
	}
	i18n.SetLang(n)
	return n, nil
}

// applyLang 按「配置文件 > 环境 > 系统 Locale > 英文」的顺序确定语言。
func applyLang(st State) {
	if i18n.Pinned() {
		return
	}
	if n := i18n.Normalize(st.Lang); n != "" {
		i18n.SetLang(n)
		return
	}
	i18n.SetLang(i18n.DetectEnvironment())
}

func appDir() string {
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "Library", "Application Support", "PMI")
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "PMI")
	}
	return filepath.Join(os.TempDir(), "PMI")
}

func ensureDir() error { return os.MkdirAll(appDir(), 0o755) }

func nodesPath() string    { return filepath.Join(appDir(), "nodes.json") }
func statePath() string    { return filepath.Join(appDir(), "state.json") }
func pidPath() string      { return filepath.Join(appDir(), "core.pid") }
func logPath() string      { return filepath.Join(appDir(), "core.log") }
func clashSubPath() string { return filepath.Join(appDir(), "clash-sub.yaml") }

func configPathFor(core string) string {
	switch core {
	case "singbox":
		return filepath.Join(appDir(), "singbox.json")
	case "xray":
		return filepath.Join(appDir(), "xray.json")
	default:
		return filepath.Join(appDir(), "mihomo.yaml")
	}
}

func configPath() string { return configPathFor(loadState().Core) }

func saveNodes(n []Proxy) error {
	if err := ensureDir(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(n, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(nodesPath(), b, 0o600)
}

func loadNodes() ([]Proxy, error) {
	b, err := os.ReadFile(nodesPath())
	if err != nil {
		return nil, errors.New(i18n.T("core.err.no_nodes"))
	}
	var n []Proxy
	if err := json.Unmarshal(b, &n); err != nil {
		return nil, fmt.Errorf(i18n.T("core.err.nodes_corrupt"), err)
	}
	if len(n) == 0 {
		return nil, errors.New(i18n.T("core.err.nodes_empty"))
	}
	return n, nil
}

func loadState() State {
	st := State{Core: "mihomo", Selected: map[string]string{}}
	b, err := os.ReadFile(statePath())
	if err == nil {
		_ = json.Unmarshal(b, &st)
	}
	applyLang(st)
	if st.Selected == nil {
		st.Selected = map[string]string{}
	}
	for _, c := range []string{"mihomo", "singbox", "xray"} {
		if st.Selected[c] == "" {
			st.Selected[c] = "AUTO"
		}
	}
	if st.Core == "" {
		st.Core = "mihomo"
	}
	switch st.Mode {
	case "rule", "global", "direct":
	default:
		st.Mode = "rule"
	}
	return st
}

func saveState(st State) error {
	if err := ensureDir(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(statePath(), b, 0o600)
}

// regen 依据 nodes + state 重新生成可支持的三份配置。
func regen() error {
	st := loadState()
	nodes, err := loadNodes()
	if err != nil {
		return err
	}
	if st.ClashSub {
		// mihomo 用订阅原始 YAML（里面可能有 openvpn/wireguard 这类统一模型不支持的协议），
		// 只重建 sing-box / Xray —— 它们用解析出来的子集。
		if len(nodes) == 0 {
			return nil
		}
		if j, e := EmitSingbox(nodes, st.Selected["singbox"], st.Mode); e == nil {
			if e := os.WriteFile(configPathFor("singbox"), j, 0o600); e != nil {
				return e
			}
		}
		if j, e := EmitXray(nodes, st.Selected["xray"], st.Mode); e == nil {
			if e := os.WriteFile(configPathFor("xray"), j, 0o600); e != nil {
				return e
			}
		}
		return nil
	}
	if y, err := EmitMihomo(nodes, st.Mode); err == nil {
		if err := os.WriteFile(configPathFor("mihomo"), []byte(y), 0o600); err != nil {
			return err
		}
	} else {
		// 生成失败就把旧配置删掉：否则切换内核后可能静默启动上一份（已过期的）配置
		_ = os.Remove(configPathFor("mihomo"))
		if st.Core == "mihomo" {
			return err
		}
	}
	if j, err := EmitSingbox(nodes, st.Selected["singbox"], st.Mode); err == nil {
		if err := os.WriteFile(configPathFor("singbox"), j, 0o600); err != nil {
			return err
		}
	} else {
		_ = os.Remove(configPathFor("singbox"))
		if st.Core == "singbox" {
			return err
		}
	}
	if j, err := EmitXray(nodes, st.Selected["xray"], st.Mode); err == nil {
		if err := os.WriteFile(configPathFor("xray"), j, 0o600); err != nil {
			return err
		}
	} else {
		_ = os.Remove(configPathFor("xray"))
		if st.Core == "xray" {
			return err
		}
	}
	return nil
}

// coreBin 找内核二进制：先看程序同目录（dmg 里就是并排放的），再看 PATH。
func coreBin(core string) (string, error) {
	name := map[string]string{"mihomo": "mihomo", "singbox": "sing-box", "xray": "xray"}[core]
	if name == "" {
		return "", fmt.Errorf("未知内核 %q（可选 mihomo / singbox / xray）", core)
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		// 同目录（dmg/portable 布局）：macOS 的 .app 里内核放 Resources/bin
		for _, cand := range []string{
			filepath.Join(dir, name),
			filepath.Join(dir, "..", "Resources", "bin", name),
			filepath.Join(dir, "bin", name),
		} {
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				return cand, nil
			}
		}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		cand := filepath.Join(dir, name)
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand, nil
		}
	}
	return "", fmt.Errorf("找不到内核 %s，确认它和 pmi 放在同一目录，或已加入 PATH", name)
}
