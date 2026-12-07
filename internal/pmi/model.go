package pmi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Proxy 是与内核无关的统一节点模型。订阅里的各协议链接先解析到这里，
// 再由各自的 emitter 产出对应内核的配置。
type Proxy struct {
	Name   string `json:"name"`
	Type   string `json:"type"` // vless | vmess | trojan | ss | hysteria2 | tuic
	Server string `json:"server"`
	Port   int    `json:"port"`

	UUID     string `json:"uuid,omitempty"`
	Password string `json:"password,omitempty"`
	Method   string `json:"method,omitempty"`
	AlterID  int    `json:"alter_id,omitempty"`

	TLS         bool     `json:"tls,omitempty"`
	SNI         string   `json:"sni,omitempty"`
	ALPN        []string `json:"alpn,omitempty"`
	Fingerprint string   `json:"fingerprint,omitempty"`
	Insecure    bool     `json:"insecure,omitempty"`

	Reality   bool   `json:"reality,omitempty"`
	PublicKey string `json:"public_key,omitempty"`
	ShortID   string `json:"short_id,omitempty"`

	Flow string `json:"flow,omitempty"`

	Network     string `json:"network,omitempty"` // tcp | ws | grpc | http | httpupgrade
	WSPath      string `json:"ws_path,omitempty"`
	WSHost      string `json:"ws_host,omitempty"`
	GRPCService string `json:"grpc_service,omitempty"`

	Obfs         string `json:"obfs,omitempty"`
	ObfsPassword string `json:"obfs_password,omitempty"`

	CongestionControl string `json:"congestion_control,omitempty"`
	UDPRelayMode      string `json:"udp_relay_mode,omitempty"`
}

// ParseSubscription 把订阅正文解析成节点列表。
// 支持：base64 包裹的分享链接列表、明文分享链接列表、Clash YAML（原样返回 proxies 由调用方处理）。
func ParseSubscription(body []byte) ([]Proxy, error) {
	text := strings.TrimSpace(string(body))
	if text == "" {
		return nil, errors.New("订阅内容为空")
	}
	// Clash 配置订阅：交给 mihomo 直接吃，无需转换
	if strings.Contains(text, "proxies:") && strings.Contains(text, "type:") {
		return nil, errors.New("这是 Clash 配置订阅，直接把它保存为 mihomo 配置即可（pmi import 会自动识别）")
	}
	// 先按明文试；若整体没有 "://" 则尝试 base64 解码
	if !strings.Contains(text, "://") {
		if dec, err := decodeB64Loose(text); err == nil && strings.Contains(dec, "://") {
			text = dec
		}
	}
	var out []Proxy
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(line, "://") {
			continue
		}
		p, err := ParseShareLink(line)
		if err != nil {
			continue // 单条坏链接不影响整体
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, errors.New("没解析到任何节点（订阅格式不认识，或全部链接解析失败）")
	}
	ensureUniqueNames(out)
	return out, nil
}

// reservedNames 是各内核里具备特殊含义的名字，节点取这些名字会破坏分流语义。
var reservedNames = map[string]bool{
	"auto": true, "direct": true, "proxy": true, "reject": true, "global": true, "block": true,
}

// ensureUniqueNames 给节点名去重。
// 订阅里同名节点非常常见（例如同一入口的直连+中转两条），
// 而 mihomo 会 `proxy X is the duplicate name`、sing-box 会 `duplicate outbound tag` 直接拒绝整份配置，
// 所以这里统一加序号后缀，并避开 AUTO/DIRECT/PROXY 等保留名。
func ensureUniqueNames(nodes []Proxy) {
	used := map[string]bool{}
	for i := range nodes {
		base := strings.TrimSpace(nodes[i].Name)
		if base == "" {
			base = nodes[i].Type
		}
		name := base
		for n := 2; used[strings.ToLower(name)] || reservedNames[strings.ToLower(name)]; n++ {
			name = fmt.Sprintf("%s #%d", base, n)
		}
		used[strings.ToLower(name)] = true
		nodes[i].Name = name
	}
}

func decodeB64Loose(s string) (string, error) {
	s = strings.NewReplacer("\n", "", "\r", "", " ", "").Replace(s)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return string(b), nil
		}
	}
	return "", errors.New("不是合法 base64")
}

