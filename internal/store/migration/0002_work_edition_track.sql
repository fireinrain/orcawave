CREATE TABLE IF NOT EXISTS work (
    work_id       TEXT PRIMARY KEY,
    numeric_id    INTEGER NOT NULL,
    title         TEXT NOT NULL DEFAULT '',
    circle        TEXT NOT NULL DEFAULT '',
    release_date  TEXT NOT NULL DEFAULT '',
    cover_url     TEXT NOT NULL DEFAULT '',
    nsfw          INTEGER NOT NULL DEFAULT 0,
    dl_count      INTEGER NOT NULL DEFAULT 0,
    rate_average  REAL NOT NULL DEFAULT 0,
    updated_at    INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_work_numeric_id ON work(numeric_id);
CREATE INDEX IF NOT EXISTS idx_work_updated_at ON work(updated_at DESC);

CREATE TABLE IF NOT EXISTS edition (
    edition_id    TEXT PRIMARY KEY,
    work_id       TEXT NOT NULL REFERENCES work(work_id) ON DELETE CASCADE,
    kind          TEXT NOT NULL DEFAULT '',
    label         TEXT NOT NULL DEFAULT '',
    language      TEXT NOT NULL DEFAULT '',
    track_count   INTEGER NOT NULL DEFAULT 0,
    updated_at    INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_edition_work_id ON edition(work_id);

CREATE TABLE IF NOT EXISTS track (
    track_id      TEXT PRIMARY KEY,
    edition_id    TEXT NOT NULL REFERENCES edition(edition_id) ON DELETE CASCADE,
    work_id       TEXT NOT NULL REFERENCES work(work_id) ON DELETE CASCADE,
    track_index   INTEGER NOT NULL DEFAULT 0,
    title         TEXT NOT NULL DEFAULT '',
    media_type    TEXT NOT NULL DEFAULT '',
    duration_ms   INTEGER NOT NULL DEFAULT 0,
    size_bytes    INTEGER NOT NULL DEFAULT 0,
    stream_url    TEXT NOT NULL DEFAULT '',
    updated_at    INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_track_edition_id ON track(edition_id);
CREATE INDEX IF NOT EXISTS idx_track_work_id ON track(work_id, track_index);

CREATE TABLE IF NOT EXISTS favorite (
    work_id     TEXT PRIMARY KEY,
    numeric_id  INTEGER NOT NULL,
    created_at  INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_favorite_created_at ON favorite(created_at DESC);

CREATE TABLE IF NOT EXISTS play_queue (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    work_id     TEXT NOT NULL,
    track_id    TEXT NOT NULL,
    position    INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_play_queue_position ON play_queue(position);

CREATE TABLE IF NOT EXISTS listen_event (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    work_id     TEXT NOT NULL,
    track_id    TEXT NOT NULL DEFAULT '',
    event       TEXT NOT NULL,
    position_ms INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_listen_event_created_at ON listen_event(created_at DESC);
