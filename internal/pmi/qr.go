package pmi

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// DecodeQRImage 从图片（PNG/JPEG）里识别二维码，返回其中文本。
// 用于"扫码导入"：手机截图、相机照片、粘贴的二维码图片都能走这里。
//
// 用 ZXing 的 Go 移植解码（能处理高版本二维码，一次装下整段订阅）；
// 顺带兜一层反色重试，应对深色主题截图（白码黑底）。
func DecodeQRImage(b []byte) (string, error) {
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return "", fmt.Errorf("图片解码失败（支持 png/jpeg）: %w", err)
	}
	if text, err := decodeQR(img); err == nil {
		return text, nil
	}
	if text, err := decodeQR(invertImage(img)); err == nil {
		return text, nil
	}
	return "", fmt.Errorf("没识别到二维码（可试试截图后裁掉多余背景再导入）")
}

func decodeQR(img image.Image) (string, error) {
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", err
	}
	res, err := qrcode.NewQRCodeReader().Decode(bmp, nil)
	if err != nil {
		return "", err
	}
	text := res.GetText()
	if text == "" {
		return "", fmt.Errorf("二维码内容为空")
	}
	return text, nil
}

func invertImage(img image.Image) image.Image {
	b := img.Bounds()
	out := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			out.Set(x, y, color.RGBA{
				R: uint8(255 - r>>8), G: uint8(255 - g>>8), B: uint8(255 - bl>>8), A: uint8(a >> 8),
			})
		}
	}
	return out
}
