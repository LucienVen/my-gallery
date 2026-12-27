package store

import (
	"database/sql"
	"gallery/internal/media"
)

// AddPhoto 与资产记录、首次封面和草稿版本同事务写入。原图位置只保存在资产表。
func AddPhoto(seriesID, id, asset string, year int, size int64) Edit {
	return func(tx *sql.Tx) error {
		base := "./images/" + asset
		if _, err := tx.Exec(`INSERT INTO assets(id,original_key,display_ref,thumb_ref,status,size_bytes)
 VALUES(?,?,?,?, 'ready',?)`, asset, asset+"/"+media.OriginalName(asset), base+"-display.jpg", base+"-thumb.jpg", size); err != nil {
			return err
		}
		err := one(tx, `INSERT INTO photos(id,series_id,position,title,note,place,year,asset_id)
 SELECT ?,s.id,coalesce((SELECT max(position)+1 FROM photos WHERE series_id=s.id),0),'','','',?,?
 FROM series s WHERE id=? AND deleted_at IS NULL`, id, year, asset, seriesID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE series SET cover_id=? WHERE id=? AND cover_id IS NULL
 AND NOT EXISTS(SELECT 1 FROM photos WHERE series_id=? AND id<>?)`, id, seriesID, seriesID, id)
		return err
	}
}

// MediaAsset 只允许当前活跃照片读取本机已就绪资产。旧清单没有原图。
func (s *Store) MediaAsset(id string) (string, error) {
	var asset string
	err := s.db.QueryRow(`SELECT a.id FROM photos p JOIN series s ON s.id=p.series_id JOIN assets a ON a.id=p.asset_id
 WHERE p.id=? AND p.deleted_at IS NULL AND s.deleted_at IS NULL AND a.status='ready' AND a.original_key IS NOT NULL`, id).Scan(&asset)
	if err == sql.ErrNoRows {
		return "", Missing
	}
	return asset, err
}
