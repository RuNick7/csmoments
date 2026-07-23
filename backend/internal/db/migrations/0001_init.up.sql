CREATE TABLE users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    display_name  TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash   BYTEA PRIMARY KEY,
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    user_agent   TEXT,
    ip_address   TEXT
);

CREATE INDEX idx_sessions_user_id ON sessions(user_id);

CREATE TABLE demos (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    uploader_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    original_filename      TEXT NOT NULL,
    status                 TEXT NOT NULL CHECK (status IN ('uploaded', 'processing', 'ready', 'failed')),
    raw_size_bytes         BIGINT NOT NULL,
    compressed_size_bytes  BIGINT,
    log_size_bytes         BIGINT,
    map_name               TEXT,
    demo_recorded_at       TIMESTAMPTZ,
    storage_key_demo       TEXT,
    storage_key_log        TEXT,
    error_message          TEXT,
    uploaded_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    processing_started_at  TIMESTAMPTZ,
    processed_at           TIMESTAMPTZ
);

CREATE INDEX idx_demos_uploader_id ON demos(uploader_id);
CREATE INDEX idx_demos_status ON demos(status);

CREATE TABLE storage_counters (
    id          SMALLINT PRIMARY KEY CHECK (id = 1),
    demo_count  INT NOT NULL DEFAULT 0,
    total_bytes BIGINT NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO storage_counters (id, demo_count, total_bytes) VALUES (1, 0, 0);