// ParseShareLink 解析单条分享链接。
func ParseShareLink(raw string) (Proxy, error) {
	switch {
	case strings.HasPrefix(raw, "vless://"):
		return parseVLESS(raw)
	case strings.HasPrefix(raw, "vmess://"):
		return parseVMess(raw)
	case strings.HasPrefix(raw, "trojan://"):
		return parseTrojan(raw)
	case strings.HasPrefix(raw, "ss://"):
		return parseSS(raw)
	case strings.HasPrefix(raw, "hysteria2://"), strings.HasPrefix(raw, "hy2://"):
		return parseHysteria2(raw)
	case strings.HasPrefix(raw, "tuic://"):
		return parseTUIC(raw)
	}
	return Proxy{}, fmt.Errorf("不支持的协议: %s", firstToken(raw))
}

func firstToken(s string) string {
	if i := strings.Index(s, "://"); i > 0 {
		return s[:i]
	}
	return s
}

func fragmentName(u *url.URL, fallback string) string {
	if u.Fragment != "" {
		if n, err := url.PathUnescape(u.Fragment); err == nil && strings.TrimSpace(n) != "" {
			return strings.TrimSpace(n)
		}
	}
	return fallback
}

func hostPort(u *url.URL) (string, int, error) {
	host := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if err != nil || port == 0 {
		return "", 0, fmt.Errorf("端口不合法: %q", u.Port())
	}
	return host, port, nil
}

func boolQ(q url.Values, keys ...string) bool {
	for _, k := range keys {
		v := strings.ToLower(q.Get(k))
		if v == "1" || v == "true" || v == "yes" {
			return true
		}
	}
	return false
}

func splitALPN(q url.Values) []string {
	v := q.Get("alpn")
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseVLESS(raw string) (Proxy, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return Proxy{}, err
	}
	host, port, err := hostPort(u)
	if err != nil {
		return Proxy{}, err
	}
	q := u.Query()
	p := Proxy{
		Name: fragmentName(u, host), Type: "vless", Server: host, Port: port,
		UUID: u.User.Username(),
		SNI:  q.Get("sni"), Fingerprint: q.Get("fp"), Flow: q.Get("flow"),
		PublicKey: q.Get("pbk"), ShortID: q.Get("sid"),
		Network:     strings.ToLower(defaultStr(q.Get("type"), "tcp")),
		WSPath:      defaultStr(q.Get("path"), "/"),
		WSHost:      q.Get("host"),
		GRPCService: q.Get("serviceName"),
		ALPN:        splitALPN(q),
		Insecure:    boolQ(q, "allowInsecure", "insecure"),
	}
	sec := strings.ToLower(q.Get("security"))
	p.TLS = sec == "tls" || sec == "reality" || sec == "xtls"
	p.Reality = sec == "reality"
	if p.Network == "httpupgrade" && p.WSPath == "" {
		p.WSPath = "/"
	}
	return p, nil
}

func parseVMess(raw string) (Proxy, error) {
	body := strings.TrimPrefix(raw, "vmess://")
	dec, err := decodeB64Loose(body)
	if err != nil {
		return Proxy{}, err
	}
	var v struct {
		PS   string `json:"ps"`
		Add  string `json:"add"`
		Port any    `json:"port"`
		ID   string `json:"id"`
		Aid  any    `json:"aid"`
		Scy  string `json:"scy"`
		Net  string `json:"net"`
		Host string `json:"host"`
		Path string `json:"path"`
		TLS  string `json:"tls"`
		SNI  string `json:"sni"`
		ALPN string `json:"alpn"`
	}
	if err := json.Unmarshal([]byte(dec), &v); err != nil {
		return Proxy{}, fmt.Errorf("vmess 内容不是 JSON: %w", err)
	}
	port, err := anyInt(v.Port)
	if err != nil {
		return Proxy{}, err
	}
	aid, _ := anyInt(v.Aid)
	tls := strings.ToLower(v.TLS) == "tls"
	sni := v.SNI
	if sni == "" {
		sni = v.Host
	}
	p := Proxy{
		Name: defaultStr(v.PS, v.Add), Type: "vmess", Server: v.Add, Port: port,
		UUID: v.ID, AlterID: aid, Method: v.Scy,
		TLS: tls, SNI: sni,
		Network: defaultStr(strings.ToLower(v.Net), "tcp"),
		WSPath:  defaultStr(v.Path, "/"), WSHost: v.Host,
	}
	if v.ALPN != "" {
		p.ALPN = strings.Split(v.ALPN, ",")
	}
	return p, nil
}

