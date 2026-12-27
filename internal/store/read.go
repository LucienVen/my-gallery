package store

import (
	"database/sql"
	"gallery/internal/catalog"
	"time"
)

// Draft 是管理端快照，不能直接用于发布。
type Draft struct {
	Version    int64        `json:"draftVersion"`
	Site       catalog.Site `json:"site"`
	Series     []Series     `json:"series"`
	Navigation []string     `json:"navigation"`
	Trash      []Item       `json:"trash"`
}
type Series struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Note    string  `json:"note"`
	CoverID string  `json:"coverId"`
	Photos  []Photo `json:"photos"`
}
type Photo struct {
	catalog.Photo
	HasOriginal bool `json:"hasOriginal"`
	Hidden      bool `json:"hidden"`
}
type Item struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Parent string `json:"seriesId,omitempty"`
	Days   int64  `json:"daysLeft"`
}

// Snapshot 保持版本与各列表来自同一事务。单用户画廊只加载元数据。
func (s *Store) Snapshot() (Draft, error) {
	return s.snapshot(true)
}

// Publication 返回带公开引用的编辑快照，仍需按系列过滤可见作品。
func (s *Store) Publication() (Draft, error) { return s.snapshot(false) }
func (s *Store) snapshot(admin bool) (Draft, error) {
	d := Draft{Series: []Series{}, Navigation: []string{}, Trash: []Item{}}
	tx, err := s.db.Begin()
	if err != nil {
		return d, err
	}
	defer tx.Rollback()
	err = tx.QueryRow("SELECT draft_version,name,latin,about,layout FROM site WHERE id=1").Scan(&d.Version, &d.Site.Name, &d.Site.Latin, &d.Site.About, &d.Site.Layout)
	if err != nil {
		return d, err
	}
	index := map[string]int{}
	err = each(tx, `SELECT s.id,name,note,coalesce(cover_id,''),n.series_id IS NOT NULL
 FROM series s LEFT JOIN navigation n ON n.series_id=s.id
 WHERE deleted_at IS NULL ORDER BY position,s.id`, func(rows *sql.Rows) error {
		g := Series{Photos: []Photo{}}
		var selected bool
		if err := rows.Scan(&g.ID, &g.Name, &g.Note, &g.CoverID, &selected); err != nil {
			return err
		}
		index[g.ID] = len(d.Series)
		d.Series = append(d.Series, g)
		if selected {
			d.Navigation = append(d.Navigation, g.ID)
		}
		return nil
	})
	if err != nil {
		return d, err
	}
	err = each(tx, `SELECT p.series_id,p.id,asset_id,title,note,place,year,hidden,display_ref,thumb_ref,a.original_key IS NOT NULL
 FROM photos p JOIN assets a ON p.asset_id=a.id WHERE p.deleted_at IS NULL ORDER BY series_id,position,p.id`, func(rows *sql.Rows) error {
		var p Photo
		var parent string
		if err := rows.Scan(&parent, &p.ID, &p.AssetID, &p.Title, &p.Note, &p.Place, &p.Year, &p.Hidden, &p.Display, &p.Thumb, &p.HasOriginal); err != nil {
			return err
		}
		// 草稿资源只通过认证接口读取，公开投影另用 assets 中的相对引用。
		if admin && p.HasOriginal {
			base := "/api/v1/photos/" + p.ID
			p.Display, p.Thumb = base+"/display", base+"/thumb"
		}
		if i, ok := index[parent]; ok {
			d.Series[i].Photos = append(d.Series[i].Photos, p)
		}
		return nil
	})
	if err != nil {
		return d, err
	}
	now := time.Now().Unix()
	err = each(tx, `SELECT 'series',id,name,'',deleted_at FROM series WHERE deleted_at IS NOT NULL
 UNION ALL SELECT 'photo',id,title,series_id,deleted_at FROM photos WHERE deleted_at IS NOT NULL ORDER BY deleted_at DESC`, func(rows *sql.Rows) error {
		var item Item
		var deleted int64
		if err := rows.Scan(&item.Kind, &item.ID, &item.Name, &item.Parent, &deleted); err != nil {
			return err
		}
		item.Days = max(0, (deleted+retention-now+day-1)/day)
		d.Trash = append(d.Trash, item)
		return nil
	})
	return d, err
}

func each(tx *sql.Tx, query string, scan func(*sql.Rows) error) error {
	rows, err := tx.Query(query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err = scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
