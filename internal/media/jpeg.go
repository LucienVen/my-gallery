// Package media 在本地私有目录准备原片和两份独立 JPEG。
package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
	_ "golang.org/x/image/webp"
)

const (
	MaxBytes = 48 << 20
	Display  = 3840
	Thumb    = 1100
	// 预留内存给衍生图、Go 服务和 SQLite。渐进 JPEG 还需保留 DCT 系数。
	decodeBudget = 96 << 20
	maxProfile   = 4 << 20
)

var Invalid = errors.New("图片损坏、格式不支持或尺寸过大")

// Prepare 仅写入调用方新建的隔离目录。磁盘暂存避免将整个原文件读入内存。
func Prepare(dir, name string, src io.Reader) (int64, error) {
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(src, MaxBytes+1))
	if err != nil {
		return 0, err
	}
	if n > MaxBytes {
		return 0, Invalid
	}
	if err = f.Sync(); err != nil {
		return 0, err
	}
	reader := func() io.Reader { return io.NewSectionReader(f, 0, n) }
	cfg, format, err := image.DecodeConfig(reader())
	if err != nil || "image/"+format != ContentType(name) || cfg.Width < 1 || cfg.Height < 1 || max(cfg.Width, cfg.Height) > 16000 {
		return 0, Invalid
	}
	metadata := header{orientation: 1}
	if format == "jpeg" {
		metadata, err = inspect(reader(), cfg)
		if err != nil {
			return 0, err
		}
	} else {
		// 16 位 PNG 与 WebP 解码需额外缓冲，按每像素 8 字节预留。
		if int64(cfg.Width)*int64(cfg.Height)*8 > decodeBudget {
			return 0, Invalid
		}
		metadata.white = true
	}
	img, _, err := image.Decode(reader())
	if err != nil {
		return 0, Invalid
	}
	if err = render(dir, "display.jpg", img, metadata, Display, 90); err != nil {
		return 0, err
	}
	return n, render(dir, "thumb.jpg", img, metadata, Thumb, 82)
}

type header struct {
	white       bool
	orientation int
	profile     []byte
}

// 只读取首个扫描前的方向和 ICC 色彩配置，不复制 EXIF、GPS、XMP 或注释。
func inspect(r io.Reader, cfg image.Config) (header, error) {
	h := header{orientation: 1}
	var marker [2]byte
	if _, err := io.ReadFull(r, marker[:]); err != nil {
		return h, Invalid
	}
	var length [2]byte
	buf := make([]byte, 65535)
	for {
		if _, err := io.ReadFull(r, marker[:]); err != nil || marker[0] != 255 {
			return h, Invalid
		}
		for marker[1] == 255 {
			if _, err := io.ReadFull(r, marker[1:]); err != nil {
				return h, Invalid
			}
		}
		if _, err := io.ReadFull(r, length[:]); err != nil {
			return h, Invalid
		}
		size := int(binary.BigEndian.Uint16(length[:])) - 2
		if size < 0 {
			return h, Invalid
		}
		b := buf[:size]
		if _, err := io.ReadFull(r, b); err != nil {
			return h, Invalid
		}
		switch marker[1] {
		case 0xe1:
			if bytes.HasPrefix(b, []byte("Exif\x00\x00")) {
				h.orientation = orientation(b[6:])
			}
		case 0xe2:
			if len(b) >= 14 && bytes.HasPrefix(b, []byte("ICC_PROFILE\x00")) {
				if len(h.profile)+size > maxProfile {
					return h, Invalid
				}
				h.profile = append(h.profile, marker[:]...)
				h.profile = append(h.profile, length[:]...)
				h.profile = append(h.profile, b...)
			}
		case 0xc0, 0xc1, 0xc2:
			if len(b) < 9 || b[5] != 1 && b[5] != 3 {
				return h, Invalid
			}
			// 4:2:0 每像素约 1.5 字节，4:4:4 按 3 字节保守估算。
			cost := 6
			if b[5] == 1 {
				cost = 2
			} else if b[7] == 0x22 && len(b) == 15 && b[10] == 0x11 && b[13] == 0x11 {
				cost = 3
			}
			if marker[1] == 0xc2 {
				cost *= 5
			}
			if int64(cfg.Width+15)*int64(cfg.Height+15)*int64(cost) > 2*decodeBudget {
				return h, Invalid
			}
		case 0xda:
			return h, nil
		}
	}
}

// TIFF IFD0 中的 Orientation 为单个 SHORT。忽略损坏的可选元数据。
func orientation(b []byte) int {
	if len(b) < 10 {
		return 1
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(b[2:]) != 42 {
		return 1
	}
	offset := int(order.Uint32(b[4:]))
	if offset < 8 || offset > len(b)-2 {
		return 1
	}
	count := int(order.Uint16(b[offset:]))
	b = b[offset+2:]
	for i := 0; i < count && len(b) >= 12; i++ {
		if order.Uint16(b) == 0x112 && order.Uint16(b[2:]) == 3 && order.Uint32(b[4:]) == 1 {
			v := int(order.Uint16(b[8:]))
			if v >= 1 && v <= 8 {
				return v
			}
		}
		b = b[12:]
	}
	return 1
}

func render(dir, name string, img image.Image, h header, limit, quality int) error {
	w, ht := img.Bounds().Dx(), img.Bounds().Dy()
	long := max(w, ht)
	scale := float64(min(limit, long)) / float64(long)
	x, y := max(1, int(float64(w)*scale+0.5)), max(1, int(float64(ht)*scale+0.5))
	if h.orientation >= 5 {
		x, y = y, x
	}
	bounds := image.Rect(0, 0, x, y)
	var dst draw.Image
	if _, gray := img.(*image.Gray); gray {
		dst = image.NewGray(bounds)
	} else {
		dst = image.NewRGBA(bounds)
	}
	// 旋转、镜像和缩放一次完成，避免再申请整张原尺寸位图。
	a, b := float64(x), float64(y)
	if h.orientation == 1 {
		op := draw.Src
		if h.white {
			draw.Draw(dst, bounds, image.White, image.Point{}, draw.Src)
			op = draw.Over
		}
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), op, nil)
	} else {
		transforms := [9]f64.Aff3{
			2: {-a, 0, a, 0, b, 0}, 3: {-a, 0, a, 0, -b, b}, 4: {a, 0, 0, 0, -b, b},
			5: {0, a, 0, b, 0, 0}, 6: {0, -a, a, b, 0, 0}, 7: {0, -a, a, -b, 0, b}, 8: {0, a, 0, -b, 0, b},
		}
		m := transforms[h.orientation]
		m[0] /= float64(w)
		m[3] /= float64(w)
		m[1] /= float64(ht)
		m[4] /= float64(ht)
		draw.ApproxBiLinear.Transform(dst, m, img, img.Bounds(), draw.Src, nil)
	}
	// 预留 APP2 空间并流式编码，避免在内存中再缓存整张 JPEG。
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if len(h.profile) > 0 {
		_, err = f.Seek(int64(len(h.profile)), io.SeekStart)
	}
	if err == nil {
		err = jpeg.Encode(f, dst, &jpeg.Options{Quality: quality})
	}
	if err == nil && len(h.profile) > 0 {
		// 新 SOI 和 ICC 恰好覆盖预留区与编码器输出的两个 SOI 字节。
		_, err = f.WriteAt([]byte{0xff, 0xd8}, 0)
		if err == nil {
			_, err = f.WriteAt(h.profile, 2)
		}
	}
	return errors.Join(err, f.Close())
}
