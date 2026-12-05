package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type modelPromotionRepository struct {
	db *sql.DB
}

// NewModelPromotionRepository creates a PostgreSQL-backed ModelPromotionRepository.
func NewModelPromotionRepository(db *sql.DB) service.ModelPromotionRepository {
	return &modelPromotionRepository{db: db}
}

func (r *modelPromotionRepository) List(
	ctx context.Context,
	filter service.ModelPromotionFilter,
	now time.Time,
) ([]service.ModelPromotion, int64, service.ModelPromotionStats, error) {
	var stats service.ModelPromotionStats
	statsRow := r.db.QueryRowContext(ctx, `
SELECT
	COUNT(*)::bigint AS total,
	COUNT(*) FILTER (WHERE enabled = TRUE AND starts_at <= $1 AND ends_at > $1)::bigint AS active,
	COUNT(*) FILTER (WHERE enabled = TRUE AND starts_at > $1)::bigint AS scheduled,
	COUNT(*) FILTER (WHERE enabled = TRUE AND ends_at <= $1)::bigint AS expired,
	COUNT(*) FILTER (WHERE enabled = FALSE)::bigint AS disabled
FROM model_promotions
`, now.UTC())
	if err := statsRow.Scan(&stats.Total, &stats.Active, &stats.Scheduled, &stats.Expired, &stats.Disabled); err != nil {
		return nil, 0, stats, fmt.Errorf("query model promotion stats: %w", err)
	}

	where := make([]string, 0, 4)
	args := make([]any, 0, 6)
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if filter.Search != "" {
		like := "%" + strings.ToLower(filter.Search) + "%"
		p := addArg(like)
		where = append(where, fmt.Sprintf(`(
			LOWER(p.name) LIKE %s
			OR LOWER(p.notes) LIKE %s
			OR EXISTS (
				SELECT 1 FROM model_promotion_models pm
				WHERE pm.promotion_id = p.id AND LOWER(pm.model_code) LIKE %s
			)
			OR EXISTS (
				SELECT 1 FROM model_promotion_users pu
				JOIN users u ON u.id = pu.user_id AND u.deleted_at IS NULL
				WHERE pu.promotion_id = p.id
				  AND (LOWER(u.email) LIKE %s OR LOWER(u.username) LIKE %s OR CAST(u.id AS TEXT) = %s)
			)
		)`, p, p, p, p, p, addArg(filter.Search)))
	}

	if filter.Status != "" {
		nowPlaceholder := addArg(now.UTC())
		switch filter.Status {
		case service.PromotionStatusActive:
			where = append(where, fmt.Sprintf("(p.enabled = TRUE AND p.starts_at <= %s AND p.ends_at > %s)", nowPlaceholder, nowPlaceholder))
		case service.PromotionStatusScheduled:
			where = append(where, fmt.Sprintf("(p.enabled = TRUE AND p.starts_at > %s)", nowPlaceholder))
		case service.PromotionStatusExpired:
			where = append(where, fmt.Sprintf("(p.enabled = TRUE AND p.ends_at <= %s)", nowPlaceholder))
		case service.PromotionStatusDisabled:
			where = append(where, "p.enabled = FALSE")
		}
	}

	if filter.UserID != nil && *filter.UserID > 0 {
		p := addArg(*filter.UserID)
		where = append(where, fmt.Sprintf("EXISTS (SELECT 1 FROM model_promotion_users pu WHERE pu.promotion_id = p.id AND pu.user_id = %s)", p))
	}

	if filter.ModelCode != "" {
		p := addArg(strings.ToLower(filter.ModelCode))
		where = append(where, fmt.Sprintf("EXISTS (SELECT 1 FROM model_promotion_models pm WHERE pm.promotion_id = p.id AND LOWER(pm.model_code) = %s)", p))
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*)::bigint FROM model_promotions p"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, stats, fmt.Errorf("count model promotions: %w", err)
	}
	if total == 0 {
		return []service.ModelPromotion{}, 0, stats, nil
	}

	offset := (filter.Page - 1) * filter.PageSize
	limitP := addArg(filter.PageSize)
	offsetP := addArg(offset)
	query := fmt.Sprintf(`
SELECT p.id, p.name, p.notes, p.enabled, p.starts_at, p.ends_at, p.created_by, p.created_at, p.updated_at
FROM model_promotions p
%s
ORDER BY p.updated_at DESC, p.id DESC
LIMIT %s OFFSET %s
`, whereSQL, limitP, offsetP)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, stats, fmt.Errorf("list model promotions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]service.ModelPromotion, 0)
	for rows.Next() {
		item, scanErr := scanModelPromotion(rows)
		if scanErr != nil {
			return nil, 0, stats, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, stats, err
	}
	if err := r.hydratePromotions(ctx, items, true); err != nil {
		return nil, 0, stats, err
	}
	return items, total, stats, nil
}

func (r *modelPromotionRepository) GetByID(ctx context.Context, id int64) (*service.ModelPromotion, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, name, notes, enabled, starts_at, ends_at, created_by, created_at, updated_at
FROM model_promotions
WHERE id = $1
`, id)
	item, err := scanModelPromotion(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrModelPromotionNotFound
		}
		return nil, err
	}
	items := []service.ModelPromotion{item}
	if err := r.hydratePromotions(ctx, items, true); err != nil {
		return nil, err
	}
	return &items[0], nil
}

func (r *modelPromotionRepository) Create(ctx context.Context, input *service.ModelPromotion) (*service.ModelPromotion, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	var createdBy sql.NullInt64
	if input.CreatedBy != nil && *input.CreatedBy > 0 {
		createdBy = sql.NullInt64{Int64: *input.CreatedBy, Valid: true}
	}

	var id int64
	if err := tx.QueryRowContext(ctx, `
INSERT INTO model_promotions (name, notes, enabled, starts_at, ends_at, created_by, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
RETURNING id
`, input.Name, input.Notes, input.Enabled, input.StartsAt.UTC(), input.EndsAt.UTC(), createdBy, now).Scan(&id); err != nil {
		return nil, fmt.Errorf("insert model promotion: %w", err)
	}

	if err := insertPromotionChildren(ctx, tx, id, input.UserIDs, input.Models, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}

func (r *modelPromotionRepository) Update(ctx context.Context, input *service.ModelPromotion) (*service.ModelPromotion, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	res, err := tx.ExecContext(ctx, `
UPDATE model_promotions
SET name = $1, notes = $2, enabled = $3, starts_at = $4, ends_at = $5, updated_at = $6
WHERE id = $7
`, input.Name, input.Notes, input.Enabled, input.StartsAt.UTC(), input.EndsAt.UTC(), now, input.ID)
	if err != nil {
		return nil, fmt.Errorf("update model promotion: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, service.ErrModelPromotionNotFound
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM model_promotion_users WHERE promotion_id = $1`, input.ID); err != nil {
		return nil, fmt.Errorf("clear model promotion users: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM model_promotion_models WHERE promotion_id = $1`, input.ID); err != nil {
		return nil, fmt.Errorf("clear model promotion models: %w", err)
	}
	if err := insertPromotionChildren(ctx, tx, input.ID, input.UserIDs, input.Models, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, input.ID)
}

func (r *modelPromotionRepository) SetEnabled(ctx context.Context, id int64, enabled bool) (*service.ModelPromotion, error) {
	res, err := r.db.ExecContext(ctx, `
UPDATE model_promotions
SET enabled = $1, updated_at = $2
WHERE id = $3
`, enabled, time.Now().UTC(), id)
	if err != nil {
		return nil, fmt.Errorf("toggle model promotion: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, service.ErrModelPromotionNotFound
	}
	return r.GetByID(ctx, id)
}

func (r *modelPromotionRepository) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM model_promotions WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete model promotion: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return service.ErrModelPromotionNotFound
	}
	return nil
}

func (r *modelPromotionRepository) ListEnabledNonExpired(ctx context.Context, since time.Time) ([]service.ModelPromotion, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT id, name, notes, enabled, starts_at, ends_at, created_by, created_at, updated_at
FROM model_promotions
WHERE enabled = TRUE AND ends_at > $1
ORDER BY id ASC
`, since.UTC())
	if err != nil {
		return nil, fmt.Errorf("list enabled model promotions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]service.ModelPromotion, 0)
	for rows.Next() {
		item, scanErr := scanModelPromotion(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.hydratePromotions(ctx, items, false); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *modelPromotionRepository) ResolveUsersByIdentifiers(ctx context.Context, identifiers []string) ([]service.ModelPromotionUserSummary, error) {
	if len(identifiers) == 0 {
		return []service.ModelPromotionUserSummary{}, nil
	}
	lowerTexts := make([]string, 0, len(identifiers))
	ids := make([]int64, 0)
	for _, raw := range identifiers {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		lowerTexts = append(lowerTexts, strings.ToLower(trimmed))
		if id, err := strconv.ParseInt(trimmed, 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	if len(lowerTexts) == 0 && len(ids) == 0 {
		return []service.ModelPromotionUserSummary{}, nil
	}

	args := make([]any, 0, len(lowerTexts)+len(ids))
	conds := make([]string, 0, 3)
	if len(lowerTexts) > 0 {
		placeholders := make([]string, len(lowerTexts))
		for i, text := range lowerTexts {
			args = append(args, text)
			placeholders[i] = fmt.Sprintf("$%d", len(args))
		}
		in := strings.Join(placeholders, ",")
		conds = append(conds, fmt.Sprintf("LOWER(email) IN (%s)", in))
		conds = append(conds, fmt.Sprintf("LOWER(username) IN (%s)", in))
	}
	if len(ids) > 0 {
		placeholders := make([]string, len(ids))
		for i, id := range ids {
			args = append(args, id)
			placeholders[i] = fmt.Sprintf("$%d", len(args))
		}
		conds = append(conds, fmt.Sprintf("id IN (%s)", strings.Join(placeholders, ",")))
	}

	query := fmt.Sprintf(`
SELECT id, email, username, status
FROM users
WHERE deleted_at IS NULL AND (%s)
ORDER BY id ASC
`, strings.Join(conds, " OR "))
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("resolve promotion users: %w", err)
	}
	defer func() { _ = rows.Close() }()

	result := make([]service.ModelPromotionUserSummary, 0)
	for rows.Next() {
		var u service.ModelPromotionUserSummary
		if err := rows.Scan(&u.ID, &u.Email, &u.Username, &u.Status); err != nil {
			return nil, err
		}
		result = append(result, u)
	}
	return result, rows.Err()
}

func (r *modelPromotionRepository) ListExistingUserIDs(ctx context.Context, userIDs []int64) (map[int64]bool, error) {
	result := make(map[int64]bool, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}
	args := make([]any, len(userIDs))
	placeholders := make([]string, len(userIDs))
	for i, id := range userIDs {
		args[i] = id
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	query := fmt.Sprintf(`
SELECT id
FROM users
WHERE deleted_at IS NULL AND id IN (%s)
`, strings.Join(placeholders, ","))
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("check promotion user IDs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result[id] = true
	}
	return result, rows.Err()
}

func insertPromotionChildren(
	ctx context.Context,
	tx *sql.Tx,
	promotionID int64,
	userIDs []int64,
	models []service.ModelPromotionModelRule,
	now time.Time,
) error {
	for _, uid := range userIDs {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO model_promotion_users (promotion_id, user_id, created_at)
VALUES ($1, $2, $3)
`, promotionID, uid, now); err != nil {
			return fmt.Errorf("insert model promotion user %d: %w", uid, err)
		}
	}

	for _, m := range models {
		var defaultRatio sql.NullFloat64
		if m.DefaultDiscountRatio != nil {
			defaultRatio = sql.NullFloat64{Float64: *m.DefaultDiscountRatio, Valid: true}
		}
		var inputMode sql.NullString
		var inputVal sql.NullFloat64
		if m.InputImageDiscountMode != nil && m.InputImageDiscountValue != nil {
			inputMode = sql.NullString{String: *m.InputImageDiscountMode, Valid: true}
			inputVal = sql.NullFloat64{Float64: *m.InputImageDiscountValue, Valid: true}
		}
		var promotionModelID int64
		if err := tx.QueryRowContext(ctx, `
INSERT INTO model_promotion_models (
	promotion_id, platform, model_code, media_type,
	default_discount_ratio, input_image_discount_mode, input_image_discount_value,
	created_at, updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
RETURNING id
`, promotionID, m.Platform, m.ModelCode, m.MediaType, defaultRatio, inputMode, inputVal, now).Scan(&promotionModelID); err != nil {
			return fmt.Errorf("insert model promotion model %s/%s: %w", m.Platform, m.ModelCode, err)
		}
		for _, tier := range m.Tiers {
			if _, err := tx.ExecContext(ctx, `
INSERT INTO model_promotion_tiers (
	promotion_model_id, video_channel_id, resolution, discount_mode, discount_value
)
VALUES ($1, $2, $3, $4, $5)
`, promotionModelID, tier.VideoChannelID, tier.Resolution, tier.DiscountMode, tier.DiscountValue); err != nil {
				return fmt.Errorf("insert model promotion tier %s/%s: %w", tier.VideoChannelID, tier.Resolution, err)
			}
		}
	}
	return nil
}

