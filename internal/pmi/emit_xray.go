package pmi

import (
	"encoding/json"
	"fmt"
)

// ---------- Xray ----------
// Xray 只支持 vless / vmess / trojan / shadowsocks，不支持 hysteria2 / tuic。
// 节点选择靠 routing 默认出口，`pmi use` 会重写配置里的默认 tag。

func xrayTag(i int, p Proxy) string { return fmt.Sprintf("p%02d", i) }

// EmitXray 生成 Xray 配置。selected 为选中的节点名（空 = 第一个）。
func EmitXray(proxies []Proxy, selected, mode string) ([]byte, error) {
	var outbounds []any
	defaultTag := ""
	var tags []string

	for i, p := range proxies {
		ob, ok := xrayOutbound(xrayTag(i, p), p)
		if !ok {
			fmt.Printf("  ! Xray 跳过不支持的节点 %s(%s)（Xray 无此协议）\n", p.Name, p.Type)
			continue
		}
		outbounds = append(outbounds, ob)
		tags = append(tags, p.Name)
		if defaultTag == "" {
			defaultTag = xrayTag(i, p)
		}
		if selected == p.Name {
			defaultTag = xrayTag(i, p)
		}
	}
	if defaultTag == "" {
		return nil, fmt.Errorf("Xray: 没有它支持的节点（vless/vmess/trojan/ss）")
	}

	outbounds = append(outbounds,
		map[string]any{"tag": "direct", "protocol": "freedom", "settings": map[string]any{"domainStrategy": "UseIP"}},
		map[string]any{"tag": "block", "protocol": "blackhole"},
	)

	cfg := map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []any{
			map[string]any{"tag": "socks-in", "port": socksPort, "listen": "127.0.0.1", "protocol": "socks",
				"settings": map[string]any{"udp": true, "auth": "noauth"}},
			map[string]any{"tag": "http-in", "port": httpPort, "listen": "127.0.0.1", "protocol": "http",
				"settings": map[string]any{}},
		},
		"outbounds": outbounds,
		"routing": map[string]any{
			"domainStrategy": "IPIfNonMatch",
			"rules":          xrayRules(mode),
			// 默认出口 = 选中的节点
			"balancers": []any{},
		},
		// Xray 的默认出口由 outbounds 顺序里的第一个非 direct/block 决定，这里再显式指定
	}
	// 通过 "routing.rules" 追加一条兜底规则显式指定出口，避免依赖顺序
	routing := cfg["routing"].(map[string]any)
	mainTag := defaultTag
	if mode == "direct" {
		mainTag = "direct"
	}
	routing["rules"] = append(routing["rules"].([]any),
		map[string]any{"type": "field", "network": "tcp,udp", "outboundTag": mainTag})
	delete(routing, "balancers")
	// Xray 需要 outbounds 里第一个作为默认；把选中的提到最前
	for i, ob := range outbounds {
		if m, ok := ob.(map[string]any); ok && m["tag"] == defaultTag && i != 0 {
			outbounds[0], outbounds[i] = outbounds[i], outbounds[0]
			break
		}
	}
	return json.MarshalIndent(cfg, "", "  ")
}

// xrayRules：rule 模式放行国内直连，global 只保留内网直连，direct 全直连。
func xrayRules(mode string) []any {
	rules := []any{map[string]any{"type": "field", "ip": []string{"geoip:private"}, "outboundTag": "direct"}}
	if mode == "rule" {
		rules = append(rules,
			map[string]any{"type": "field", "domain": []string{"geosite:cn"}, "outboundTag": "direct"},
			map[string]any{"type": "field", "ip": []string{"geoip:cn"}, "outboundTag": "direct"},
		)
	}
	return rules
}

func xrayOutbound(tag string, p Proxy) (any, bool) {
	ob := map[string]any{"tag": tag, "protocol": "", "settings": map[string]any{}}
	stream := map[string]any{}
	ss := func() map[string]any { return stream }

	tlsCfg := func() {
		stream["security"] = "tls"
		t := map[string]any{}
		if p.SNI != "" {
			t["serverName"] = p.SNI
		}
		if len(p.ALPN) > 0 {
			stream["alpn"] = p.ALPN
		}
		if p.Fingerprint != "" {
			t["fingerprint"] = p.Fingerprint
		}
		if p.Insecure {
			t["allowInsecure"] = true
		}
		stream["tlsSettings"] = t
	}
	transport := func() {
		switch p.Network {
		case "ws", "httpupgrade":
			ws := map[string]any{"path": defaultStr(p.WSPath, "/")}
			if p.WSHost != "" {
				ws["headers"] = map[string]any{"Host": p.WSHost}
			}
			stream["network"] = "ws"
			stream["wsSettings"] = ws
		case "grpc":
			stream["network"] = "grpc"
			stream["grpcSettings"] = map[string]any{"serviceName": p.GRPCService}
		default:
			stream["network"] = "tcp"
		}
	}

	switch p.Type {
	case "vless":
		user := map[string]any{"id": p.UUID, "encryption": "none"}
		if p.Flow != "" {
			user["flow"] = p.Flow
		}
		ob["protocol"] = "vless"
		ob["settings"] = map[string]any{"vnext": []any{
			map[string]any{"address": p.Server, "port": p.Port, "users": []any{user}},
		}}
		if p.Reality {
			stream["security"] = "reality"
			rs := map[string]any{"serverName": defaultStr(p.SNI, p.Server), "fingerprint": defaultStr(p.Fingerprint, "chrome"), "publicKey": p.PublicKey, "spiderX": "/"}
			if p.ShortID != "" {
				rs["shortId"] = p.ShortID
			}
			stream["realitySettings"] = rs
		} else if p.TLS {
			tlsCfg()
		}
		transport()
	case "vmess":
		ob["protocol"] = "vmess"
		ob["settings"] = map[string]any{"vnext": []any{
			map[string]any{"address": p.Server, "port": p.Port, "users": []any{map[string]any{
				"id": p.UUID, "alterId": p.AlterID, "security": defaultStr(p.Method, "auto"),
			}}},
		}}
		if p.TLS {
			tlsCfg()
		}
		transport()
	case "trojan":
		ob["protocol"] = "trojan"
		ob["settings"] = map[string]any{"servers": []any{
			map[string]any{"address": p.Server, "port": p.Port, "password": p.Password},
		}}
		tlsCfg()
		transport()
	case "ss":
		ob["protocol"] = "shadowsocks"
		ob["settings"] = map[string]any{"servers": []any{
			map[string]any{"address": p.Server, "port": p.Port, "method": p.Method, "password": p.Password},
		}}
		stream["network"] = "tcp"
	default:
		return nil, false
	}
	if len(stream) > 0 {
		ob["streamSettings"] = ss()
	}
	return ob, true
}
