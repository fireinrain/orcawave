CREATE TABLE IF NOT EXISTS download_task (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    work_id          TEXT NOT NULL,
    numeric_id       INTEGER NOT NULL DEFAULT 0,
    work_title       TEXT NOT NULL DEFAULT '',
    track_id         TEXT NOT NULL DEFAULT '',
    track_index      INTEGER NOT NULL DEFAULT 0,
    track_title      TEXT NOT NULL DEFAULT '',
    source_url       TEXT NOT NULL DEFAULT '',
    file_name        TEXT NOT NULL DEFAULT '',
    file_path        TEXT NOT NULL DEFAULT '',
    total_bytes      INTEGER NOT NULL DEFAULT 0,
    downloaded_bytes INTEGER NOT NULL DEFAULT 0,
    status           TEXT NOT NULL DEFAULT 'pending',
    error            TEXT NOT NULL DEFAULT '',
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_download_task_track ON download_task(work_id, track_id);
CREATE INDEX IF NOT EXISTS idx_download_task_status ON download_task(status, created_at DESC);
