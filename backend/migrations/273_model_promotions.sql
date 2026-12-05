-- Model promotional discounts for Yingzo Agent global public pricing.
-- Forward-only migration: never include rollback DDL.

CREATE TABLE IF NOT EXISTS model_promotions (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(120) NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT model_promotions_time_range_check CHECK (ends_at > starts_at)
);

CREATE INDEX IF NOT EXISTS idx_model_promotions_window
    ON model_promotions (enabled, starts_at, ends_at);

CREATE TABLE IF NOT EXISTS model_promotion_users (
    promotion_id BIGINT NOT NULL REFERENCES model_promotions(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (promotion_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_model_promotion_users_user_id
    ON model_promotion_users (user_id, promotion_id);

CREATE TABLE IF NOT EXISTS model_promotion_models (
    id BIGSERIAL PRIMARY KEY,
    promotion_id BIGINT NOT NULL REFERENCES model_promotions(id) ON DELETE CASCADE,
    platform VARCHAR(32) NOT NULL,
    model_code VARCHAR(160) NOT NULL,
    media_type VARCHAR(16) NOT NULL,
    default_discount_ratio DECIMAL(10,6),
    input_image_discount_mode VARCHAR(16),
    input_image_discount_value DECIMAL(20,10),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT model_promotion_models_unique UNIQUE (promotion_id, platform, model_code),
    CONSTRAINT model_promotion_models_media_type_check CHECK (media_type IN ('text', 'image', 'video', 'audio')),
    CONSTRAINT model_promotion_models_default_ratio_check CHECK (
        default_discount_ratio IS NULL
        OR (default_discount_ratio >= 0 AND default_discount_ratio <= 1)
    ),
    CONSTRAINT model_promotion_models_input_image_check CHECK (
        (input_image_discount_mode IS NULL AND input_image_discount_value IS NULL)
        OR (input_image_discount_mode = 'ratio' AND input_image_discount_value IS NOT NULL AND input_image_discount_value >= 0 AND input_image_discount_value <= 1)
        OR (input_image_discount_mode = 'fixed_price' AND input_image_discount_value IS NOT NULL AND input_image_discount_value >= 0)
    )
);

CREATE TABLE IF NOT EXISTS model_promotion_tiers (
    id BIGSERIAL PRIMARY KEY,
    promotion_model_id BIGINT NOT NULL REFERENCES model_promotion_models(id) ON DELETE CASCADE,
    video_channel_id VARCHAR(64) NOT NULL DEFAULT '' REFERENCES video_channels(id),
    resolution VARCHAR(64) NOT NULL,
    discount_mode VARCHAR(16) NOT NULL,
    discount_value DECIMAL(20,10) NOT NULL,
    CONSTRAINT model_promotion_tiers_unique UNIQUE (promotion_model_id, video_channel_id, resolution),
    CONSTRAINT model_promotion_tiers_discount_check CHECK (
        (discount_mode = 'ratio' AND discount_value >= 0 AND discount_value <= 1)
        OR (discount_mode = 'fixed_price' AND discount_value >= 0)
    )
);