func (r *modelPromotionRepository) hydratePromotions(ctx context.Context, items []service.ModelPromotion, withUserProfiles bool) error {
	if len(items) == 0 {
		return nil
	}
	byID := make(map[int64]*service.ModelPromotion, len(items))
	args := make([]any, len(items))
	placeholders := make([]string, len(items))
	for i := range items {
		items[i].UserIDs = []int64{}
		items[i].Users = []service.ModelPromotionUserSummary{}
		items[i].Models = []service.ModelPromotionModelRule{}
		byID[items[i].ID] = &items[i]
		args[i] = items[i].ID
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	inClause := strings.Join(placeholders, ",")

	if withUserProfiles {
		userRows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT pu.promotion_id, pu.user_id, COALESCE(u.email, ''), COALESCE(u.username, ''), COALESCE(u.status, 'deleted')
FROM model_promotion_users pu
LEFT JOIN users u ON u.id = pu.user_id AND u.deleted_at IS NULL
WHERE pu.promotion_id IN (%s)
ORDER BY pu.promotion_id ASC, pu.user_id ASC
`, inClause), args...)
		if err != nil {
			return fmt.Errorf("load model promotion users: %w", err)
		}
		defer func() { _ = userRows.Close() }()
		for userRows.Next() {
			var promoID int64
			var summary service.ModelPromotionUserSummary
			if err := userRows.Scan(&promoID, &summary.ID, &summary.Email, &summary.Username, &summary.Status); err != nil {
				return err
			}
			if promo := byID[promoID]; promo != nil {
				promo.UserIDs = append(promo.UserIDs, summary.ID)
				promo.Users = append(promo.Users, summary)
			}
		}
		if err := userRows.Err(); err != nil {
			return err
		}
	} else {
		userRows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT promotion_id, user_id
FROM model_promotion_users
WHERE promotion_id IN (%s)
ORDER BY promotion_id ASC, user_id ASC
`, inClause), args...)
		if err != nil {
			return fmt.Errorf("load model promotion user IDs: %w", err)
		}
		defer func() { _ = userRows.Close() }()
		for userRows.Next() {
			var promoID, userID int64
			if err := userRows.Scan(&promoID, &userID); err != nil {
				return err
			}
			if promo := byID[promoID]; promo != nil {
				promo.UserIDs = append(promo.UserIDs, userID)
			}
		}
		if err := userRows.Err(); err != nil {
			return err
		}
	}

	modelRows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT id, promotion_id, platform, model_code, media_type,
       default_discount_ratio, input_image_discount_mode, input_image_discount_value
