package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"

	"github.com/liyue201/goqr"
)

func main() {
	for _, p := range os.Args[1:] {
		b, _ := os.ReadFile(p)
		img, format, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			fmt.Println(p, "decode err:", err)
			continue
		}
		codes, err := goqr.Recognize(img)
		fmt.Printf("%-22s format=%-4s mode=%T size=%v codes=%d err=%v\n", p, format, img, img.Bounds(), len(codes), err)
		if len(codes) > 0 {
			fmt.Println("   payload[:60]:", string(codes[0].Payload[:min(60, len(codes[0].Payload))]))
		}
	}
}
func min(a, b int) int { if a < b { return a }; return b }
