package pmi

import (
	"os"
	"testing"
)

// Clash 订阅必须能解析成统一模型，否则节点列表与 sing-box / Xray 全部失效。
func TestParseClash(t *testing.T) {
	b, err := os.ReadFile("testdata/clash.yaml")
	if err != nil {
		t.Fatal(err)
	}
	res, err := ParseClash(b)
	if err != nil {
		t.Fatalf("ParseClash: %v", err)
	}
	if res.Total != 8 {
		t.Fatalf("Total 应为 8，得到 %d", res.Total)
	}
	if res.SkippedTypes["openvpn"] != 1 {
		t.Fatalf("openvpn 应被标记为 mihomo 独有，得到 %v", res.SkippedTypes)
	}
	byName := map[string]Proxy{}
	for _, n := range res.Nodes {
		byName[n.Name] = n
	}
	if len(res.Nodes) != 7 {
		t.Fatalf("应解析出 7 个可转换节点，得到 %d（%v）", len(res.Nodes), byName)
	}

	if p := byName["VL-REALITY"]; !p.Reality || p.PublicKey == "" || p.ShortID != "1a2b" ||
		p.Fingerprint != "chrome" || p.Flow != "xtls-rprx-vision" || p.SNI != "www.microsoft.com" {
		t.Fatalf("VL-REALITY 字段不正确: %+v", p)
	}
	if p := byName["VL-WS"]; p.Network != "ws" || p.WSPath != "/ws" || p.WSHost != "cdn.example.com" {
		t.Fatalf("VL-WS 传输层不正确: %+v", p)
	}
	if p := byName["VM-WS"]; p.Type != "vmess" || p.Method != "auto" || p.WSPath != "/vm" {
		t.Fatalf("VM-WS 不正确: %+v", p)
	}
	if p := byName["TJ-GRPC"]; p.Type != "trojan" || p.GRPCService != "gun" || !p.TLS {
		t.Fatalf("TJ-GRPC 不正确: %+v", p)
	}
	if p := byName["SS-NODE"]; p.Type != "ss" || p.Method != "chacha20-ietf-poly1305" || p.Password != "sspass" {
		t.Fatalf("SS-NODE 不正确: %+v", p)
	}
	if p := byName["HY2-NODE"]; p.Type != "hysteria2" || !p.Insecure {
		t.Fatalf("HY2-NODE 不正确: %+v", p)
	}
	if p := byName["TUIC-NODE"]; p.Type != "tuic" || p.CongestionControl != "bbr" || len(p.ALPN) != 1 {
		t.Fatalf("TUIC-NODE 不正确: %+v", p)
	}

	// 解析结果必须能喂给三个 emitter
	if _, err := EmitMihomo(res.Nodes, "rule"); err != nil {
		t.Fatalf("EmitMihomo: %v", err)
	}
	if _, err := EmitSingbox(res.Nodes, "AUTO", "rule"); err != nil {
		t.Fatalf("EmitSingbox: %v", err)
	}
	if _, err := EmitXray(res.Nodes, "", "rule"); err != nil {
		t.Fatalf("EmitXray: %v", err)
	}
}
