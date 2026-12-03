package pmi

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func fixtures() []string {
	vmess := map[string]any{
		"v": "2", "ps": "VMess-WS", "add": "vm.example.com", "port": "443", "id": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		"aid": "0", "scy": "auto", "net": "ws", "host": "vm.example.com", "path": "/vm", "tls": "tls", "sni": "vm.example.com",
	}
	vmessJSON, _ := json.Marshal(vmess)
	ssCred := base64.StdEncoding.EncodeToString([]byte("chacha20-ietf-poly1305:secretpass"))

	return []string{
		"vless://11111111-2222-3333-4444-555555555555@1.2.3.4:443?encryption=none&security=reality&sni=www.microsoft.com&fp=chrome&pbk=jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0&sid=1a2b&type=tcp&flow=xtls-rprx-vision#Reality-TCP",
		"vless://11111111-2222-3333-4444-555555555555@ws.example.com:443?encryption=none&security=tls&sni=ws.example.com&type=ws&path=%2Fws&host=cdn.example.com#VLESS-WS",
		"vless://11111111-2222-3333-4444-555555555555@grpc.example.com:443?encryption=none&security=tls&sni=grpc.example.com&type=grpc&serviceName=gun#VLESS-gRPC",
		"vmess://" + base64.StdEncoding.EncodeToString(vmessJSON),
		"trojan://trojanpass@tj.example.com:443?sni=tj.example.com&type=ws&path=%2Ftj#Trojan-WS",
		"ss://" + ssCred + "@ss.example.com:8388#SS-Node",
		"hysteria2://hy2pass@hy.example.com:443?sni=hy.example.com&insecure=1#Hy2-Node",
		"tuic://11111111-2222-3333-4444-555555555555:tuicpass@tuic.example.com:443?sni=tuic.example.com&alpn=h3&congestion_control=bbr#TUIC-Node",
	}
}

func TestParseAllProtocols(t *testing.T) {
	body := []byte(strings.Join(fixtures(), "\n"))
	nodes, err := ParseSubscription(body)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(nodes) != 8 {
		t.Fatalf("期望 8 个节点，实际 %d", len(nodes))
	}
	want := map[string]string{
		"Reality-TCP": "vless", "VLESS-WS": "vless", "VLESS-gRPC": "vless",
		"VMess-WS": "vmess", "Trojan-WS": "trojan", "SS-Node": "ss",
		"Hy2-Node": "hysteria2", "TUIC-Node": "tuic",
	}
	for _, n := range nodes {
		if w, ok := want[n.Name]; !ok {
			t.Errorf("多出来的节点 %q (%s)", n.Name, n.Type)
		} else if w != n.Type {
			t.Errorf("节点 %q 类型期望 %s，实际 %s", n.Name, w, n.Type)
		}
	}
	// reality 关键字段
	for _, n := range nodes {
		if n.Name != "Reality-TCP" {
			continue
		}
		if !n.Reality || !n.TLS || n.PublicKey == "" || n.ShortID != "1a2b" || n.Flow != "xtls-rprx-vision" {
			t.Errorf("reality 字段解析不对: %+v", n)
		}
	}
}

func TestParseBase64Subscription(t *testing.T) {
	plain := strings.Join(fixtures(), "\n")
	wrapped := base64.StdEncoding.EncodeToString([]byte(plain))
	nodes, err := ParseSubscription([]byte(wrapped))
	if err != nil {
		t.Fatalf("base64 订阅解析失败: %v", err)
	}
	if len(nodes) != 8 {
		t.Fatalf("期望 8 个节点，实际 %d", len(nodes))
	}
}

func TestEmitMihomoValid(t *testing.T) {
	nodes, _ := ParseSubscription([]byte(strings.Join(fixtures(), "\n")))
	out, err := EmitMihomo(nodes, "rule")
	if err != nil {
		t.Fatalf("EmitMihomo: %v", err)
	}
	for _, want := range []string{"socks-port: 7890", "port: 7891", "proxy-groups:", "reality-opts:", "public-key:", "MATCH,PROXY"} {
		if !strings.Contains(out, want) {
			t.Errorf("mihomo 配置缺少 %q", want)
		}
	}
	writeTemp(t, "mihomo.yaml", out)
}

func TestEmitSingboxValid(t *testing.T) {
	nodes, _ := ParseSubscription([]byte(strings.Join(fixtures(), "\n")))
	out, err := EmitSingbox(nodes, "AUTO", "rule")
	if err != nil {
		t.Fatalf("EmitSingbox: %v", err)
	}
	var v map[string]any
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatalf("sing-box 配置不是合法 JSON: %v", err)
	}
	if _, ok := v["outbounds"]; !ok {
		t.Error("sing-box 配置缺 outbounds")
	}
	writeTemp(t, "singbox.json", string(out))
}

func TestEmitXrayValid(t *testing.T) {
	nodes, _ := ParseSubscription([]byte(strings.Join(fixtures(), "\n")))
	out, err := EmitXray(nodes, "", "rule")
	if err != nil {
		t.Fatalf("EmitXray: %v", err)
	}
	var v map[string]any
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatalf("Xray 配置不是合法 JSON: %v", err)
	}
	writeTemp(t, "xray.json", string(out))
}

func writeTemp(t *testing.T, name, content string) {
	dir := os.Getenv("PMI_TEST_OUT")
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(dir+"/"+name, []byte(content), 0o644); err != nil {
		t.Fatalf("写 %s 失败: %v", name, err)
	}
}
