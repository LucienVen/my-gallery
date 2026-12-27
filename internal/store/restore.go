package store

import (
	"database/sql"
	"time"

	"gallery/internal/catalog"
	"gallery/internal/media"
)

// RestorePublished 仅重建可编辑记录。未引用的私有资产继续保留。
func RestorePublished(data []byte, version int64, revision int, originals map[string]int64, reader catalog.Reader) Edit {
	return func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM navigation; DELETE FROM photos; DELETE FROM series; DELETE FROM site"); err != nil {
			return err
		}
		if err := initialize(tx, data, reader); err != nil {
			return err
		}
		for id, size := range originals {
			if _, err := tx.Exec("UPDATE assets SET original_key=?,size_bytes=?,status='ready' WHERE id=?", id+"/"+media.OriginalName(id), size, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("UPDATE site SET draft_version=?", version+1); err != nil {
			return err
		}
		_, err := tx.Exec(cacheSQL, revision, string(data), time.Now().Unix())
		return err
	}
}

const cacheSQL = "INSERT OR REPLACE INTO published(id,revision,manifest_json,synced_at) VALUES(1,?,?,?)"

func (s *Store) Cache(data []byte, revision int) error {
	_, err := s.db.Exec(cacheSQL, revision, string(data), time.Now().Unix())
	return err
}
