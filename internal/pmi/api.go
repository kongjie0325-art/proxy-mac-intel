package pmi

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kongjie0325-art/proxy-mac-intel/internal/i18n"
)

// 本文件是给 GUI 用的统一入口：CLI 的 cmd* 都直接 print，
// GUI 需要结构化返回值，所以这里提供一层薄封装。

func writeFile0600(p string, b []byte) error {
	if err := ensureDir(); err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

func readFileIfExists(p string) ([]byte, error) { return os.ReadFile(p) }

// StatusView 是面板要展示的全部状态。
type StatusView struct {
	Version        string            `json:"version"`
	Core           string            `json:"core"`
	Mode           string            `json:"mode"`
	Tun            bool              `json:"tun"`
	Running        bool              `json:"running"`
	SysProxy       bool              `json:"sys_proxy"`
	SysProxyDetail string            `json:"sys_proxy_detail"`
	NodeCount      int               `json:"node_count"`
	Selected       map[string]string `json:"selected"`
	CurrentNode    string            `json:"current_node"`
	ClashSub       bool              `json:"clash_sub"`
	Dir            string            `json:"dir"`
	CanTun         bool              `json:"can_tun"`
	Platform       string            `json:"platform"`
	SocksPort      int               `json:"socks_port"`
	HTTPPort       int               `json:"http_port"`
	APIPort        int               `json:"api_port"`
	Lang           string            `json:"lang"`
}

// Snapshot 汇总当前状态；任何单项失败都不应让整个面板报错。
func Snapshot() StatusView {
	st := loadState()
	v := StatusView{
		Version: version, Core: st.Core, Mode: st.Mode, Tun: st.Tun,
		Selected: st.Selected, ClashSub: st.ClashSub, Dir: appDir(),
		CanTun: st.Core != "xray", Platform: goos(),
		SocksPort: socksPort, HTTPPort: httpPort, APIPort: apiPort,
		Lang: i18n.Lang(),
	}
	v.Running = portOpen("127.0.0.1", socksPort)
	if n, err := loadNodes(); err == nil {
		v.NodeCount = len(n)
	}
	v.CurrentNode = st.Selected[st.Core]
	if v.Running && st.Core == "mihomo" && !st.ClashSub {
		if sel, err := mihomoSelected(); err == nil && sel != "" {
			v.CurrentNode = sel
		}
	}
	v.SysProxy, v.SysProxyDetail = systemProxyState()
	return v
}

// NodeView 是给面板看的脱敏节点信息：不含 UUID / 密码等凭据。
type NodeView struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Server string `json:"server"`
	Port   int    `json:"port"`
}

// ListNodes 返回脱敏节点列表（GUI 用）。
func ListNodes() ([]NodeView, error) {
	nodes, err := loadNodes()
	if err != nil {
		return nil, err
	}
	out := make([]NodeView, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, NodeView{Name: n.Name, Type: n.Type, Server: n.Server, Port: n.Port})
	}
	return out, nil
}

// ApplyText 把一段文本（订阅内容 / 分享链接列表 / Clash YAML）导入并重建三份配置。
// 返回节点数；Clash 订阅返回解析出的可转换节点数（0 = 只有 mihomo 能跑）。
func ApplyText(text string) (int, error) {
	body := []byte(strings.TrimSpace(text))
	if len(body) == 0 {
		return 0, fmt.Errorf("%s", i18n.T("api.err.empty"))
	}
	st := loadState()
	if looksLikeClash(body) {
		if err := writeFile0600(clashSubPath(), body); err != nil {
			return 0, err
		}
		// 仍然保留原始 YAML 给 mihomo（mihomo 能吃的协议比统一模型多，如 openvpn/wireguard），
		// 但同时也解析出统一下模型：节点列表、节点选择、以及 sing-box / Xray 配置都要用它。
		res, perr := ParseClash(body)
		st.ClashSub = true
		if perr != nil || len(res.Nodes) == 0 {
			st.Core = "mihomo"
			if err := saveState(st); err != nil {
				return 0, err
			}
			if err := writeFile0600(configPathFor("mihomo"), body); err != nil {
				return 0, err
			}
			if perr != nil {
				return 0, fmt.Errorf("%s (%v)", i18n.T("api.err.clash_parse_fail"), perr)
			}
			return 0, nil // 一个可转换的节点都没有：只能用 mihomo 原样跑
		}
		if err := saveNodes(res.Nodes); err != nil {
			return 0, err
		}
		if err := saveState(st); err != nil {
			return 0, err
		}
		if err := writeFile0600(configPathFor("mihomo"), body); err != nil {
			return 0, err
		}
		// 另外两个内核用解析出来的子集
		if err := regen(); err != nil {
			return len(res.Nodes), err
		}
		return len(res.Nodes), nil
	}
	nodes, err := ParseSubscription(body)
	if err != nil {
		return 0, fmt.Errorf(i18n.T("api.err.parse_fail"), err)
	}
	st.ClashSub = false
	if err := saveNodes(nodes); err != nil {
		return 0, err
	}
	if err := saveState(st); err != nil {
		return 0, err
	}
	if err := regen(); err != nil {
		return len(nodes), err
	}
	return len(nodes), nil
}

// ApplySource 支持 URL 或本地文件路径。
func ApplySource(src string) (int, error) {
	body, _, err := readSource(src)
	if err != nil {
		return 0, err
	}
	return ApplyText(string(body))
}

