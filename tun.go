package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// enableMihomoTun 在 mihomo 配置里插入 tun 段（幂等：先删旧的 tun 块再追加）。
func enableMihomoTun(cfgPath string) error {
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	var out []string
	skipping := false
	for _, l := range lines {
		if strings.HasPrefix(l, "tun:") {
			skipping = true
			continue
		}
		if skipping {
			// tun 块内的缩进行一并丢弃
			if strings.HasPrefix(l, "  ") || strings.HasPrefix(l, "\t") || strings.TrimSpace(l) == "" {
				continue
			}
			skipping = false
		}
		out = append(out, l)
	}
	out = append(out, "tun:", "  enable: true", "  stack: gvisor",
		"  dns-hijack:", "    - any:53", "  auto-route: true", "  auto-detect-interface: true")
	return os.WriteFile(cfgPath, []byte(strings.Join(out, "\n")), 0o600)
}

// enableSingboxTun 往 sing-box 配置里加 tun 入站（幂等）。
func enableSingboxTun(cfgPath string) error {
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		return err
	}
	var cfg map[string]any
	if err := json.Unmarshal(b, &cfg); err != nil {
		return fmt.Errorf("sing-box 配置不是 JSON: %w", err)
	}
	inbounds, _ := cfg["inbounds"].([]any)
	var keep []any
	for _, in := range inbounds {
		if m, ok := in.(map[string]any); ok && m["type"] == "tun" {
			continue
		}
		keep = append(keep, in)
	}
	keep = append([]any{map[string]any{
		"type": "tun", "tag": "tun-in",
		"address":      []string{"172.19.0.1/30", "fdfe:dcba:9876::1/126"},
		"mtu":          9000,
		"auto_route":   true,
		"strict_route": true,
		// 不写 stack：sing-box 1.15 起该字段被弃用（用内置 TCP/IP 栈）
	}}, keep...)
	cfg["inbounds"] = keep
	if route, ok := cfg["route"].(map[string]any); ok {
		route["auto_detect_interface"] = true
	}
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(cfgPath, out, 0o600)
}
