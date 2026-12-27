CREATE TABLE site (
 id INTEGER PRIMARY KEY CHECK(id=1), name TEXT NOT NULL, latin TEXT NOT NULL,
 about TEXT NOT NULL, layout TEXT NOT NULL, draft_version INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE series (
 id TEXT PRIMARY KEY NOT NULL, name TEXT NOT NULL, note TEXT NOT NULL DEFAULT '',
 position INTEGER NOT NULL, cover_id TEXT REFERENCES photos(id) ON DELETE SET NULL,
 deleted_at INTEGER
);
CREATE UNIQUE INDEX live_names ON series(name) WHERE deleted_at IS NULL;
CREATE INDEX series_order ON series(deleted_at,position);
CREATE TABLE assets (
 id TEXT PRIMARY KEY NOT NULL, original_key TEXT, display_ref TEXT NOT NULL,
 thumb_ref TEXT NOT NULL, status TEXT NOT NULL, size_bytes INTEGER
);
CREATE TABLE photos (
 id TEXT PRIMARY KEY NOT NULL, series_id TEXT NOT NULL REFERENCES series(id) ON DELETE CASCADE,
 position INTEGER NOT NULL, title TEXT NOT NULL, note TEXT NOT NULL, place TEXT NOT NULL,
 year INTEGER NOT NULL CHECK(year BETWEEN 1800 AND 9999), hidden INTEGER NOT NULL DEFAULT 0,
 deleted_at INTEGER, asset_id TEXT NOT NULL REFERENCES assets(id)
);
CREATE INDEX photo_order ON photos(series_id,deleted_at,position);
CREATE INDEX photo_expiry ON photos(deleted_at);
CREATE TABLE navigation (series_id TEXT PRIMARY KEY REFERENCES series(id) ON DELETE CASCADE);
CREATE TABLE published (id INTEGER PRIMARY KEY CHECK(id=1), revision INTEGER NOT NULL,
 manifest_json TEXT NOT NULL, synced_at INTEGER NOT NULL);
PRAGMA user_version=1;