// ApplyClipboard 读系统剪切板并导入。
func ApplyClipboard() (int, string, error) {
	text, err := ReadClipboard()
	if err != nil {
		return 0, "", err
	}
	n, err := ApplyText(text)
	preview := text
	if len(preview) > 120 {
		preview = preview[:120] + "…"
	}
	return n, preview, err
}

// ApplyQRImage 识别二维码图片（扫码导入）并导入。
func ApplyQRImage(img []byte) (int, string, error) {
	text, err := DecodeQRImage(img)
	if err != nil {
		return 0, "", err
	}
	n, err := ApplyText(text)
	return n, text, err
}

// SetCore 切换内核；正在运行时自动重启，保证"点一下就是换内核"。
func SetCore(core string) error {
	switch core {
	case "mihomo", "singbox", "xray":
	default:
		return fmt.Errorf("%s", i18n.T("api.err.core_invalid"))
	}
	st := loadState()
	if st.ClashSub && core != "mihomo" {
		// Clash 订阅只要解析出了统一模型里的节点，就允许切内核（用那个子集）
		nodes, _ := loadNodes()
		if len(nodes) == 0 {
			return fmt.Errorf("%s", i18n.T("api.err.clash_requires_mihomo"))
		}
	}
	wasRunning := portOpen("127.0.0.1", socksPort)
	st.Core = core
	if core == "xray" {
		st.Tun = false
	}
	if err := saveState(st); err != nil {
		return err
	}
	if err := regen(); err != nil {
		return err
	}
	if wasRunning {
		return cmdUp(st.Tun)
	}
	return nil
}

// SetMode 切换 rule / global / direct。
func SetMode(mode string) error {
	switch mode {
	case "rule", "global", "direct":
	default:
		return fmt.Errorf("%s", i18n.T("api.err.mode_invalid"))
	}
	st := loadState()
	wasRunning := portOpen("127.0.0.1", socksPort)
	st.Mode = mode
	if err := saveState(st); err != nil {
		return err
	}
	if err := regen(); err != nil {
		return err
	}
	if wasRunning {
		return cmdUp(st.Tun)
	}
	return nil
}

// SetNode 选节点；运行中自动重启生效。
func SetNode(name string) error {
	st := loadState()
	if st.ClashSub && st.Core == "mihomo" {
		// mihomo 吃原始 YAML，节点由订阅里的 proxy-groups 决定，这里改不了
		return fmt.Errorf("%s", i18n.T("api.err.clash_groups"))
	}
	nodes, err := loadNodes()
	if err != nil {
		return err
	}
	ok := name == "AUTO" || name == "DIRECT"
	for _, n := range nodes {
		if n.Name == name {
			ok = true
			break
		}
	}
	if !ok {
		return fmt.Errorf(i18n.T("api.err.no_node"), name)
	}
	wasRunning := portOpen("127.0.0.1", socksPort)
	st.Selected[st.Core] = name
	if err := saveState(st); err != nil {
		return err
	}
	if err := regen(); err != nil {
		return err
	}
	if wasRunning {
		return cmdUp(st.Tun)
	}
	return nil
}

// Up 启动内核（tun=true 时先改配置再起，需要 root/管理员）。
func Up(tun bool) error {
	st := loadState()
	if tun && st.Core == "xray" {
		return fmt.Errorf("%s", i18n.T("api.err.xray_no_tun"))
	}
	if err := regen(); err != nil {
		return err
	}
	return cmdUp(tun)
}

// Down 停止内核并撤销系统代理。
func Down() error { return cmdDown() }

// TestAll 逐节点测延迟（仅 mihomo 支持）。
func TestAll() (map[string]int, error) {
	st := loadState()
	if st.Core != "mihomo" || st.ClashSub {
		return nil, fmt.Errorf("%s", i18n.T("api.err.test_unsupported"))
	}
	if !portOpen("127.0.0.1", apiPort) {
		return nil, fmt.Errorf("%s", i18n.T("api.err.test_not_running"))
	}
	nodes, err := loadNodes()
	if err != nil {
		return nil, err
	}
	out := make(map[string]int, len(nodes))
	for _, n := range nodes {
		d, err := mihomoDelay(n.Name)
		if err != nil {
			out[n.Name] = -1
			continue
		}
		out[n.Name] = d
	}
	return out, nil
}

// LogText 返回内核日志尾部，供面板显示。
func LogText(lines int) string {
	b, err := os.ReadFile(logPath())
	if err != nil {
		return ""
	}
	s := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(s) > lines {
		s = s[len(s)-lines:]
	}
	return strings.Join(s, "\n")
}

// ConfigPath 当前内核配置路径（面板显示用）。
func ConfigPath() string { return configPathFor(loadState().Core) }

// AppDir 数据目录。
func AppDir() string { return appDir() }

// SupportedCores 返回当前可用内核（Clash 订阅只有 mihomo）。
func SupportedCores() []string {
	if loadState().ClashSub {
		return []string{"mihomo"}
	}
	return []string{"mihomo", "singbox", "xray"}
}

func goos() string { return runtime.GOOS }

// BackupPath 本地导出备份（不加密外传时用），返回文件路径。
func BackupPath() string {
	return filepath.Join(appDir(), fmt.Sprintf("pmi-backup-%s.pmib", time.Now().Format("20060102-150405")))
}
