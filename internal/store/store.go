// Package store 管理本机草稿。一次写入与版本递增共用一个事务。
package store

import (
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"gallery/internal/catalog"
	_ "modernc.org/sqlite"
)

//go:embed 001.sql
var schema string

var (
	Invalid  = errors.New("草稿参数或关联无效")
	Conflict = errors.New("草稿已更新，请刷新")
	Missing  = errors.New("记录不存在")
)

type Store struct{ db *sql.DB }

func (s *Store) Close() error { return s.db.Close() }

// Open 仅在新库首次初始化时导入显式提供的样例。导入失败不留下半成品。
func Open(path string, seed []byte) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: abs, RawQuery: "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db}
	if err = s.init(seed); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) init(seed []byte) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var v int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	switch v {
	case 0:
		if _, err = tx.Exec(schema); err != nil {
			return err
		}
		if err = initialize(tx, seed, catalog.Reader{}); err != nil {
			return err
		}
	case 1:
	default:
		return errors.New("未知数据库版本")
	}
	if err = expire(tx, time.Now().Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

func initialize(tx *sql.Tx, seed []byte, reader catalog.Reader) error {
	if seed == nil {
		_, err := tx.Exec("INSERT INTO site VALUES(1,'山外','','','archive',1)")
		return err
	}
	m, err := reader.Decode(seed)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO site VALUES(1,?,?,?,?,1)", m.Site.Name, m.Site.Latin, m.Site.About, m.Site.Layout); err != nil {
		return err
	}
	// 公开模型会略过空组，按旧分类顺序补回本地草稿。
	var old struct{ Categories []string }
	if err = json.Unmarshal(seed, &old); err != nil {
		return err
	}
	groups := m.Series
	if old.Categories != nil {
		byName := map[string]catalog.Series{}
		for _, g := range m.Series {
			byName[g.Name] = g
		}
		groups = nil
		for _, name := range old.Categories {
			g, ok := byName[name]
			if !ok {
				g = catalog.Series{ID: "s-" + rand.Text(), Name: name}
			}
			groups = append(groups, g)
		}
	}
	for i, g := range groups {
		if _, err = tx.Exec("INSERT INTO series(id,name,note,position) VALUES(?,?,?,?)", g.ID, strings.TrimSpace(g.Name), g.Note, i); err != nil {
			return err
		}
		for j, p := range g.Photos {
			if _, err = tx.Exec("INSERT INTO assets(id,display_ref,thumb_ref,status) VALUES(?,?,?,'display_only') ON CONFLICT(id) DO UPDATE SET display_ref=excluded.display_ref,thumb_ref=excluded.thumb_ref,original_key=NULL,size_bytes=NULL,status='display_only'", p.AssetID, p.Display, p.Thumb); err != nil {
				return err
			}
			if _, err = tx.Exec("INSERT INTO photos(id,series_id,position,title,note,place,year,asset_id) VALUES(?,?,?,?,?,?,?,?)", p.ID, g.ID, j, p.Title, p.Note, p.Place, p.Year, p.AssetID); err != nil {
				return err
			}
		}
		if g.CoverID != "" {
			if _, err = tx.Exec("UPDATE series SET cover_id=? WHERE id=?", g.CoverID, g.ID); err != nil {
				return err
			}
		}
	}
	for _, id := range m.FeaturedSeriesIDs {
		if _, err = tx.Exec("INSERT INTO navigation VALUES(?)", id); err != nil {
			return err
		}
	}
	// 示例仅初始化草稿，不冒充已发布的线上快照。
	return nil
}
