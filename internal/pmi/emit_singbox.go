package pmi

import (
	"encoding/json"
	"fmt"
)

// ---------- sing-box ----------

// EmitSingbox 生成 sing-box 配置（JSON）。selected 决定 selector 默认项。
func EmitSingbox(proxies []Proxy, selected, mode string) ([]byte, error) {
	var outbounds []any
	var tags []string

	for _, p := range proxies {
		ob, ok := singboxOutbound(p)
		if !ok {
			fmt.Printf("  ! sing-box 跳过不支持的节点 %s(%s)\n", p.Name, p.Type)
			continue
		}
		outbounds = append(outbounds, ob)
		tags = append(tags, p.Name)
	}
	if len(tags) == 0 {
		return nil, fmt.Errorf("sing-box: 没有可用的节点")
	}

	selDefault := "AUTO"
	if selected == "AUTO" || selected == "DIRECT" || containsStr(tags, selected) {
		selDefault = selected
	}
	selector := map[string]any{
		"type": "selector", "tag": "PROXY", "default": selDefault,
		"outbounds": append([]string{"AUTO", "direct"}, tags...),
	}
	auto := map[string]any{
		"type": "urltest", "tag": "AUTO", "outbounds": tags,
		"url": "http://www.gstatic.com/generate_204", "interval": "5m", "tolerance": 50,
	}
	all := append([]any{selector, auto}, outbounds...)
	all = append(all, map[string]any{"type": "direct", "tag": "direct"})

	cfg := map[string]any{
		"log": map[string]any{"level": "info", "timestamp": true},
		// sing-box 1.12 起旧 DNS 写法（address 字段）被弃用、1.14 移除，这里直接用新格式
		// DNS：只用本地解析器（223.5.5.5）。
		// 关键点：走代理的域名不需要本地解析——VLESS/VMess/Trojan 把域名原样交给服务端解析，
		// 所以这里不会拿到污染结果；只有「直连」的目标才需要本地解析，那正是我们想要的国内 IP。
		// （DNS 规则里引用 route.rule_set 会被 sing-box 拒绝：dns rule[0]: rule-set not found）
		"dns": map[string]any{
			"servers": []any{
				map[string]any{"type": "udp", "tag": "dns-local", "server": "223.5.5.5"},
			},
			"final":    "dns-local",
			"strategy": "prefer_ipv4",
		},
		"inbounds": []any{
			map[string]any{"type": "socks", "tag": "socks-in", "listen": "127.0.0.1", "listen_port": socksPort},
			map[string]any{"type": "http", "tag": "http-in", "listen": "127.0.0.1", "listen_port": httpPort},
		},
		"outbounds": all,
		"route": map[string]any{
			// 用远程 rule_set 而不是旧版内置 geoip：sing-box 1.11 之后内置 geo 库已被移除。
			// 域名型 geosite-cn 是主力（实测可靠命中），geoip-cn 只兜底"目标直接给 IP"的情况。
			"rule_set": []any{
				map[string]any{
					"type": "remote", "tag": "geosite-cn", "format": "binary",
					"url":             "https://raw.githubusercontent.com/SagerNet/sing-geosite/rule-set/geosite-cn.srs",
					"download_detour": "direct",
				},
				map[string]any{
					"type": "remote", "tag": "geoip-cn", "format": "binary",
					"url":             "https://raw.githubusercontent.com/SagerNet/sing-geoip/rule-set/geoip-cn.srs",
					"download_detour": "direct",
				},
			},
			"rules": singboxRules(mode),
			"final": singboxFinal(mode), "auto_detect_interface": true,
			// sing-box 1.12+ 要求显式指定解析域名的 DNS（否则 deprecation 直接 FATAL）
			"default_domain_resolver": "dns-local",
		},
	}
	return json.MarshalIndent(cfg, "", "  ")
}

func singboxOutbound(p Proxy) (any, bool) {
	ob := map[string]any{"tag": p.Name, "server": p.Server, "server_port": p.Port}

	transport := func() {
		switch p.Network {
		case "ws", "httpupgrade":
			t := map[string]any{"type": "ws", "path": defaultStr(p.WSPath, "/")}
			if p.WSHost != "" {
				t["headers"] = map[string]any{"Host": p.WSHost}
			}
			ob["transport"] = t
		case "grpc":
			ob["transport"] = map[string]any{"type": "grpc", "service_name": p.GRPCService}
		}
	}
	tls := func() {
		t := map[string]any{"enabled": true, "insecure": p.Insecure}
		if p.SNI != "" {
			t["server_name"] = p.SNI
		}
		if len(p.ALPN) > 0 {
			t["alpn"] = p.ALPN
		}
		if p.Fingerprint != "" {
			t["utls"] = map[string]any{"enabled": true, "fingerprint": p.Fingerprint}
		}
		if p.Reality {
			t["reality"] = map[string]any{"enabled": true, "public_key": p.PublicKey, "short_id": p.ShortID}
		}
		ob["tls"] = t
	}

	switch p.Type {
	case "vless":
		ob["type"] = "vless"
		ob["uuid"] = p.UUID
		if p.Flow != "" {
			ob["flow"] = p.Flow
		}
		if p.TLS {
			tls()
		}
		transport()
	case "vmess":
		ob["type"] = "vmess"
		ob["uuid"] = p.UUID
		ob["security"] = defaultStr(p.Method, "auto")
		ob["alter_id"] = p.AlterID
		if p.TLS {
			tls()
		}
		transport()
	case "trojan":
		ob["type"] = "trojan"
		ob["password"] = p.Password
		tls()
		transport()
	case "ss":
		ob["type"] = "shadowsocks"
		ob["method"] = p.Method
		ob["password"] = p.Password
	case "hysteria2":
		ob["type"] = "hysteria2"
		ob["password"] = p.Password
		tls()
		if p.Obfs != "" {
			ob["obfs"] = map[string]any{"type": p.Obfs, "password": p.ObfsPassword}
		}
	case "tuic":
		ob["type"] = "tuic"
		ob["uuid"] = p.UUID
		ob["password"] = p.Password
		ob["congestion_control"] = defaultStr(p.CongestionControl, "bbr")
		ob["udp_relay_mode"] = defaultStr(p.UDPRelayMode, "native")
		tls()
	default:
		return nil, false
	}
	return ob, true
}

// singboxRules / singboxFinal：rule 模式下国内直连，global 全走代理，direct 全直连。
func singboxRules(mode string) []any {
	// 不用 resolve 动作：它会用 default_domain_resolver 解析所有域名，
	// 对国外域名等于拿国内 DNS 的污染结果。改为域名规则集判定，IP 规则只处理 IP 形态的目标。
	rules := []any{
		map[string]any{"action": "sniff"},
		map[string]any{"ip_is_private": true, "outbound": "direct"},
	}
	if mode == "rule" {
		rules = append(rules,
			map[string]any{"rule_set": []string{"geosite-cn"}, "outbound": "direct"},
			map[string]any{"rule_set": []string{"geoip-cn"}, "outbound": "direct"},
		)
	}
	return rules
}

func singboxFinal(mode string) string {
	if mode == "direct" {
		return "direct"
	}
	return "PROXY"
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
