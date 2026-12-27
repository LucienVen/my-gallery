package store

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"

	"gallery/internal/catalog"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Edit 仅在 Store.Save 的版本检查通过后执行。
type Edit func(*sql.Tx) error

func (s *Store) Save(version int64, edit Edit) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE site SET draft_version=draft_version+1 WHERE id=1 AND draft_version=?", version)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return Conflict
	}
	if err = edit(tx); err != nil {
		var e *sqlite.Error
		if errors.As(err, &e) && e.Code()&0xff == sqlite3.SQLITE_CONSTRAINT {
			return Invalid
		}
		return err
	}
	return tx.Commit()
}

func one(tx *sql.Tx, q string, args ...any) error {
	res, err := tx.Exec(q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return Missing
	}
	return nil
}

func Create(name string) (string, Edit) {
	id := "s-" + rand.Text()
	return id, func(tx *sql.Tx) error {
		name = strings.TrimSpace(name)
		if name == "" {
			return Invalid
		}
		_, err := tx.Exec("INSERT INTO series(id,name,position) SELECT ?,?,coalesce(max(position),-1)+1 FROM series", id, name)
		return err
	}
}

// 指针区分省略与主动清空。
type SeriesPatch struct {
	Name  *string `json:"name"`
	Note  *string `json:"note"`
	Cover *string `json:"coverId"`
}

func (p SeriesPatch) Apply(id string) Edit {
	return func(tx *sql.Tx) error {
		if p.Name == nil && p.Note == nil && p.Cover == nil {
			return Invalid
		}
		if p.Name != nil {
			name := strings.TrimSpace(*p.Name)
			if name == "" {
				return Invalid
			}
			p.Name = &name
		}
		if p.Cover != nil && *p.Cover != "" {
			var valid bool
			err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM photos WHERE id=? AND series_id=? AND hidden=0 AND deleted_at IS NULL)", *p.Cover, id).Scan(&valid)
			if err != nil {
				return err
			}
			if !valid {
				return Invalid
			}
		}
		return one(tx, `UPDATE series SET name=coalesce(?,name),note=coalesce(?,note),
 cover_id=nullif(coalesce(?,cover_id),'') WHERE id=? AND deleted_at IS NULL`, p.Name, p.Note, p.Cover, id)
	}
}

type PhotoPatch struct {
	IDs    []string `json:"ids"`
	Title  *string  `json:"title"`
	Note   *string  `json:"note"`
	Place  *string  `json:"place"`
	Year   *int     `json:"year"`
	Hidden *bool    `json:"hidden"`
}

func (p PhotoPatch) Apply(parent string) Edit {
	return func(tx *sql.Tx) error {
		if len(p.IDs) == 0 || p.Title == nil && p.Note == nil && p.Place == nil && p.Year == nil && p.Hidden == nil {
			return Invalid
		}
		if len(p.IDs) > 1 && (p.Title != nil || p.Note != nil) {
			return Invalid
		}
		seen := map[string]bool{}
		for _, id := range p.IDs {
			if seen[id] {
				return Invalid
			}
			seen[id] = true
			err := one(tx, `UPDATE photos SET title=coalesce(?,title),note=coalesce(?,note),
 place=coalesce(?,place),year=coalesce(?,year),hidden=coalesce(?,hidden)
 WHERE id=? AND deleted_at IS NULL AND series_id=? AND series_id IN (SELECT id FROM series WHERE deleted_at IS NULL)`,
				p.Title, p.Note, p.Place, p.Year, p.Hidden, id, parent)
			if err == Missing {
				return Invalid
			}
			if err != nil {
				return err
			}
		}
		_, err := tx.Exec("UPDATE series SET cover_id=NULL WHERE id=? AND cover_id IN (SELECT id FROM photos WHERE series_id=? AND hidden=1)", parent, parent)
		return err
	}
}

// Order 要求完整集合。每个 ID 必须恰好更新一行，否则整批回滚。
func Order(parent string, ids []string) Edit {
	return func(tx *sql.Tx) error {
		if ids == nil {
			return Invalid
		}
		var count int
		var err error
		if parent == "" {
			err = tx.QueryRow("SELECT count(*) FROM series WHERE deleted_at IS NULL").Scan(&count)
		} else {
			err = tx.QueryRow(`SELECT (SELECT count(*) FROM photos WHERE series_id=s.id AND deleted_at IS NULL)
 FROM series s WHERE id=? AND deleted_at IS NULL`, parent).Scan(&count)
			if err == sql.ErrNoRows {
				return Missing
			}
		}
		if err != nil {
			return err
		}
		if count != len(ids) {
			return Invalid
		}
		seen := map[string]bool{}
		for i, id := range ids {
			if seen[id] {
				return Invalid
			}
			seen[id] = true
			if parent == "" {
				err = one(tx, "UPDATE series SET position=? WHERE id=? AND deleted_at IS NULL", i, id)
			} else {
				err = one(tx, "UPDATE photos SET position=? WHERE id=? AND series_id=? AND deleted_at IS NULL", i, id, parent)
			}
			if err == Missing {
				return Invalid
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
}

func Navigation(ids []string) Edit {
	return func(tx *sql.Tx) error {
		if ids == nil {
			return Invalid
		}
		if _, err := tx.Exec("DELETE FROM navigation"); err != nil {
			return err
		}
		for _, id := range ids {
			err := one(tx, "INSERT INTO navigation SELECT id FROM series WHERE id=? AND deleted_at IS NULL", id)
			if err == Missing {
				return Invalid
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
}
func Site(site catalog.Site) Edit {
	return func(tx *sql.Tx) error {
		m := catalog.Manifest{SchemaVersion: catalog.SchemaVersion, Site: site, Series: []catalog.Series{}, FeaturedSeriesIDs: []string{}}
		if (catalog.Reader{}).Validate(&m) != nil {
			return Invalid
		}
		return one(tx, "UPDATE site SET name=?,latin=?,about=?,layout=? WHERE id=1", site.Name, site.Latin, site.About, site.Layout)
	}
}
