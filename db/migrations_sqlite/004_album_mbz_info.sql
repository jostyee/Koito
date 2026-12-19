-- +goose Up
CREATE TABLE IF NOT EXISTS album_mbz_info (
    album_id           INTEGER PRIMARY KEY REFERENCES releases(id) ON DELETE CASCADE,
    musicbrainz_id     TEXT NOT NULL,
    release_group_id   TEXT NOT NULL DEFAULT '',
    primary_type       TEXT NOT NULL DEFAULT '',
    secondary_types    TEXT NOT NULL DEFAULT '[]',
    first_release_date TEXT NOT NULL DEFAULT '',
    release_date       TEXT NOT NULL DEFAULT '',
    country            TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL DEFAULT '',
    label              TEXT NOT NULL DEFAULT '',
    catalog_number     TEXT NOT NULL DEFAULT '',
    barcode            TEXT NOT NULL DEFAULT '',
    disambiguation     TEXT NOT NULL DEFAULT '',
    genres             TEXT NOT NULL DEFAULT '[]',
    annotation         TEXT NOT NULL DEFAULT '',
    bio                TEXT NOT NULL DEFAULT '',
    bio_url            TEXT NOT NULL DEFAULT '',
    official_url       TEXT NOT NULL DEFAULT '',
    fetched_at         INTEGER NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS album_mbz_info;
