-- StreamFlix initial schema. Idempotent: safe to re-run.

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE IF NOT EXISTS users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ms_sub          VARCHAR(255) UNIQUE NOT NULL,
    email           VARCHAR(255) UNIQUE NOT NULL,
    name            VARCHAR(255) NOT NULL,
    avatar_url      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_login_at   TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS login_sessions (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    jwt_id           VARCHAR(64) UNIQUE NOT NULL,
    login_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    logout_at        TIMESTAMPTZ,
    jwt_expires_at   TIMESTAMPTZ NOT NULL,
    ip_address       VARCHAR(64),
    user_agent       TEXT,
    revoked_at       TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_login_sessions_user_id ON login_sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_login_sessions_jwt_id ON login_sessions(jwt_id);

CREATE TABLE IF NOT EXISTS watch_history (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    drive_file_id          VARCHAR(255) NOT NULL,
    video_title            TEXT NOT NULL,
    thumbnail_url          TEXT,
    watch_count            INTEGER NOT NULL DEFAULT 1,
    first_watched_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_watched_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_position_seconds  INTEGER NOT NULL DEFAULT 0,
    completed              BOOLEAN NOT NULL DEFAULT FALSE,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_watch_history_user_file
    ON watch_history(user_id, drive_file_id);
CREATE INDEX IF NOT EXISTS idx_watch_history_last_watched
    ON watch_history(user_id, last_watched_at DESC);

CREATE TABLE IF NOT EXISTS watch_events (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    drive_file_id     VARCHAR(255) NOT NULL,
    video_title       TEXT NOT NULL,
    event_type        VARCHAR(32) NOT NULL,
    position_seconds  INTEGER NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_watch_events_user_id ON watch_events(user_id, created_at DESC);
