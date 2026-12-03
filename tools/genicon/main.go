// tools/genicon 生成 PMI 的图标资源（纯 Go 绘制，无外部依赖）：
//
//	assets/appicon.png        1024×1024 应用图标（macOS 用 iconutil 转 icns）
//	assets/appicon.ico        16/32/48/64/128/256 多尺寸 Windows 图标
//	cmd/pmi-gui/assets/tray.png          托盘彩色图标（Windows）
//	cmd/pmi-gui/assets/trayTemplate.png  macOS 菜单栏模板图标（纯黑+alpha）
//
//go:build ignore

package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

const ss = 4 // 超采样倍数

type rgb struct{ r, g, b float64 }

func (c rgb) mix(o rgb, t float64) rgb {
	return rgb{c.r + (o.r-c.r)*t, c.g + (o.g-c.g)*t, c.b + (o.b-c.b)*t}
}

// 有符号距离场
func sdRoundRect(x, y, hw, hh, r float64) float64 {
	qx, qy := math.Abs(x)-hw+r, math.Abs(y)-hh+r
	ax, ay := math.Max(qx, 0), math.Max(qy, 0)
	return math.Hypot(ax, ay) + math.Min(math.Max(qx, qy), 0) - r
}

func sdRing(x, y, radius, w float64) float64 {
	return math.Abs(math.Hypot(x, y)-radius) - w/2
}

func sdSegment(x, y, x1, y1, x2, y2, w float64) float64 {
	dx, dy := x2-x1, y2-y1
	t := ((x-x1)*dx + (y-y1)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(x-(x1+t*dx), y-(y1+t*dy)) - w/2
}

// draw 生成 size×size 图标。template=true 时输出纯黑+alpha（macOS 菜单栏模板图标）。
func draw(size int, template bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	f := float64(size)
	cy := f / 2
	bgHi, bgLo := rgb{0.09, 0.16, 0.30}, rgb{0.043, 0.055, 0.078}
	accent := rgb{0.24, 0.86, 0.59}

	// 电源符号几何
	ringR := f * 0.235
	ringW := f * 0.085
	stemTop := cy - f*0.33
	stemBot := cy - f*0.02
	stemW := f * 0.085
	gapHalf := 42 * math.Pi / 180 // 顶部缺口

	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var bgA, fgA float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/ss - 0.5) / f
					y := (float64(py) + (float64(sy)+0.5)/ss - 0.5) / f
					// 归一化到 [-0.5,0.5]
					nx, ny := x-0.5, y-0.5
					// 背景圆角方
					if sdRoundRect(nx, ny, 0.42, 0.42, 0.115)*f < 1.2 {
						bgA += 1
					}
					// 电源环（顶部留缺口）
					ang := math.Atan2(ny, nx) // -pi..pi，-pi/2 为正上方
					inGap := math.Abs(ang+math.Pi/2) < gapHalf
					if !inGap && sdRing(nx, ny, ringR/f, ringW/f)*f < 1.2 {
						fgA += 1
					}
					// 竖杆
					if sdSegment(nx, ny, 0, (stemTop-cy)/f, 0, (stemBot-cy)/f, stemW/f)*f < 1.2 {
						fgA += 1
					}
				}
			}
			total := float64(ss * ss)
			ba, fa := bgA/total, fgA/total
			if fa > 1 {
				fa = 1
			}
			if template {
				// 模板图标：统一用 alpha 表达形状（前景不透明，背景透明）
				img.Set(px, py, color.NRGBA{0, 0, 0, uint8(math.Round(fa * 255))})
				continue
			}
			// 背景渐变（左上亮）
			t := (float64(px) + float64(py)) / (2 * f)
			bg := bgHi.mix(bgLo, math.Min(1, t*1.35))
			col := bg.mix(accent, fa)
			a := math.Max(ba, fa)
			img.Set(px, py, color.NRGBA{
				uint8(math.Round(col.r * 255)), uint8(math.Round(col.g * 255)),
				uint8(math.Round(col.b * 255)), uint8(math.Round(a * 255)),
			})
		}
	}
	return img
}

func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// encodeICO 手写 ICO 容器（Vista+ 支持 PNG 负载）。
func encodeICO(imgs []*image.RGBA) []byte {
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint16(0)) // reserved
	_ = binary.Write(&out, binary.LittleEndian, uint16(1)) // type=icon
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(imgs)))
	var payload [][]byte
	offset := 6 + 16*len(imgs)
	for _, im := range imgs {
		p := encodePNG(im)
		payload = append(payload, p)
		b := im.Bounds().Dx()
		var w, h byte = byte(b), byte(b)
		if b >= 256 {
			w, h = 0, 0
		}
		out.Write([]byte{w, h, 0, 0})
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))  // planes
		_ = binary.Write(&out, binary.LittleEndian, uint16(32)) // bpp
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(p)))
		_ = binary.Write(&out, binary.LittleEndian, uint32(offset))
		offset += len(p)
	}
	for _, p := range payload {
		out.Write(p)
	}
	return out.Bytes()
}

func write(path string, b []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		panic(err)
	}
	kb := float64(len(b)) / 1024
	println("wrote", path, int(kb), "KB")
}

func main() {
	big := draw(1024, false)
	write("assets/appicon.png", encodePNG(big))

	var ico []*image.RGBA
	for _, s := range []int{16, 32, 48, 64, 128, 256} {
		ico = append(ico, draw(s, false))
	}
	write("assets/appicon.ico", encodeICO(ico))

	write("cmd/pmi-gui/assets/tray.png", encodePNG(draw(64, false)))
	write("cmd/pmi-gui/assets/trayTemplate.png", encodePNG(draw(64, true)))
}
