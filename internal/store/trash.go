package store

import (
	"database/sql"
	"time"
)

// 删除时间为 UTC Unix 秒。回收站只清理元数据，资产和文件始终保留。
const day = 86400
const retention = 30 * day

func Remove(kind, id string) Edit {
	return func(tx *sql.Tx) error {
		now := time.Now().Unix()
		switch kind {
		case "series":
			if err := one(tx, "UPDATE series SET deleted_at=? WHERE id=? AND deleted_at IS NULL", now, id); err != nil {
				return err
			}
			_, err := tx.Exec("DELETE FROM navigation WHERE series_id=?", id)
			return err
		case "photo":
			if err := one(tx, `UPDATE photos SET deleted_at=? WHERE id=? AND deleted_at IS NULL
 AND series_id IN (SELECT id FROM series WHERE deleted_at IS NULL)`, now, id); err != nil {
				return err
			}
			_, err := tx.Exec("UPDATE series SET cover_id=NULL WHERE cover_id=?", id)
			return err
		default:
			return Invalid
		}
	}
}

func Restore(kind, id string) Edit {
	return func(tx *sql.Tx) error {
		cutoff := time.Now().Unix() - retention
		switch kind {
		case "series":
			return one(tx, "UPDATE series SET deleted_at=NULL WHERE id=? AND deleted_at>?", id, cutoff)
		case "photo":
			return one(tx, `UPDATE photos SET deleted_at=NULL WHERE id=? AND deleted_at>?
 AND series_id IN (SELECT id FROM series WHERE deleted_at IS NULL)`, id, cutoff)
		default:
			return Invalid
		}
	}
}

func Purge(kind, id string, confirm bool) Edit {
	return func(tx *sql.Tx) error {
		if !confirm {
			return Invalid
		}
		switch kind {
		case "series":
			return one(tx, "DELETE FROM series WHERE id=? AND deleted_at IS NOT NULL", id)
		case "photo":
			return one(tx, "DELETE FROM photos WHERE id=? AND deleted_at IS NOT NULL", id)
		default:
			return Invalid
		}
	}
}

func expire(tx *sql.Tx, now int64) error {
	var changed bool
	for _, q := range []string{"DELETE FROM photos WHERE deleted_at<=?", "DELETE FROM series WHERE deleted_at<=?"} {
		res, err := tx.Exec(q, now-retention)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			changed = true
		}
	}
	if changed {
		_, err := tx.Exec("UPDATE site SET draft_version=draft_version+1")
		return err
	}
	return nil
}
