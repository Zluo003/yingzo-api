-- 原生阿里云 OSS 存储支持：
-- 1. 放宽 temporary_assets 与 yingzo_desktop_releases 的 storage_backend 约束，新增 'oss'；
-- 2. 新增 temporary_asset_upload_intents 表，支撑参考素材直传 OSS 时的预申请、校验与防重放提交。

ALTER TABLE temporary_assets
    DROP CONSTRAINT IF EXISTS temporary_assets_storage_backend_check;
ALTER TABLE temporary_assets
    ADD CONSTRAINT temporary_assets_storage_backend_check
    CHECK (storage_backend IN ('local', 's3', 'oss'));

ALTER TABLE yingzo_desktop_releases
    DROP CONSTRAINT IF EXISTS yingzo_desktop_releases_storage_backend_check;
ALTER TABLE yingzo_desktop_releases
    ADD CONSTRAINT yingzo_desktop_releases_storage_backend_check
    CHECK (storage_backend IN ('local', 'r2', 'oss'));

CREATE TABLE IF NOT EXISTS temporary_asset_upload_intents (
    id UUID PRIMARY KEY,
    asset_id UUID NOT NULL UNIQUE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    api_key_id BIGINT NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    group_id BIGINT REFERENCES groups(id) ON DELETE SET NULL,
    storage_backend VARCHAR(20) NOT NULL CHECK (storage_backend IN ('oss')),
    storage_key TEXT NOT NULL,
    original_filename TEXT NOT NULL,
    media_type VARCHAR(20) NOT NULL CHECK (media_type IN ('image', 'video', 'audio')),
    mime_type VARCHAR(120) NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0),
    sha256 CHAR(64) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'committed', 'expired')),
    expires_at TIMESTAMPTZ NOT NULL,
    committed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_temporary_asset_upload_intents_owner
    ON temporary_asset_upload_intents(api_key_id, user_id, status, expires_at);

CREATE INDEX IF NOT EXISTS idx_temporary_asset_upload_intents_expiry
    ON temporary_asset_upload_intents(expires_at)
    WHERE status = 'pending';
