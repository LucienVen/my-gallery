package media

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
)

// SDK 使用内存传输，不创建网络连接。
type memoryTransport func(*http.Request) (*http.Response, error)

func (fn memoryTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestCloudOSS(t *testing.T) {
	status := 404
	key := "originals/a-one/original.jpg"
	bucket := "private-test"
	transport := memoryTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != bucket+".oss-test.invalid" || r.URL.Path != "/"+key || r.Header.Get("Authorization") == "" {
			t.Fatal("对象桶、路径或认证错误")
		}
		if r.Method == "PUT" {
			body, err := io.ReadAll(r.Body)
			if err != nil || string(body) != "photo" || r.Header.Get("X-Oss-Forbid-Overwrite") != "true" || r.Header.Get("X-Oss-Meta-Sha256") != "digest" {
				t.Fatal("上传参数错误", err)
			}
		}
		h := http.Header{}
		h.Set("Content-Length", "5")
		h.Set("X-Oss-Meta-Sha256", "digest")
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})
	client, err := oss.New("https://oss-test.invalid", "test", "temporary", oss.Region("test"), oss.AuthVersion(oss.AuthV4), oss.HTTPClient(&http.Client{Transport: transport}))
	if err != nil {
		t.Fatal(err)
	}
	a, _ := client.Bucket(bucket)
	b, _ := client.Bucket("public-test")
	o := OSS{a, b}
	if _, _, err = o.Stat(key); err != os.ErrNotExist {
		t.Fatal(err)
	}
	status = 403
	if _, _, err = o.Stat(key); err == nil || err == os.ErrNotExist {
		t.Fatal("权限不足不能当作缺失")
	}
	status = 200
	for i := 0; i < 2; i++ {
		file, err := os.CreateTemp(t.TempDir(), "photo")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if _, err = file.WriteString("photo"); err != nil {
			t.Fatal(err)
		}
		file.Seek(0, 0)
		if err = o.Put(key, file, "digest"); err != nil {
			t.Fatal(err)
		}
		if n, d, err := o.Stat(key); err != nil || n != 5 || d != "digest" {
			t.Fatal(n, d, err)
		}
		bucket, key = "public-test", "gallery/a-one-display.jpg"
	}
}
