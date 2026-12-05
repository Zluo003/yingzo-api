-- Add explicit quota_enabled switch for API key allocated quota management.
-- Forward-only migration: never include rollback DDL.

ALTER TABLE api_keys
    ADD COLUMN IF NOT EXISTS quota_enabled BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE api_keys
SET quota_enabled = TRUE
WHERE quota > 0 AND quota_enabled = FALSE;

CREATE INDEX IF NOT EXISTS idx_api_keys_user_allocated_quota
    ON api_keys (user_id)
    INCLUDE (quota, quota_used)
    WHERE deleted_at IS NULL AND (quota_enabled = TRUE OR quota > 0);
