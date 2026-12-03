package pmi

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
)

// 回归：这两张是真实生成的二维码 PNG。
// qr_multi.png 装的是 8 条分享链接（1208 字节、高版本二维码）——
// 早期用 goqr 解不出来，换成 ZXing 移植后通过，所以必须钉在测试里。
func TestDecodeQRMultiPayload(t *testing.T) {
	b, err := os.ReadFile("testdata/qr_multi.png")
	if err != nil {
		t.Fatalf("读不到测试二维码: %v", err)
	}
	text, err := DecodeQRImage(b)
	if err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if !strings.HasPrefix(text, "vless://") {
		t.Fatalf("解出的内容不像订阅: %.40s", text)
	}
	nodes, err := ParseSubscription([]byte(text))
	if err != nil {
		t.Fatalf("扫码内容解析失败: %v", err)
	}
	if len(nodes) != 8 {
		t.Fatalf("期望 8 个节点，实际 %d", len(nodes))
	}
}

func TestDecodeQRSingle(t *testing.T) {
	b, err := os.ReadFile("testdata/qr_single.png")
	if err != nil {
		t.Fatal(err)
	}
	text, err := DecodeQRImage(b)
	if err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if !strings.Contains(text, "Reality-TCP") {
		t.Fatalf("内容不对: %.60s", text)
	}
}

func TestDecodeQRImageBadInput(t *testing.T) {
	if _, err := DecodeQRImage([]byte("not an image")); err == nil {
		t.Fatalf("非图片输入应当报错")
	}
	var buf bytes.Buffer
	white := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			white.Set(x, y, color.White)
		}
	}
	if err := png.Encode(&buf, white); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeQRImage(buf.Bytes()); err == nil {
		t.Fatalf("空白图应当报错")
	}
}

func TestInvertImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{0, 0, 0, 255})
	inv := invertImage(img)
	r, g, b, a := inv.At(0, 0).RGBA()
	if r>>8 != 255 || g>>8 != 255 || b>>8 != 255 || a>>8 != 255 {
		t.Fatalf("反色不正确: %d %d %d %d", r>>8, g>>8, b>>8, a>>8)
	}
}
