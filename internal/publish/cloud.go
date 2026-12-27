package publish

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sync/atomic"

	"gallery/internal/catalog"
	"gallery/internal/media"
	"gallery/internal/store"
)

// Target 只负责公开清单及其资源，范围合并和草稿事务由两种目标共享。
type Target interface {
	Read() (catalog.Manifest, error)
	Resources(catalog.Manifest, string, bool) error
	Commit(live, next catalog.Manifest, selected string) error
	Originals(catalog.Manifest) (map[string]int64, error)
}

// Files 在替换前用同一连接复查远端内容。
type Files interface {
	Read() ([]byte, error)
	Replace(before, after []byte) error
}

type Objects interface {
	Stat(key string) (size int64, digest string, err error)
	Put(key string, file *os.File, digest string) error
	Open(key string) (io.ReadCloser, error)
	Public(url string) bool
}

type Cloud struct {
	Root, Base string
	Files      Files
	Objects    Objects
	Progress   atomic.Value // 单发布实例，仅读取当前步骤，不记录文件名
}

var (
	Unavailable = errors.New("云端操作失败，请检查连接、权限和清单")
	Unknown     = errors.New("发布结果待确认，请先重新核对公开版本")
	assetName   = regexp.MustCompile(`^a-[a-zA-Z0-9_-]+$`)
)

func Key(id, variant string) string {
	if variant == "original" {
		return "originals/" + id + "/" + media.OriginalName(id)
	}
	return "gallery/" + id + "-" + variant + ".jpg"
}

func (c *Cloud) decode(data []byte) (catalog.Manifest, error) {
	var header struct{ SchemaVersion int }
	if len(data) > MaxManifest || json.Unmarshal(data, &header) != nil || header.SchemaVersion != 2 {
		return catalog.Manifest{}, Unavailable
	}
	m, err := (catalog.Reader{PublicBase: c.Base}).Decode(data)
	if err != nil || m.Revision == 0 && len(m.Series) > 0 {
		return catalog.Manifest{}, Unavailable
	}
	seen := map[string]bool{}
	for _, s := range m.Series {
		for _, p := range s.Photos {
			if !assetName.MatchString(p.AssetID) || seen[p.AssetID] || p.Display != c.Base+p.AssetID+"-display.jpg" || p.Thumb != c.Base+p.AssetID+"-thumb.jpg" {
				return catalog.Manifest{}, Unavailable
			}
			seen[p.AssetID] = true
		}
	}
	return m, nil
}

func (c *Cloud) Read() (catalog.Manifest, error) {
	data, err := c.Files.Read()
	if err != nil {
		return catalog.Manifest{}, Unavailable
	}
	return c.decode(data)
}

// 已上传对象只允许复用。缺少本地副本时按恢复后的远端引用检查。
func (c *Cloud) ensure(id, variant string, upload bool) error {
	key := Key(id, variant)
	size, digest, err := c.Objects.Stat(key)
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return Unavailable
	}
	f, err := os.Open(filepath.Join(c.Root, "media", id, media.FileName(id, variant)))
	if errors.Is(err, os.ErrNotExist) && !missing && size > 0 {
		return nil
	}
	if err != nil {
		return store.Invalid
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil || n == 0 {
		return store.Invalid
	}
	sum := fmt.Sprintf("%x", h.Sum(nil))
	if missing && !upload {
		return nil
	}
	if missing {
		if _, err = f.Seek(0, 0); err != nil {
			return err
		}
		if c.Objects.Put(key, f, sum) != nil {
			return Unavailable
		}
		size, digest, err = c.Objects.Stat(key)
		if err != nil {
			return Unavailable
		}
	}
	if size != n || digest != sum {
		return store.Invalid
	}
	return nil
}

// 普通发布只检查本次系列。恢复时逐项检查整站，两种操作均不删除旧对象。
func (c *Cloud) Resources(m catalog.Manifest, selected string, upload bool) error {
	for _, s := range m.Series {
		if selected != "" && s.ID != selected {
			continue
		}
		for i, p := range s.Photos {
			if !assetName.MatchString(p.AssetID) {
				return store.Invalid
			}
			if upload {
				c.Progress.Store(fmt.Sprintf("核对并上传图片 %d / %d", i+1, len(s.Photos)))
			}
			variants := []string{"display", "thumb"}
			if selected != "" {
				variants = append([]string{"original"}, variants...)
			}
			for _, variant := range variants {
				if selected == "" {
					size, _, err := c.Objects.Stat(Key(p.AssetID, variant))
					if err != nil || size <= 0 {
						return Unavailable
					}
				} else if err := c.ensure(p.AssetID, variant, upload); err != nil {
					return err
				}
				// 认证读取成功并不能说明访客可读。只探测配置域名下的衍生图。
				if (upload || selected == "") && variant != "original" && !c.Objects.Public(c.Base+p.AssetID+"-"+variant+".jpg") {
					return Unavailable
				}
			}
		}
	}
	return nil
}

func (c *Cloud) Originals(m catalog.Manifest) (map[string]int64, error) {
	found := map[string]int64{}
	for _, s := range m.Series {
		for _, p := range s.Photos {
			size, _, err := c.Objects.Stat(Key(p.AssetID, "original"))
			if err != nil || size <= 0 {
				return nil, Unavailable
			}
			found[p.AssetID] = size
		}
	}
	return found, nil
}

func (c *Cloud) Commit(live, m catalog.Manifest, selected string) error {
	defer c.Progress.Store("")
	before, err := c.Files.Read()
	if err != nil {
		return Unavailable
	}
	old, err := c.decode(before)
	if err != nil {
		return err
	}
	if old.Revision+1 != m.Revision || !reflect.DeepEqual(old, live) {
		return store.Conflict
	}
	data, err := json.Marshal(m)
	if err != nil || len(data) > MaxManifest {
		return store.Invalid
	}
	if _, err = c.decode(data); err != nil {
		return err
	}
	if selected != "" {
		if err = c.Resources(m, selected, true); err != nil {
			return err
		}
	}
	c.Progress.Store("正在更新并回读公开清单")
	err = c.Files.Replace(before, data)
	if errors.Is(err, store.Conflict) {
		return err
	}
	// 即使替换响应丢失，也必须重新连接比对完整内容。
	actual, readErr := c.Files.Read()
	if readErr != nil {
		return Unknown
	}
	if bytes.Equal(actual, data) {
		return nil
	}
	if bytes.Equal(actual, before) {
		return Unavailable
	}
	return Unknown
}

func Verify(t Target, expected catalog.Manifest) error {
	actual, err := t.Read()
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(actual, expected) {
		return store.Conflict
	}
	return nil
}
