package publish

import (
	"bytes"
	"encoding/json"
	"errors"
	"gallery/internal/catalog"
	"gallery/internal/media"
	"gallery/internal/store"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

// Local 由本机服务单写，公开文件与私有媒体分开存放。
type Local struct{ Root string }

func (l Local) path() string             { return filepath.Join(l.Root, "published", "gallery.json") }
func (l Local) Image(name string) string { return filepath.Join(l.Root, "published", "images", name) }

func (l Local) Read() (catalog.Manifest, error) {
	b, err := os.ReadFile(l.path())
	if errors.Is(err, os.ErrNotExist) {
		return catalog.Manifest{SchemaVersion: 2, Site: catalog.Site{Name: "山外", Latin: "SHANWAI", Layout: "archive"}, Series: []catalog.Series{}, FeaturedSeriesIDs: []string{}}, nil
	}
	if err != nil {
		return catalog.Manifest{}, err
	}
	return (catalog.Reader{}).Decode(b)
}

// atomicWrite 在同目录关闭、同步临时文件后再替换，失败不留下半份清单。
func atomicWrite(dst string, r io.Reader) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".stage-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = io.Copy(f, r)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), dst)
}

func ready(path string) bool {
	f, err := os.Stat(path)
	return err == nil && f.Mode().IsRegular() && f.Size() > 0
}

// Resources 仅允许两种衍生图文件名。未发布资产只能来自本次选中的系列。
func (l Local) Resources(m catalog.Manifest, selected string, copyFiles bool) error {
	for _, s := range m.Series {
		for _, p := range s.Photos {
			for variant, ref := range map[string]string{"display": p.Display, "thumb": p.Thumb} {
				name := strings.TrimPrefix(ref, "./images/")
				dst := l.Image(name)
				if ready(dst) {
					continue
				}
				if selected != s.ID {
					return store.Invalid
				}
				src := filepath.Join("public", "images", name)
				if !ready(src) {
					if name != p.AssetID+"-"+variant+".jpg" || !filepath.IsLocal(p.AssetID) || filepath.Base(p.AssetID) != p.AssetID || p.AssetID == "." {
						return store.Invalid
					}
					src = filepath.Join(l.Root, "media", p.AssetID, variant+".jpg")
					if !ready(src) {
						return store.Invalid
					}
				}
				if copyFiles {
					f, err := os.Open(src)
					if err != nil {
						return err
					}
					err = atomicWrite(dst, f)
					f.Close()
					if err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func (l Local) Commit(live, m catalog.Manifest, selected string) error {
	if (catalog.Reader{}).Validate(&m) != nil {
		return store.Invalid
	}
	if err := l.Resources(m, selected, true); err != nil {
		return err
	}
	old, err := l.Read()
	if err != nil {
		return err
	}
	if old.Revision+1 != m.Revision || !reflect.DeepEqual(old, live) {
		return store.Conflict
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err = atomicWrite(l.path(), bytes.NewReader(data)); err != nil {
		return err
	}
	actual, err := l.Read()
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(actual, m) {
		return store.Conflict
	}
	return nil
}

// Originals 仅按服务端生成的资产名关联仍在本机的原片，不接受清单提供文件路径。
func (l Local) Originals(m catalog.Manifest) (map[string]int64, error) {
	found := map[string]int64{}
	for _, s := range m.Series {
		for _, p := range s.Photos {
			if !strings.HasPrefix(p.AssetID, "a-") || p.Display != "./images/"+p.AssetID+"-display.jpg" || p.Thumb != "./images/"+p.AssetID+"-thumb.jpg" {
				continue
			}
			root := filepath.Join(l.Root, "media", p.AssetID)
			f, err := os.Stat(filepath.Join(root, media.OriginalName(p.AssetID)))
			if err == nil && f.Mode().IsRegular() && f.Size() > 0 && ready(filepath.Join(root, "display.jpg")) && ready(filepath.Join(root, "thumb.jpg")) {
				found[p.AssetID] = f.Size()
			}
		}
	}
	return found, nil
}
