package pmi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TUN 是 up 时改写配置实现的：这里断言 sing-box 的改写结果结构正确，
// 避免出现「UI 说支持 TUN，配置里其实没有 tun 入站」的情况。
func TestEnableSingboxTun(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "singbox.json")
	base := map[string]any{
		"inbounds": []any{map[string]any{"type": "socks", "tag": "socks-in"}},
		"route":    map[string]any{"final": "PROXY"},
	}
	b, _ := json.Marshal(base)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := enableSingboxTun(p); err != nil {
		t.Fatalf("enableSingboxTun: %v", err)
	}
	raw, _ := os.ReadFile(p)
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("TUN 改写后不是合法 JSON: %v", err)
	}
	var tunIn map[string]any
	inbounds, _ := cfg["inbounds"].([]any)
	for _, in := range inbounds {
		if m, ok := in.(map[string]any); ok && m["type"] == "tun" {
			tunIn = m
		}
	}
	if tunIn == nil {
		t.Fatal("没有写入 tun 入站")
	}
	if tunIn["auto_route"] != true || tunIn["strict_route"] != true {
		t.Fatalf("tun 入站缺少 auto_route/strict_route: %v", tunIn)
	}
	if tunIn["address"] == nil {
		t.Fatal("tun 入站缺少 address")
	}
	// 幂等：再跑一次不应该出现两个 tun 入站
	if err := enableSingboxTun(p); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(p)
	cfg = map[string]any{}
	_ = json.Unmarshal(raw, &cfg)
	n := 0
	for _, in := range cfg["inbounds"].([]any) {
		if m, ok := in.(map[string]any); ok && m["type"] == "tun" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("tun 入站重复，数量=%d", n)
	}
}
