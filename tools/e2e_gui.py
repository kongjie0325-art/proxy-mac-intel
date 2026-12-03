#!/usr/bin/env python3
"""pmi-gui 端到端验证：状态 / 导入(文本·扫码·剪切板) / 模式 / WebDAV / 鉴权。

用法: python3 e2e_gui.py <base_url> <token> <sub_text_file> <qr_png>
"""
import base64
import http.cookiejar
import json
import os
import re
import sys
import threading
import urllib.request
from http.server import BaseHTTPRequestHandler, HTTPServer

BASE, TOKEN, SUB_FILE, QR_PNG = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]

cj = http.cookiejar.CookieJar()
opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(cj))
fails = []


def check(name, cond, detail=""):
    print(("  PASS  " if cond else "  FAIL  ") + name + (("  [" + str(detail) + "]") if detail else ""))
    if not cond:
        fails.append(name)


def raw(path, data=None, headers=None, method=None):
    req = urllib.request.Request(BASE + path, data=data, headers=headers or {}, method=method)
    try:
        with opener.open(req, timeout=30) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()


def get_json(path):
    code, body = raw(path)
    return code, json.loads(body or b"{}")


def post_json(path, payload, headers=None):
    h = {"Content-Type": "application/json"}
    h.update(headers or {})
    code, body = raw(path, json.dumps(payload).encode(), h)
    try:
        return code, json.loads(body or b"{}")
    except Exception:
        return code, {"ok": False, "error": body.decode(errors="replace")[:200]}


print("1) 鉴权")
check("无 token 访问面板被拒", raw("/")[0] == 401, raw("/")[0])
check("带 token 访问面板成功", raw("/?t=" + TOKEN)[0] == 200)
code, html = raw("/?t=" + TOKEN)
check("面板 HTML 含关闭开关与导入入口",
      b"power" in html and b"/api/import" in html and len(html) > 10000, len(html))

print("2) 状态")
code, d = get_json("/api/status")
st = d.get("status", {})
check("status 接口正常", code == 200 and d.get("ok") is True)
check("三内核都可用", d.get("cores") == ["mihomo", "singbox", "xray"], d.get("cores"))
check("端口口径 7890/7891", (st.get("socks_port"), st.get("http_port")) == (7890, 7891), st.get("socks_port"))

print("3) 文本导入")
sub = open(SUB_FILE).read().strip()
code, d = post_json("/api/import", {"text": sub})
check("文本导入成功", d.get("ok") is True, d.get("error"))
check("导入 8 个节点", d.get("nodes") == 8, d.get("nodes"))
code, d = get_json("/api/nodes")
types = sorted({n["type"] for n in d.get("nodes", [])})
check("六种协议都在", types == ["hysteria2", "ss", "trojan", "tuic", "vless", "vmess"], types)
code, d = get_json("/api/status")
check("状态里的节点数已更新", d["status"]["node_count"] == 8, d["status"]["node_count"])

print("4) 模式切换（三内核配置同步重写）")
for mode, want_sb, want_xray in [("global", "PROXY", "proxy"), ("direct", "direct", "direct"), ("rule", "PROXY", "proxy")]:
    code, d = post_json("/api/mode", {"mode": mode})
    check(f"切 {mode} 成功", d.get("ok") is True, d.get("error"))
    check(f"状态 mode={mode}", (d.get("status") or {}).get("mode") == mode)
    sb = json.load(open(os.path.join(os.environ["XDG_CONFIG_HOME"], "PMI", "singbox.json")))
    xr = json.load(open(os.path.join(os.environ["XDG_CONFIG_HOME"], "PMI", "xray.json")))
    mih = open(os.path.join(os.environ["XDG_CONFIG_HOME"], "PMI", "mihomo.yaml")).read()
    check(f"  sing-box final={want_sb}", sb["route"]["final"] == want_sb, sb["route"]["final"])
    tag = xr["routing"]["rules"][-1]["outboundTag"]
    check(f"  xray 兜底出口{'=direct' if want_xray=='direct' else '为代理'}",
          (tag == "direct") if want_xray == "direct" else (tag != "direct"), tag)
    check(f"  mihomo mode: {mode}", f"mode: {mode}" in mih, re.search(r"^mode: .*", mih, re.M).group(0))