func parseTrojan(raw string) (Proxy, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return Proxy{}, err
	}
	host, port, err := hostPort(u)
	if err != nil {
		return Proxy{}, err
	}
	q := u.Query()
	pw, _ := url.PathUnescape(u.User.Username())
	if pass, ok := u.User.Password(); ok && pass != "" {
		pw = pass
	}
	return Proxy{
		Name: fragmentName(u, host), Type: "trojan", Server: host, Port: port,
		Password: pw, TLS: true,
		SNI:         defaultStr(q.Get("sni"), q.Get("peer")),
		Insecure:    boolQ(q, "allowInsecure", "insecure"),
		Network:     defaultStr(strings.ToLower(q.Get("type")), "tcp"),
		WSPath:      defaultStr(q.Get("path"), "/"),
		WSHost:      q.Get("host"),
		GRPCService: q.Get("serviceName"),
		ALPN:        splitALPN(q),
		Fingerprint: q.Get("fp"),
	}, nil
}

func parseSS(raw string) (Proxy, error) {
	body := strings.TrimPrefix(raw, "ss://")
	name := ""
	if i := strings.Index(body, "#"); i >= 0 {
		if n, err := url.PathUnescape(body[i+1:]); err == nil {
			name = strings.TrimSpace(n)
		}
		body = body[:i]
	}
	var method, password, hostport string
	if at := strings.LastIndex(body, "@"); at >= 0 {
		// ss://base64(method:pass)@host:port
		cred, err := decodeB64Loose(body[:at])
		if err != nil {
			return Proxy{}, err
		}
		parts := strings.SplitN(cred, ":", 2)
		if len(parts) != 2 {
			return Proxy{}, errors.New("ss 凭据格式不对")
		}
		method, password = parts[0], parts[1]
		hostport = body[at+1:]
	} else {
		dec, err := decodeB64Loose(body)
		if err != nil {
			return Proxy{}, err
		}
		at := strings.LastIndex(dec, "@")
		if at < 0 {
			return Proxy{}, errors.New("ss 链接格式不对")
		}
		parts := strings.SplitN(dec[:at], ":", 2)
		if len(parts) != 2 {
			return Proxy{}, errors.New("ss 凭据格式不对")
		}
		method, password = parts[0], parts[1]
		hostport = dec[at+1:]
	}
	hostport = strings.TrimSuffix(hostport, "/")
	h, pstr, err := splitHostPort(hostport)
	if err != nil {
		return Proxy{}, err
	}
	port, err := strconv.Atoi(pstr)
	if err != nil {
		return Proxy{}, err
	}
	if name == "" {
		name = h
	}
	return Proxy{Name: name, Type: "ss", Server: h, Port: port, Method: method, Password: password}, nil
}

func parseHysteria2(raw string) (Proxy, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return Proxy{}, err
	}
	host, port, err := hostPort(u)
	if err != nil {
		return Proxy{}, err
	}
	q := u.Query()
	pw, _ := url.PathUnescape(u.User.Username())
	if pass, ok := u.User.Password(); ok && pass != "" {
		pw = pass
	}
	return Proxy{
		Name: fragmentName(u, host), Type: "hysteria2", Server: host, Port: port,
		Password: pw, TLS: true, SNI: q.Get("sni"),
		Insecure:     boolQ(q, "insecure", "allowInsecure"),
		Obfs:         q.Get("obfs"),
		ObfsPassword: q.Get("obfs-password"),
	}, nil
}

func parseTUIC(raw string) (Proxy, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return Proxy{}, err
	}
	host, port, err := hostPort(u)
	if err != nil {
		return Proxy{}, err
	}
	q := u.Query()
	pw, _ := u.User.Password()
	return Proxy{
		Name: fragmentName(u, host), Type: "tuic", Server: host, Port: port,
		UUID: u.User.Username(), Password: pw,
		TLS: true, SNI: q.Get("sni"), ALPN: splitALPN(q),
		Insecure:          boolQ(q, "allow_insecure", "insecure", "allowInsecure"),
		CongestionControl: defaultStr(q.Get("congestion_control"), "bbr"),
		UDPRelayMode:      defaultStr(q.Get("udp_relay_mode"), "native"),
	}, nil
}

func splitHostPort(s string) (string, string, error) {
	if strings.HasPrefix(s, "[") {
		if i := strings.LastIndex(s, "]:"); i > 0 {
			return s[:i+1], s[i+2:], nil
		}
		return "", "", errors.New("IPv6 地址格式不对")
	}
	i := strings.LastIndex(s, ":")
	if i <= 0 {
		return "", "", fmt.Errorf("缺少端口: %q", s)
	}
	return s[:i], s[i+1:], nil
}

func anyInt(v any) (int, error) {
	switch t := v.(type) {
	case float64:
		return int(t), nil
	case string:
		if t == "" {
			return 0, nil
		}
		return strconv.Atoi(t)
	case nil:
		return 0, nil
	}
	return 0, fmt.Errorf("无法转成整数: %v", v)
}

func defaultStr(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}
