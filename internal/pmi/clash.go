package pmi

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Clash 订阅解析：把 Clash/mihomo YAML 里的 proxies 转成统一的 Proxy 模型。
//
// 为什么需要它：很多「家宽/落地」订阅只发 Clash YAML，PMI 原先只会整份转交 mihomo，
// 于是节点列表、节点选择、以及 sing-box / Xray 配置全部失效（表现为「内核无法切换」）。
// 这里解析出各内核都认识的协议，剩下的类型（openvpn / wireguard / socks5 …）只提示，仍由
// mihomo 用原始 YAML 处理。

// ClashParseResult 是解析结果的统计。
type ClashParseResult struct {
	Nodes        []Proxy
	SkippedTypes map[string]int // 内核无关模型不支持的协议 → 数量（只有 mihomo 能用）
	Total        int
}

// ParseClash 解析 Clash YAML 订阅正文。
func ParseClash(body []byte) (ClashParseResult, error) {
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(body, &doc); err != nil {
		return ClashParseResult{}, fmt.Errorf("Clash YAML 解析失败: %w", err)
	}
	if len(doc.Proxies) == 0 {
		return ClashParseResult{}, errors.New("Clash YAML 里没有 proxies")
	}
	res := ClashParseResult{SkippedTypes: map[string]int{}, Total: len(doc.Proxies)}
	for _, m := range doc.Proxies {
		p, ok := clashProxy(m)
		if !ok {
			res.SkippedTypes[str(m["type"])]++
			continue
		}
		res.Nodes = append(res.Nodes, p)
	}
	ensureUniqueNames(res.Nodes)
	return res, nil
}

func clashProxy(m map[string]any) (Proxy, bool) {
	typ := strings.ToLower(str(m["type"]))
	p := Proxy{
		Name:   str(m["name"]),
		Type:   typ,
		Server: str(m["server"]),
		Port:   atoi(m["port"]),
		UUID:   str(m["uuid"]),
	}
	switch typ {
	case "ss", "shadowsocks":
		p.Type = "ss"
		p.Method = firstStr(m["cipher"], m["method"])
		p.Password = str(m["password"])
	case "vmess":
		p.Password = ""
		p.Method = firstStr(m["cipher"], m["security"])
		p.AlterID = atoi(firstAny(m["alterId"], m["alter-id"]))
	case "vless", "trojan", "hysteria2", "tuic":
		p.Password = str(m["password"])
	default:
		return Proxy{}, false
	}
	if p.Server == "" || p.Port == 0 {
		return Proxy{}, false
	}

	p.TLS = toBool(m["tls"]) || typ == "trojan" || typ == "hysteria2" || typ == "tuic"
	p.SNI = firstStr(m["servername"], m["sni"], m["peer"])
	p.Insecure = toBool(firstAny(m["skip-cert-verify"], m["skip-cert-verify"]))
	p.Fingerprint = str(m["client-fingerprint"])
	p.Flow = str(m["flow"])
	p.ALPN = strList(m["alpn"])
	p.Network = strings.ToLower(str(m["network"]))
	p.CongestionControl = firstStr(m["congestion-controller"], m["congestion_control"])
	p.UDPRelayMode = str(m["udp-relay-mode"])
	p.Obfs = str(m["obfs"])
	p.ObfsPassword = str(m["obfs-password"])

	// ws / grpc 传输层
	if ws, ok := m["ws-opts"].(map[string]any); ok {
		p.WSPath = str(ws["path"])
		if h, ok := ws["headers"].(map[string]any); ok {
			p.WSHost = firstStr(h["Host"], h["host"])
		}
	}
	if g, ok := m["grpc-opts"].(map[string]any); ok {
		p.GRPCService = firstStr(g["grpc-service-name"], g["serviceName"])
		if p.Network == "" {
			p.Network = "grpc"
		}
	}
	// REALITY
	if r, ok := m["reality-opts"].(map[string]any); ok {
		p.Reality = true
		p.PublicKey = firstStr(r["public-key"], r["public_key"])
		p.ShortID = firstStr(r["short-id"], r["short_id"])
		if p.Fingerprint == "" {
			p.Fingerprint = "chrome"
		}
	}
	return p, true
}

// ClashOnlyTypes 把「只有 mihomo 认识」的类型汇总成一行提示。
func (r ClashParseResult) ClashOnlyTypes() string {
	if len(r.SkippedTypes) == 0 {
		return ""
	}
	keys := make([]string, 0, len(r.SkippedTypes))
	for k := range r.SkippedTypes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s×%d", k, r.SkippedTypes[k]))
	}
	return strings.Join(parts, ", ")
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	}
	return fmt.Sprintf("%v", v)
}

func firstStr(vals ...any) string {
	for _, v := range vals {
		if s := str(v); s != "" {
			return s
		}
	}
	return ""
}

func firstAny(vals ...any) any {
	for _, v := range vals {
		if v != nil {
			return v
		}
	}
	return nil
}

func atoi(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	}
	return 0
}

func toBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		b, _ := strconv.ParseBool(x)
		return b
	}
	return false
}

func strList(v any) []string {
	list, ok := v.([]any)
	if !ok {
		if s := str(v); s != "" {
			return strings.Split(s, ",")
		}
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s := str(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}
