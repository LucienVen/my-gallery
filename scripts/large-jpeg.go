//go:build ignore

// 输出可复现的大尺寸 JPEG 测试数据，不读取本机照片。
package main

import (
	"image"
	"image/jpeg"
	"math/rand"
	"os"
)

func main() {
	img := image.NewYCbCr(image.Rect(0, 0, 6000, 4000), image.YCbCrSubsampleRatio420)
	rng := rand.New(rand.NewSource(1))
	rng.Read(img.Y)
	rng.Read(img.Cb)
	rng.Read(img.Cr)
	if err := jpeg.Encode(os.Stdout, img, &jpeg.Options{Quality: 90}); err != nil {
		panic(err)
	}
}
