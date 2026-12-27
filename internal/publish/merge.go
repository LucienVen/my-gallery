// Package publish 在最近公开清单上合入一个范围，不序列化整个草稿。
package publish

import (
	"slices"

	"gallery/internal/catalog"
	"gallery/internal/store"
)

type Request struct {
	Scope            string `json:"scope"`
	SeriesID         string `json:"seriesId"`
	DraftVersion     int64  `json:"draftVersion"`
	ExpectedRevision *int   `json:"expectedRevision"`
}

func Project(s store.Series) catalog.Series {
	g := catalog.Series{ID: s.ID, Name: s.Name, Note: s.Note, CoverID: s.CoverID}
	for _, p := range s.Photos {
		if !p.Hidden {
			g.Photos = append(g.Photos, p.Photo)
		}
	}
	return g
}

// Merge 不改变原清单。新系列追加，已发布系列原位替换。
func Merge(live catalog.Manifest, d store.Draft, r Request, reader catalog.Reader) (catalog.Manifest, error) {
	if r.ExpectedRevision == nil {
		return live, store.Invalid
	}
	if *r.ExpectedRevision != live.Revision || r.DraftVersion != d.Version {
		return live, store.Conflict
	}
	next := live
	next.Series = slices.Clone(live.Series)
	next.FeaturedSeriesIDs = slices.Clone(live.FeaturedSeriesIDs)
	i := slices.IndexFunc(next.Series, func(s catalog.Series) bool { return s.ID == r.SeriesID })
	switch r.Scope {
	case "series":
		j := slices.IndexFunc(d.Series, func(s store.Series) bool { return s.ID == r.SeriesID })
		if j < 0 {
			return live, store.Missing
		}
		group := Project(d.Series[j])
		// 只转换本次公开投影，保留草稿内的逻辑引用。
		if reader.PublicBase != "" {
			for k, p := range group.Photos {
				group.Photos[k].Display = reader.PublicBase + p.AssetID + "-display.jpg"
				group.Photos[k].Thumb = reader.PublicBase + p.AssetID + "-thumb.jpg"
			}
		}
		if i < 0 {
			next.Series = append(next.Series, group)
		} else {
			next.Series[i] = group
		}
	case "withdraw":
		if i < 0 {
			return live, store.Missing
		}
		next.Series = slices.Delete(next.Series, i, i+1)
		next.FeaturedSeriesIDs = slices.DeleteFunc(next.FeaturedSeriesIDs, func(id string) bool { return id == r.SeriesID })
	case "navigation":
		next.FeaturedSeriesIDs = []string{}
		for _, s := range live.Series {
			if slices.Contains(d.Navigation, s.ID) {
				next.FeaturedSeriesIDs = append(next.FeaturedSeriesIDs, s.ID)
			}
		}
	case "order":
		groups := map[string]catalog.Series{}
		for _, s := range live.Series {
			groups[s.ID] = s
		}
		next.Series = []catalog.Series{}
		for _, s := range d.Series {
			if g, ok := groups[s.ID]; ok {
				next.Series = append(next.Series, g)
			}
		}
		if len(next.Series) != len(groups) {
			return live, store.Conflict
		}
	case "site":
		next.Site = d.Site
	case "restore":
		if live.Revision == 0 {
			return live, store.Missing
		}
		return live, nil
	default:
		return live, store.Invalid
	}
	next.Revision++
	if reader.Validate(&next) != nil {
		return live, store.Invalid
	}
	return next, nil
}