FROM model_promotion_models
WHERE promotion_id IN (%s)
ORDER BY promotion_id ASC, platform ASC, model_code ASC
`, inClause), args...)
	if err != nil {
		return fmt.Errorf("load model promotion models: %w", err)
	}
	defer func() { _ = modelRows.Close() }()

	modelIndex := make(map[int64]*service.ModelPromotionModelRule)
	modelIDs := make([]int64, 0)
	type modelLoc struct {
		promoID int64
		idx     int
	}
	locs := make(map[int64]modelLoc)

	for modelRows.Next() {
		var m service.ModelPromotionModelRule
		var defaultRatio sql.NullFloat64
		var inputMode sql.NullString
		var inputVal sql.NullFloat64
		if err := modelRows.Scan(
			&m.ID, &m.PromotionID, &m.Platform, &m.ModelCode, &m.MediaType,
			&defaultRatio, &inputMode, &inputVal,
		); err != nil {
			return err
		}
		if defaultRatio.Valid {
			v := defaultRatio.Float64
			m.DefaultDiscountRatio = &v
		}
		if inputMode.Valid && inputVal.Valid {
			mode := inputMode.String
			val := inputVal.Float64
			m.InputImageDiscountMode = &mode
			m.InputImageDiscountValue = &val
		}
		m.Tiers = []service.ModelPromotionTierRule{}
		if promo := byID[m.PromotionID]; promo != nil {
			idx := len(promo.Models)
			promo.Models = append(promo.Models, m)
			locs[m.ID] = modelLoc{promoID: m.PromotionID, idx: idx}
			modelIDs = append(modelIDs, m.ID)
		}
	}
	if err := modelRows.Err(); err != nil {
		return err
	}
	if len(modelIDs) == 0 {
		return nil
	}
	for id, loc := range locs {
		modelIndex[id] = &byID[loc.promoID].Models[loc.idx]
	}

	tArgs := make([]any, len(modelIDs))
	tPlaceholders := make([]string, len(modelIDs))
	for i, id := range modelIDs {
		tArgs[i] = id
		tPlaceholders[i] = fmt.Sprintf("$%d", i+1)
	}
	tierRows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT id, promotion_model_id, video_channel_id, resolution, discount_mode, discount_value
FROM model_promotion_tiers
WHERE promotion_model_id IN (%s)
ORDER BY promotion_model_id ASC, video_channel_id ASC, resolution ASC
`, strings.Join(tPlaceholders, ",")), tArgs...)
	if err != nil {
		return fmt.Errorf("load model promotion tiers: %w", err)
	}
	defer func() { _ = tierRows.Close() }()

	for tierRows.Next() {
		var tier service.ModelPromotionTierRule
		if err := tierRows.Scan(&tier.ID, &tier.PromotionModelID, &tier.VideoChannelID, &tier.Resolution, &tier.DiscountMode, &tier.DiscountValue); err != nil {
			return err
		}
		if m := modelIndex[tier.PromotionModelID]; m != nil {
			m.Tiers = append(m.Tiers, tier)
		}
	}
	return tierRows.Err()
}

type modelPromotionScanner interface {
	Scan(dest ...any) error
}

func scanModelPromotion(scanner modelPromotionScanner) (service.ModelPromotion, error) {
	var item service.ModelPromotion
	var createdBy sql.NullInt64
	if err := scanner.Scan(
		&item.ID,
		&item.Name,
		&item.Notes,
		&item.Enabled,
		&item.StartsAt,
		&item.EndsAt,
		&createdBy,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		return item, err
	}
	if createdBy.Valid {
		v := createdBy.Int64
		item.CreatedBy = &v
	}
	item.StartsAt = item.StartsAt.UTC()
	item.EndsAt = item.EndsAt.UTC()
	item.UserIDs = []int64{}
	item.Users = []service.ModelPromotionUserSummary{}
	item.Models = []service.ModelPromotionModelRule{}
	return item, nil
}
