// Package catalog 只处理公开清单，不访问文件、数据库或网络。
package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const SchemaVersion = 2

// Manifest 仅包含访客可见字段。数组顺序就是展示顺序。
type Manifest struct {
	SchemaVersion     int      `json:"schemaVersion"`
	Revision          int      `json:"revision"`
	Site              Site     `json:"site"`
	FeaturedSeriesIDs []string `json:"featuredSeriesIds"`
	Series            []Series `json:"series"`
}

type Site struct {
	Name   string `json:"name"`
	Latin  string `json:"latin"`
	About  string `json:"about"`
	Layout string `json:"layout"`
}

type Series struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Note    string  `json:"note,omitempty"`
	CoverID string  `json:"coverId"`
	Photos  []Photo `json:"photos"`
}

type Photo struct {
	ID      string `json:"id"`
	AssetID string `json:"assetId"`
	Title   string `json:"title"`
	Note    string `json:"note,omitempty"`
	Place   string `json:"place"`
	Year    int    `json:"year"`
	Display string `json:"display"`
	Thumb   string `json:"thumb"`
}

// Reader 的可信公开目录由调用方提供，不能取自清单。零值只接受本地样例路径。
type Reader struct {
	PublicBase string
	NewID      func() string // 仅首次迁移时使用，可注入可复现的测试 ID。
}

// Decode 仅在版本字段缺席时尝试旧格式。先完整解析，拒绝尾随数据。
func (r Reader) Decode(data []byte) (Manifest, error) {
	var header struct {
		Version json.RawMessage `json:"schemaVersion"`
	}
	if json.Unmarshal(data, &header) != nil {
		return Manifest{}, errors.New("清单 JSON 无效")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var m Manifest
	if header.Version == nil {
		var old legacy
		if d.Decode(&old) != nil {
			return Manifest{}, errors.New("旧清单字段无效")
		}
		var err error
		m, err = r.convert(old)
		if err != nil {
			return Manifest{}, err
		}
	} else if d.Decode(&m) != nil {
		return Manifest{}, errors.New("公开清单字段无效")
	}
	if err := r.Validate(&m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

var imageName = regexp.MustCompile(`^[\p{L}\p{N}_-][\p{L}\p{N}_.-]*\.jpg$`)

func (r Reader) public(ref string) bool {
	if name, ok := strings.CutPrefix(ref, "./images/"); ok {
		return imageName.MatchString(name)
	}
	base, err := url.Parse(r.PublicBase)
	if err != nil || base.Scheme != "https" || base.Hostname() == "" || base.User != nil || !strings.HasSuffix(r.PublicBase, "/") || strings.ContainsAny(r.PublicBase, "?#") {
		return false
	}
	name, ok := strings.CutPrefix(ref, r.PublicBase)
	return ok && imageName.MatchString(name)
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

// Validate 校验全部引用，成功后将导航去重并按系列顺序排列。
func (r Reader) Validate(m *Manifest) error {
	if m.SchemaVersion != SchemaVersion {
		return errors.New("不支持的清单版本")
	}
	if m.Revision < 0 || blank(m.Site.Name) || m.Series == nil || m.FeaturedSeriesIDs == nil {
		return errors.New("站点或清单结构无效")
	}
	switch m.Site.Layout {
	case "archive", "book", "portfolio", "grid", "single":
	default:
		return errors.New("布局无效")
	}
	wanted := map[string]bool{}
	for _, id := range m.FeaturedSeriesIDs {
		wanted[id] = true
	}
	nav := []string{}
	ids, names, photos := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, s := range m.Series {
		name := strings.TrimSpace(s.Name)
		if blank(s.ID) || ids[s.ID] || name == "" || names[name] {
			return fmt.Errorf("系列 %d 标识或名称为空或重复", i+1)
		}
		ids[s.ID], names[name] = true, true
		if wanted[s.ID] {
			nav = append(nav, s.ID)
			delete(wanted, s.ID)
		}
		cover := false
		for j, p := range s.Photos {
			if blank(p.ID) || photos[p.ID] || blank(p.AssetID) || p.Year < 1800 || p.Year > 9999 || !r.public(p.Display) || !r.public(p.Thumb) {
				return fmt.Errorf("系列 %d 的照片 %d 标识、年份或公开资源无效", i+1, j+1)
			}
			photos[p.ID] = true
			if s.CoverID == p.ID {
				cover = true
			}
		}
		if !cover {
			return fmt.Errorf("系列 %d 缺少有效封面", i+1)
		}
	}
	if len(wanted) > 0 {
		return errors.New("导航引用不存在的系列")
	}
	m.FeaturedSeriesIDs = nav
	return nil
}
