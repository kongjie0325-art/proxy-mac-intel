package pmi

import "testing"

// 订阅里同名节点必须被改名，否则 mihomo/sing-box 会拒绝整份配置。
func TestEnsureUniqueNames(t *testing.T) {
	nodes := []Proxy{
		{Name: "US-SE-CDN-HY-8443", Type: "hysteria2"},
		{Name: "US-SE-CDN-HY-8443", Type: "hysteria2"},
		{Name: "AUTO", Type: "vless"},
		{Name: "direct", Type: "ss"},
		{Name: "唯一节点", Type: "trojan"},
		{Name: "", Type: "ss"},
	}
	ensureUniqueNames(nodes)

	seen := map[string]bool{}
	for _, n := range nodes {
		if n.Name == "" {
			t.Fatalf("节点名被清空: %+v", n)
		}
		key := n.Name
		if seen[key] {
			t.Fatalf("仍然重名: %q（全部: %v）", key, names(nodes))
		}
		seen[key] = true
		if reservedNames[key] {
			t.Fatalf("节点占用了保留名: %q", key)
		}
	}
	if nodes[0].Name != "US-SE-CDN-HY-8443" {
		t.Fatalf("第一个节点不该改名，得到 %q", nodes[0].Name)
	}
	if nodes[1].Name != "US-SE-CDN-HY-8443 #2" {
		t.Fatalf("第二个同名节点应加 #2，得到 %q", nodes[1].Name)
	}
	if nodes[5].Name != "ss" {
		t.Fatalf("空名应用协议名兜底，得到 %q", nodes[5].Name)
	}
	t.Logf("去重结果: %v", names(nodes))
}

func names(nodes []Proxy) []string {
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.Name)
	}
	return out
}