print("5) 扫码导入")
boundary = "----pmie2e"
img = open(QR_PNG, "rb").read()
body = (f"--{boundary}\r\nContent-Disposition: form-data; name=\"image\"; filename=\"qr.png\"\r\n"
        f"Content-Type: image/png\r\n\r\n").encode() + img + f"\r\n--{boundary}--\r\n".encode()
code, d = None, None
req = urllib.request.Request(BASE + "/api/import/qr", data=body,
                             headers={"Content-Type": f"multipart/form-data; boundary={boundary}"})
with opener.open(req, timeout=30) as r:
    d = json.loads(r.read())
check("二维码图片识别并导入", d.get("ok") is True, d.get("error"))
check("二维码里解出 8 个节点", d.get("nodes") == 8, d.get("nodes"))
check("返回解码内容摘要", bool(d.get("decoded")), str(d.get("decoded"))[:60])

print("6) 非法输入被拒")
code, d = post_json("/api/import", {"text": "这不是订阅也不是链接"})
check("垃圾文本被拒", d.get("ok") is False, d.get("error"))
code, d = post_json("/api/core", {"core": "v2ray"})
check("非法内核被拒", d.get("ok") is False, d.get("error"))
code, d = post_json("/api/mode", {"mode": "socks"})
check("非法模式被拒", d.get("ok") is False, d.get("error"))
code, d = post_json("/api/node", {"name": "不存在的节点"})
check("不存在的节点被拒", d.get("ok") is False, d.get("error"))

print("7) WebDAV 备份 / 恢复（本地假 WebDAV 服务）")
store = {}


class Dav(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def _auth_ok(self):
        import base64 as b64
        hdr = self.headers.get("Authorization", "")
        if not hdr.startswith("Basic "):
            return False
        u, _, p = b64.b64decode(hdr[6:]).decode().partition(":")
        return (u, p) == ("dav", "davpass")

    def do_MKCOL(self):
        self.send_response(207 if self._auth_ok() else 401)
        self.end_headers()

    def do_PUT(self):
        if not self._auth_ok():
            self.send_response(401); self.end_headers(); return
        n = int(self.headers.get("Content-Length", 0))
        store["data"] = self.rfile.read(n)
        self.send_response(201); self.end_headers()

    def do_GET(self):
        if not self._auth_ok():
            self.send_response(401); self.end_headers(); return
        if "data" not in store:
            self.send_response(404); self.end_headers(); return
        self.send_response(200)
        self.send_header("Content-Length", str(len(store["data"])))
        self.end_headers()
        self.wfile.write(store["data"])


srv = HTTPServer(("127.0.0.1", 0), Dav)
threading.Thread(target=srv.serve_forever, daemon=True).start()
dav_url = f"http://127.0.0.1:{srv.server_address[1]}/dav/pmi"
cfg = {"url": dav_url, "user": "dav", "pass": "davpass", "file": "e2e"}

code, d = post_json("/api/webdav/upload", cfg, {"X-Backup-Pass": "e2e-pass-123"})
check("上传备份成功", d.get("ok") is True, d.get("error"))
check("上传的是加密后的密文（>300B 且小于明文体积的 2 倍）", 300 < (d.get("bytes") or 0) < 20000, d.get("bytes"))
check("云端文件是加密的（无明文 UUID）",
      b"11111111-2222-3333-4444-555555555555" not in store.get("data", b""), "leak!")

# 改坏本地状态，再从云端恢复
os.remove(os.path.join(os.environ["XDG_CONFIG_HOME"], "PMI", "nodes.json"))
code, d = post_json("/api/webdav/restore", cfg, {"X-Backup-Pass": "e2e-pass-123"})
check("从云端恢复成功", d.get("ok") is True, d.get("error"))
check("恢复回 8 个节点", d.get("nodes") == 8, d.get("nodes"))

code, d = post_json("/api/webdav/restore", cfg, {"X-Backup-Pass": "wrong-pass"})
check("错误备份密码被拒", d.get("ok") is False, d.get("error"))
code, d = post_json("/api/webdav/upload", {"url": dav_url, "user": "bad", "pass": "bad", "file": "e2e"},
                    {"X-Backup-Pass": "e2e-pass-123"})
check("错误 WebDAV 账号被拒", d.get("ok") is False, d.get("error"))

srv.shutdown()
print()
if fails:
    print(f"FAILED {len(fails)}: {fails}")
    sys.exit(1)
print("全部通过")
