package catalog

import (
	"crypto/rand"
	"errors"
	"strings"
)

// 旧版字段独立于运行中的 main.Catalog，避免将草稿或私有字段带入公开模型。
type legacy struct {
	Site
	Revision   int
	Base       string
	Categories []string
	Works      []struct {
		ID, File, Thumb, Note, Title, Category, Place string
		Cover                                         bool
		Year                                          int
	}
}

// 首次导入默认精选前五组，后续读取新版时完全尊重手选名单。
const initialFeatured = 5

func legacyRef(file string) string {
	if strings.HasPrefix(file, "https://") {
		return file
	}
	return "./images/" + file
}

func (r Reader) convert(old legacy) (Manifest, error) {
	if old.Base != "./images/" || old.Categories == nil || old.Works == nil {
		return Manifest{}, errors.New("旧清单结构无效")
	}
	if r.NewID == nil {
		r.NewID = rand.Text
	}
	m := Manifest{SchemaVersion: SchemaVersion, Revision: old.Revision, Site: old.Site, Series: []Series{}, FeaturedSeriesIDs: []string{}}
	groups := map[string]*Series{}
	names := map[string]bool{}
	for _, name := range old.Categories {
		key := strings.TrimSpace(name)
		if key == "" || names[key] {
			return Manifest{}, errors.New("旧系列名为空或重复")
		}
		names[key] = true
		groups[name] = &Series{Name: name}
	}
	for _, w := range old.Works {
		s := groups[w.Category]
		if s == nil || blank(w.Title) || blank(w.ID) {
			return Manifest{}, errors.New("旧作品归属、标题或标识无效")
		}
		if w.Cover {
			if s.CoverID != "" {
				return Manifest{}, errors.New("旧系列有多个封面")
			}
			s.CoverID = w.ID
		}
		if w.Thumb == "" {
			w.Thumb = w.File
		}
		s.Photos = append(s.Photos, Photo{
			ID: w.ID, AssetID: "a-" + r.NewID(),
			Title: w.Title, Note: w.Note, Year: w.Year, Place: w.Place,
			Display: legacyRef(w.File), Thumb: legacyRef(w.Thumb),
		})
	}
	for _, name := range old.Categories {
		s := groups[name]
		// 空组留在旧输入中，不能公开。
		if len(s.Photos) == 0 {
			continue
		}
		s.ID = "s-" + r.NewID()
		if s.CoverID == "" {
			s.CoverID = s.Photos[0].ID
		}
		m.Series = append(m.Series, *s)
		if len(m.FeaturedSeriesIDs) < initialFeatured {
			m.FeaturedSeriesIDs = append(m.FeaturedSeriesIDs, s.ID)
		}
	}
	return m, nil
}
