-- +goose Up
CREATE TABLE IF NOT EXISTS artist_mbz_info (
    artist_id       INTEGER PRIMARY KEY REFERENCES artists(id) ON DELETE CASCADE,
    musicbrainz_id  TEXT NOT NULL,
    artist_type     TEXT NOT NULL DEFAULT '',
    gender          TEXT NOT NULL DEFAULT '',
    disambiguation  TEXT NOT NULL DEFAULT '',
    area            TEXT NOT NULL DEFAULT '',
    begin_area      TEXT NOT NULL DEFAULT '',
    life_span_begin TEXT NOT NULL DEFAULT '',
    life_span_end   TEXT NOT NULL DEFAULT '',
    life_span_ended INTEGER NOT NULL DEFAULT 0,
    genres          TEXT NOT NULL DEFAULT '[]',
    annotation      TEXT NOT NULL DEFAULT '',
    bio             TEXT NOT NULL DEFAULT '',
    bio_url         TEXT NOT NULL DEFAULT '',
    official_url    TEXT NOT NULL DEFAULT '',
    fetched_at      INTEGER NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS artist_mbz_info;
