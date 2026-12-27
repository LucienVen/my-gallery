package media

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
)

// OSS 根据服务端生成的对象键选择桶。原图永不进入公开桶。
type OSS struct{ private, public *oss.Bucket }

func NewOSS(region, id, secret, private, public string) (*OSS, error) {
	client, err := oss.New("https://oss-"+region+".aliyuncs.com", id, secret, oss.Region(region), oss.AuthVersion(oss.AuthV4), oss.Timeout(10, 120))
	if err != nil {
		return nil, err
	}
	a, err := client.Bucket(private)
	if err != nil {
		return nil, err
	}
	b, err := client.Bucket(public)
	if err != nil {
		return nil, err
	}
	return &OSS{a, b}, nil
}

func (o *OSS) bucket(key string) *oss.Bucket {
	if strings.HasPrefix(key, "gallery/") {
		return o.public
	}
	return o.private
}

func (o *OSS) Stat(key string) (int64, string, error) {
	h, err := o.bucket(key).GetObjectDetailedMeta(key)
	if err != nil {
		var e oss.ServiceError
		if errors.As(err, &e) && e.StatusCode == 404 {
			return 0, "", os.ErrNotExist
		}
		return 0, "", err
	}
	size, err := strconv.ParseInt(h.Get("Content-Length"), 10, 64)
	return size, h.Get("X-Oss-Meta-Sha256"), err
}

func (o *OSS) Put(key string, file *os.File, digest string) error {
	cache := "private, no-store"
	if strings.HasPrefix(key, "gallery/") {
		cache = "public, max-age=31536000, immutable"
	}
	return o.bucket(key).PutObject(key, file, oss.ContentType(ContentType(key)), oss.ForbidOverWrite(true), oss.Meta("sha256", digest), oss.CacheControl(cache))
}

func (o *OSS) Open(key string) (io.ReadCloser, error) { return o.bucket(key).GetObject(key) }

// 匿名检查不携带 SDK 凭证，也不跟随重定向。
func (o *OSS) Public(url string) bool {
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Head(url)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK && res.ContentLength > 0 && strings.HasPrefix(res.Header.Get("Content-Type"), "image/jpeg")
}
