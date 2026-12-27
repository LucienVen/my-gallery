package media

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// 在隔离测试 JPG 插入方向、隐私标记和 ICC APP2 分段。
func fixture(t *testing.T, angle byte) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4200, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 4200; x++ {
			c := color.RGBA{220, 30, 20, 255}
			if x >= 2100 {
				c = color.RGBA{20, 30, 220, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	out.Write(b.Bytes()[:2])
	segment := func(marker byte, data string) {
		out.Write([]byte{255, marker})
		binary.Write(&out, binary.BigEndian, uint16(len(data)+2))
		out.WriteString(data)
	}
	segment(0xe1, "Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00"+string(angle)+"\x00\x00\x00GPS-private")
	segment(0xe2, "ICC_PROFILE\x00\x01\x01profile-test")
	out.Write(b.Bytes()[2:])
	return out.Bytes()
}

func TestPrepare(t *testing.T) {
	dir := t.TempDir()
	original := fixture(t, 6)
	n, err := Prepare(dir, "original.jpg", bytes.NewReader(original))
	if err != nil || n != int64(len(original)) {
		t.Fatal(err, n)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "original.jpg"))
	if err != nil || !bytes.Equal(original, raw) {
		t.Fatal("original changed")
	}
	for file, long := range map[string]int{"display.jpg": 3840, "thumb.jpg": 1100} {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil || bytes.Contains(data, []byte("GPS-private")) || bytes.Contains(data, []byte("Exif")) || !bytes.Contains(data, []byte("ICC_PROFILE\x00\x01\x01profile-test")) {
			t.Fatal("metadata", file, err)
		}
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil || img.Bounds().Dy() != long || img.Bounds().Dx() != int(float64(long)*1200/4200+0.5) {
			t.Fatal("dimensions", file, err)
		}
		r, g, b, _ := img.At(50, 50).RGBA()
		if r < 50000 || g > 12000 || b > 12000 {
			t.Fatal("expected red top", r, g, b)
		}
		r, g, b, _ = img.At(50, long-50).RGBA()
		if b < 50000 || r > 12000 || g > 12000 {
			t.Fatal("expected blue bottom")
		}
	}
}

func TestInvalid(t *testing.T) {
	data := fixture(t, 1)
	i := bytes.Index(data, []byte{255, 192})
	if i < 0 {
		t.Fatal("no SOF")
	}
	for _, bad := range [][]byte{[]byte("not a JPEG"), data[:len(data)/2]} {
		if _, err := Prepare(t.TempDir(), "original.jpg", bytes.NewReader(bad)); err != Invalid {
			t.Fatal(err)
		}
	}
	binary.BigEndian.PutUint16(data[i+5:], 16000)
	binary.BigEndian.PutUint16(data[i+7:], 16000)
	if _, err := Prepare(t.TempDir(), "original.jpg", bytes.NewReader(data)); err != Invalid {
		t.Fatal("oversized dimensions", err)
	}
}

// 四角亮度顺序为左上、右上、左下、右下，覆盖 EXIF 的八种方向。
func TestAllOrientations(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 80, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 80; x++ {
			src.SetGray(x, y, color.Gray{Y: uint8(30 + 60*(x/40+2*(y/20)))})
		}
	}
	for i, want := range []string{"0123", "1032", "3210", "2301", "0213", "2031", "3120", "1302"} {
		dir := t.TempDir()
		if err := render(dir, "test.jpg", src, header{orientation: i + 1}, 100, 90); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "test.jpg"))
		if err != nil {
			t.Fatal(err)
		}
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		if w*h != 80*40 {
			t.Fatal("upscaled")
		}
		for j, corner := range want {
			r, _, _, _ := img.At(w/4+j%2*w/2, h/4+j/2*h/2).RGBA()
			delta := int(r>>8) - (30 + 60*int(corner-'0'))
			if delta > 5 || delta < -5 {
				t.Fatalf("orientation %d corner %d", i+1, j)
			}
		}
	}
}

// 两张 8×8 全透明图片。原件保留透明通道，两份 JPEG 都必须铺白底。
func TestTransparentOriginals(t *testing.T) {
	for id, encoded := range map[string]string{
		"a-png-test":  "iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAYAAADED76LAAAADUlEQVR4nGNgGAUgAAABCAABgukLHQAAAABJRU5ErkJggg==",
		"a-webp-test": "UklGRhoAAABXRUJQVlA4TA0AAAAvB8ABEAcQERGIiP4HAA==",
	} {
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		name := OriginalName(id)
		if _, err = Prepare(dir, name, bytes.NewReader(raw)); err != nil {
			t.Fatal(name, err)
		}
		original, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(raw, original) {
			t.Fatal(name, err)
		}
		if _, err = Prepare(t.TempDir(), "original.jpg", bytes.NewReader(raw)); err != Invalid {
			t.Fatal("格式不匹配", err)
		}
		for _, file := range []string{"display.jpg", "thumb.jpg"} {
			b, err := os.ReadFile(filepath.Join(dir, file))
			if err != nil {
				t.Fatal(err)
			}
			img, err := jpeg.Decode(bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			r, g, bv, _ := img.At(0, 0).RGBA()
			if min(r, g, bv) < 65000 {
				t.Fatal(name, file, "透明区域未铺白")
			}
		}
	}
}
