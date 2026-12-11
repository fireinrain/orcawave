CREATE TABLE IF NOT EXISTS work_progress (
    work_id     TEXT PRIMARY KEY,
    numeric_id  INTEGER NOT NULL,
    track_index INTEGER NOT NULL DEFAULT 0,
    position_ms INTEGER NOT NULL DEFAULT 0,
    updated_at  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS history (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    work_id     TEXT NOT NULL,
    numeric_id  INTEGER NOT NULL,
    title       TEXT NOT NULL DEFAULT '',
    track_index INTEGER NOT NULL DEFAULT 0,
    position_ms INTEGER NOT NULL DEFAULT 0,
    played_at   INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_history_played_at ON history(played_at DESC);

CREATE TABLE IF NOT EXISTS setting (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS offline_work (
    work_id     TEXT PRIMARY KEY,
    numeric_id  INTEGER NOT NULL,
    title       TEXT NOT NULL DEFAULT '',
    dir_path    TEXT NOT NULL,
    bytes       INTEGER NOT NULL DEFAULT 0,
    track_count INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL
);
