package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/shopspring/decimal"
)

const (
	PromotionDiscountModeRatio      = "ratio"
	PromotionDiscountModeFixedPrice = "fixed_price"

	PromotionStatusActive    = "active"
	PromotionStatusScheduled = "scheduled"
	PromotionStatusExpired   = "expired"
	PromotionStatusDisabled  = "disabled"

	modelPromotionCacheTTL        = 5 * time.Second
	modelPromotionCacheLookback   = time.Minute
	modelPromotionMaxNameRunes    = 120
	modelPromotionMaxNotesRunes   = 2000
	modelPromotionMaxResolveItems = 500
)

var (
	ErrModelPromotionNotFound = infraerrors.NotFound("MODEL_PROMOTION_NOT_FOUND", "Model promotion not found")
)

// ModelPromotionUserSummary is a lightweight user projection attached to a promotion.
type ModelPromotionUserSummary struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	Username string `json:"username"`
	Status   string `json:"status"`
}

// ModelPromotionTierRule overrides the discount for one concrete media tier
// (e.g. Seedance video channel × resolution, image resolution/operation, Suno tier).
type ModelPromotionTierRule struct {
	ID               int64   `json:"id,omitempty"`
	PromotionModelID int64   `json:"promotion_model_id,omitempty"`
	VideoChannelID   string  `json:"video_channel_id"`
	Resolution       string  `json:"resolution"`
	DiscountMode     string  `json:"discount_mode"`
	DiscountValue    float64 `json:"discount_value"`
}

// ModelPromotionModelRule describes discount rules for one Yingzo Agent model inside a promotion.
type ModelPromotionModelRule struct {
	ID                      int64                    `json:"id,omitempty"`
	PromotionID             int64                    `json:"promotion_id,omitempty"`
	Platform                string                   `json:"platform"`
	ModelCode               string                   `json:"model_code"`
	MediaType               string                   `json:"media_type"`
	DefaultDiscountRatio    *float64                 `json:"default_discount_ratio,omitempty"`
	InputImageDiscountMode  *string                  `json:"input_image_discount_mode,omitempty"`
	InputImageDiscountValue *float64                 `json:"input_image_discount_value,omitempty"`
	Tiers                   []ModelPromotionTierRule `json:"tiers"`
}

// ModelPromotion is a time-bounded promotional discount campaign targeting specific users and models.
type ModelPromotion struct {
	ID        int64                       `json:"id"`
	Name      string                      `json:"name"`
	Notes     string                      `json:"notes"`
	Enabled   bool                        `json:"enabled"`
	Status    string                      `json:"status"`
	StartsAt  time.Time                   `json:"starts_at"`
	EndsAt    time.Time                   `json:"ends_at"`
	CreatedBy *int64                      `json:"created_by,omitempty"`
	CreatedAt time.Time                   `json:"created_at"`
	UpdatedAt time.Time                   `json:"updated_at"`
	UserIDs   []int64                     `json:"user_ids"`
	Users     []ModelPromotionUserSummary `json:"users"`
	Models    []ModelPromotionModelRule   `json:"models"`
}

// ComputeStatus derives the lifecycle status of a promotion at the given instant.
func (p *ModelPromotion) ComputeStatus(at time.Time) string {
	if p == nil || !p.Enabled {
		return PromotionStatusDisabled
	}
	if at.Before(p.StartsAt) {
		return PromotionStatusScheduled
	}
	if !at.Before(p.EndsAt) {
		return PromotionStatusExpired
	}
	return PromotionStatusActive
}

// IsActiveAt reports whether the promotion is enabled and covers the [StartsAt, EndsAt) instant.
func (p *ModelPromotion) IsActiveAt(at time.Time) bool {
	return p != nil && p.Enabled && !at.Before(p.StartsAt) && at.Before(p.EndsAt)
}

// ModelPromotionFilter describes list filters for admin pagination.
type ModelPromotionFilter struct {
	Search    string
	Status    string
	UserID    *int64
	ModelCode string
	Page      int
	PageSize  int
}

// ModelPromotionStats aggregates campaign counts by lifecycle state.
type ModelPromotionStats struct {
	Total     int64 `json:"total"`
	Active    int64 `json:"active"`
	Scheduled int64 `json:"scheduled"`
	Expired   int64 `json:"expired"`
	Disabled  int64 `json:"disabled"`
}

// ModelPromotionListResult holds a paginated promotion list with global lifecycle stats.
type ModelPromotionListResult struct {
	Items    []ModelPromotion    `json:"items"`
	Total    int64               `json:"total"`
	Page     int                 `json:"page"`
	PageSize int                 `json:"page_size"`
	Stats    ModelPromotionStats `json:"stats"`
}

// ModelPromotionResolveUsersResult returns matched users and unmatched raw tokens.
type ModelPromotionResolveUsersResult struct {
	Matched   []ModelPromotionUserSummary `json:"matched"`
	Unmatched []string                    `json:"unmatched"`
}

// ModelPromotionCatalogItem combines Yingzo Agent model configuration with public reference prices.
type ModelPromotionCatalogItem struct {
	AgentGroupModel
	PublicPrices []YingzoModelPrice `json:"public_prices"`
}

// ModelPromotionCatalog provides the global public Yingzo Agent models and video channels for the admin builder.
type ModelPromotionCatalog struct {
	GroupID       int64                       `json:"group_id"`
	GroupName     string                      `json:"group_name"`
	Currency      string                      `json:"currency"`
	AsOf          time.Time                   `json:"as_of"`
	VideoChannels []VideoChannel              `json:"video_channels"`
	Models        []ModelPromotionCatalogItem `json:"models"`
}

// ModelPromotionRepository persists promotional discount campaigns.
type ModelPromotionRepository interface {
	List(ctx context.Context, filter ModelPromotionFilter, now time.Time) ([]ModelPromotion, int64, ModelPromotionStats, error)
	GetByID(ctx context.Context, id int64) (*ModelPromotion, error)
	Create(ctx context.Context, input *ModelPromotion) (*ModelPromotion, error)
	Update(ctx context.Context, input *ModelPromotion) (*ModelPromotion, error)
	SetEnabled(ctx context.Context, id int64, enabled bool) (*ModelPromotion, error)
	Delete(ctx context.Context, id int64) error
	ListEnabledNonExpired(ctx context.Context, since time.Time) ([]ModelPromotion, error)
	ResolveUsersByIdentifiers(ctx context.Context, identifiers []string) ([]ModelPromotionUserSummary, error)
	ListExistingUserIDs(ctx context.Context, userIDs []int64) (map[int64]bool, error)
}

type modelPromotionSnapshot struct {
	since     time.Time
	expiresAt time.Time
	byUser    map[int64][]*ModelPromotion
}

// ModelPromotionService manages promotional discount campaigns and evaluates runtime discounts.
type ModelPromotionService struct {
	repo    ModelPromotionRepository
	catalog *AgentModelCatalogService
	plaza   *ModelPlazaService

	cacheMu  sync.Mutex
	snapshot *modelPromotionSnapshot
}

// NewModelPromotionService constructs the service and attaches it to catalog without creating a Wire cycle.
func NewModelPromotionService(
	repo ModelPromotionRepository,
	catalog *AgentModelCatalogService,
	plaza *ModelPlazaService,
) *ModelPromotionService {
	svc := &ModelPromotionService{
		repo:    repo,
		catalog: catalog,
		plaza:   plaza,
	}
	if catalog != nil {
		catalog.SetPromotionService(svc)
	}
	return svc
}

// InvalidateCache drops the in-process promotion snapshot cache immediately.
func (s *ModelPromotionService) InvalidateCache() {
	if s == nil {
		return
	}
	s.cacheMu.Lock()
	s.snapshot = nil
	s.cacheMu.Unlock()
}

func (s *ModelPromotionService) loadPromotionsForUser(ctx context.Context, userID int64, at time.Time) []*ModelPromotion {
	if s == nil || s.repo == nil || userID <= 0 {
		return nil
	}
	now := time.Now().UTC()
	if at.IsZero() {
		at = now
	}
	at = at.UTC()

	s.cacheMu.Lock()
	snap := s.snapshot
	if snap != nil && now.Before(snap.expiresAt) && !at.Before(snap.since) {
		list := snap.byUser[userID]
		s.cacheMu.Unlock()
		return list
	}
	s.cacheMu.Unlock()

	since := now.Add(-modelPromotionCacheLookback)
	useCache := !at.Before(since)
	querySince := since
	if !useCache {
		querySince = at
	}
	items, err := s.repo.ListEnabledNonExpired(ctx, querySince)
	if err != nil {
		slog.Warn("model_promotion_snapshot_load_failed", "user_id", userID, "error", err)
		return nil
	}
	byUser := indexPromotionsByUser(items)
	if useCache {
		s.cacheMu.Lock()
		s.snapshot = &modelPromotionSnapshot{
			since:     since,
			expiresAt: now.Add(modelPromotionCacheTTL),
			byUser:    byUser,
		}
		s.cacheMu.Unlock()
	}
	return byUser[userID]
}

func indexPromotionsByUser(items []ModelPromotion) map[int64][]*ModelPromotion {
	byUser := make(map[int64][]*ModelPromotion)
	for i := range items {
		promo := items[i]
		p := &promo
		for _, uid := range p.UserIDs {
			byUser[uid] = append(byUser[uid], p)
		}
	}
	return byUser
}

func quantizeRatioProduct(base, ratio float64) float64 {
	if base <= 0 || ratio <= 0 {
		return 0
	}
	if math.IsNaN(base) || math.IsInf(base, 0) || math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		return base
	}
	val, _ := decimal.NewFromFloat(base).Mul(decimal.NewFromFloat(ratio)).Round(UsageBillingMonetaryScale).Float64()
	if val < 0 {
		return 0
	}
	return val
}

func matchPromotionModelRule(promo *ModelPromotion, platform, modelCode string) *ModelPromotionModelRule {
	if promo == nil {
		return nil
	}
	normPlatform := normalizeAgentPlatform(platform)
	normModel := strings.TrimSpace(modelCode)
	for i := range promo.Models {
		rule := &promo.Models[i]
		if normalizeAgentPlatform(rule.Platform) == normPlatform && strings.TrimSpace(rule.ModelCode) == normModel {
			return rule
		}
	}
	return nil
}

// ApplyTextRate evaluates the lowest active text/token multiplier for userID at the given instant.
// Overlapping promotions never stack; the minimum ratio wins and never raises baseRate.
func (s *ModelPromotionService) ApplyTextRate(
	ctx context.Context,
	userID int64,
	at time.Time,
	platform string,
	modelCode string,
	baseRate float64,
) (float64, bool) {
	if s == nil || userID <= 0 || baseRate <= 0 || math.IsNaN(baseRate) || math.IsInf(baseRate, 0) {
		return baseRate, false
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	promos := s.loadPromotionsForUser(ctx, userID, at)
	if len(promos) == 0 {
		return baseRate, false
	}
	bestRatio := 1.0
	found := false
	for _, promo := range promos {
		if !promo.IsActiveAt(at) {
			continue
		}
		rule := matchPromotionModelRule(promo, platform, modelCode)
		if rule == nil || rule.DefaultDiscountRatio == nil {
			continue
		}
		r := *rule.DefaultDiscountRatio
		if math.IsNaN(r) || math.IsInf(r, 0) || r < 0 || r > 1 {
			continue
		}
		if !found || r < bestRatio {
			bestRatio = r
			found = true
		}
	}
	if !found || bestRatio >= 1.0 {
		return baseRate, false
	}
	effective := quantizeRatioProduct(baseRate, bestRatio)
	if effective < baseRate {
		return effective, true
	}
	return baseRate, false
}

// ApplyMediaUnitPrice evaluates the lowest active media unit price for one concrete tier.
// Explicit tier rules override a model's default_discount_ratio within the same promotion.
// Across multiple active promotions, the lowest candidate wins and is capped at basePrice.
func (s *ModelPromotionService) ApplyMediaUnitPrice(
	ctx context.Context,
	userID int64,
	at time.Time,
	platform string,
	modelCode string,
	videoChannelID string,
	resolution string,
	basePrice float64,
) (float64, bool) {
	if s == nil || userID <= 0 || basePrice <= 0 || math.IsNaN(basePrice) || math.IsInf(basePrice, 0) {
		return basePrice, false
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	promos := s.loadPromotionsForUser(ctx, userID, at)
	if len(promos) == 0 {
		return basePrice, false
	}
	normRes := normalizeResolutionForLookup(platform, modelCode, resolution)
	best := basePrice
	applied := false
	for _, promo := range promos {
		if !promo.IsActiveAt(at) {
			continue
		}
		rule := matchPromotionModelRule(promo, platform, modelCode)
		if rule == nil {
			continue
		}
		candidate, ok := evaluateMediaRuleCandidate(rule, videoChannelID, normRes, basePrice)
		if !ok {
			continue
		}
		if candidate < best {
			best = candidate
			applied = true
		}
	}
	if !applied {
		return basePrice, false
	}
	return best, true
}

func normalizeResolutionForLookup(platform, modelCode, resolution string) string {
	res := strings.TrimSpace(resolution)
	if IsSeedreamModel(modelCode) {
		if normalized, err := normalizeSeedreamPriceTier(res); err == nil {
			return normalized
		}
	}
	if normalizeAgentPlatform(platform) == PlatformVideo {
		if normalized, err := normalizeAgentPriceResolution(AgentMediaTypeVideo, res); err == nil {
			return normalized
		}
	}
	return res
}

func evaluateMediaRuleCandidate(rule *ModelPromotionModelRule, videoChannelID, resolution string, basePrice float64) (float64, bool) {
	if rule == nil {
		return basePrice, false
	}
	for i := range rule.Tiers {
		tier := &rule.Tiers[i]
		if tier.VideoChannelID != videoChannelID {
			continue
		}
		tierRes := normalizeResolutionForLookup(rule.Platform, rule.ModelCode, tier.Resolution)
		if tierRes != resolution {
			continue
		}
		return evaluateDiscountMode(tier.DiscountMode, tier.DiscountValue, basePrice)
	}
	if rule.DefaultDiscountRatio != nil {
		return evaluateDiscountMode(PromotionDiscountModeRatio, *rule.DefaultDiscountRatio, basePrice)
	}
	return basePrice, false
}

func evaluateDiscountMode(mode string, value, basePrice float64) (float64, bool) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return basePrice, false
	}
	switch mode {
	case PromotionDiscountModeRatio:
		if value > 1 {
			return basePrice, false
		}
		return quantizeRatioProduct(basePrice, value), true
	case PromotionDiscountModeFixedPrice:
		return QuantizeUsageBillingAmount(value), true
	default:
		return basePrice, false
	}
}

// ApplyInputImageUnitPrice evaluates the lowest active excess reference image unit price
// for models supporting input_image_unit_price (Seedream, MiniMax H3).
func (s *ModelPromotionService) ApplyInputImageUnitPrice(
	ctx context.Context,
	userID int64,
	at time.Time,
	platform string,
	modelCode string,
	basePrice *float64,
) (*float64, bool) {
	if basePrice == nil {
		return nil, false
	}
	base := *basePrice
	if s == nil || userID <= 0 || base <= 0 || math.IsNaN(base) || math.IsInf(base, 0) {
		cp := base
		return &cp, false
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	promos := s.loadPromotionsForUser(ctx, userID, at)
	if len(promos) == 0 {
		cp := base
		return &cp, false
	}
	best := base
	applied := false
	for _, promo := range promos {
		if !promo.IsActiveAt(at) {
			continue
		}
		rule := matchPromotionModelRule(promo, platform, modelCode)
		if rule == nil {
			continue
		}
		var candidate float64
		var ok bool
		if rule.InputImageDiscountMode != nil && rule.InputImageDiscountValue != nil {
			candidate, ok = evaluateDiscountMode(*rule.InputImageDiscountMode, *rule.InputImageDiscountValue, base)
		} else if rule.DefaultDiscountRatio != nil {
			candidate, ok = evaluateDiscountMode(PromotionDiscountModeRatio, *rule.DefaultDiscountRatio, base)
		}
		if ok && candidate < best {
			best = candidate
			applied = true
		}
	}
	cp := best
	return &cp, applied
}

// NextBoundaryAt returns the earliest starts_at or ends_at strictly after at among userID's enabled promotions.
func (s *ModelPromotionService) NextBoundaryAt(ctx context.Context, userID int64, at time.Time) *time.Time {
	if s == nil || userID <= 0 {
		return nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	promos := s.loadPromotionsForUser(ctx, userID, at)
	var earliest *time.Time
	consider := func(t time.Time) {
		if !t.After(at) {
			return
		}
		utc := t.UTC()
		if earliest == nil || utc.Before(*earliest) {
			earliest = &utc
		}
	}
	for _, promo := range promos {
		if !promo.Enabled {
			continue
		}
		consider(promo.StartsAt)
		consider(promo.EndsAt)
	}
	return earliest
}

// List returns paginated promotion campaigns together with lifecycle counts.
func (s *ModelPromotionService) List(ctx context.Context, filter ModelPromotionFilter) (*ModelPromotionListResult, error) {
	if s == nil || s.repo == nil {
		return nil, infraerrors.ServiceUnavailable("MODEL_PROMOTION_UNAVAILABLE", "Model promotion service is unavailable")
	}
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}
	if filter.PageSize > 100 {
		filter.PageSize = 100
	}
	filter.Search = strings.TrimSpace(filter.Search)
	filter.Status = strings.ToLower(strings.TrimSpace(filter.Status))
	filter.ModelCode = strings.TrimSpace(filter.ModelCode)
	if filter.Status != "" &&
		filter.Status != PromotionStatusActive &&
		filter.Status != PromotionStatusScheduled &&
		filter.Status != PromotionStatusExpired &&
		filter.Status != PromotionStatusDisabled {
		return nil, infraerrors.BadRequest("INVALID_PROMOTION_STATUS", "Invalid promotion status filter")
	}
	now := time.Now().UTC()
	items, total, stats, err := s.repo.List(ctx, filter, now)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Status = items[i].ComputeStatus(now)
	}
	return &ModelPromotionListResult{
		Items:    items,
		Total:    total,
		Page:     filter.Page,
		PageSize: filter.PageSize,
		Stats:    stats,
	}, nil
}

// GetByID fetches one promotion campaign by ID.
func (s *ModelPromotionService) GetByID(ctx context.Context, id int64) (*ModelPromotion, error) {
	if s == nil || s.repo == nil {
		return nil, infraerrors.ServiceUnavailable("MODEL_PROMOTION_UNAVAILABLE", "Model promotion service is unavailable")
	}
	if id <= 0 {
		return nil, infraerrors.BadRequest("INVALID_PROMOTION_ID", "Invalid promotion ID")
	}
	promo, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	promo.Status = promo.ComputeStatus(time.Now().UTC())
	return promo, nil
}

// Create validates and persists a new promotion campaign.
func (s *ModelPromotionService) Create(ctx context.Context, input *ModelPromotion) (*ModelPromotion, error) {
	if s == nil || s.repo == nil {
		return nil, infraerrors.ServiceUnavailable("MODEL_PROMOTION_UNAVAILABLE", "Model promotion service is unavailable")
	}
	normalized, err := s.ValidateAndNormalize(ctx, input)
	if err != nil {
		return nil, err
	}
	created, err := s.repo.Create(ctx, normalized)
	if err != nil {
		return nil, err
	}
	s.InvalidateCache()
	created.Status = created.ComputeStatus(time.Now().UTC())
	return created, nil
}

// Update validates and atomically replaces an existing promotion campaign.
func (s *ModelPromotionService) Update(ctx context.Context, id int64, input *ModelPromotion) (*ModelPromotion, error) {
	if s == nil || s.repo == nil {
		return nil, infraerrors.ServiceUnavailable("MODEL_PROMOTION_UNAVAILABLE", "Model promotion service is unavailable")
	}
	if id <= 0 {
		return nil, infraerrors.BadRequest("INVALID_PROMOTION_ID", "Invalid promotion ID")
	}
	normalized, err := s.ValidateAndNormalize(ctx, input)
	if err != nil {
		return nil, err
	}
	normalized.ID = id
	updated, err := s.repo.Update(ctx, normalized)
	if err != nil {
		return nil, err
	}
	s.InvalidateCache()
	updated.Status = updated.ComputeStatus(time.Now().UTC())
	return updated, nil
}

// SetEnabled toggles a promotion campaign's enabled flag.
func (s *ModelPromotionService) SetEnabled(ctx context.Context, id int64, enabled bool) (*ModelPromotion, error) {
	if s == nil || s.repo == nil {
		return nil, infraerrors.ServiceUnavailable("MODEL_PROMOTION_UNAVAILABLE", "Model promotion service is unavailable")
	}
	if id <= 0 {
		return nil, infraerrors.BadRequest("INVALID_PROMOTION_ID", "Invalid promotion ID")
	}
	updated, err := s.repo.SetEnabled(ctx, id, enabled)
	if err != nil {
		return nil, err
	}
	s.InvalidateCache()
	updated.Status = updated.ComputeStatus(time.Now().UTC())
	return updated, nil
}

// Delete removes a promotion campaign and all child assignments.
func (s *ModelPromotionService) Delete(ctx context.Context, id int64) error {
	if s == nil || s.repo == nil {
		return infraerrors.ServiceUnavailable("MODEL_PROMOTION_UNAVAILABLE", "Model promotion service is unavailable")
	}
	if id <= 0 {
		return infraerrors.BadRequest("INVALID_PROMOTION_ID", "Invalid promotion ID")
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.InvalidateCache()
	return nil
}

// ResolveUsers batch-resolves pasted email addresses, usernames, or numeric user IDs.
func (s *ModelPromotionService) ResolveUsers(ctx context.Context, rawIdentifiers []string) (*ModelPromotionResolveUsersResult, error) {
	if s == nil || s.repo == nil {
		return nil, infraerrors.ServiceUnavailable("MODEL_PROMOTION_UNAVAILABLE", "Model promotion service is unavailable")
	}
	seen := make(map[string]struct{}, len(rawIdentifiers))
	tokens := make([]string, 0, len(rawIdentifiers))
	for _, raw := range rawIdentifiers {
		token := strings.TrimSpace(raw)
		if token == "" {
			continue
		}
		key := strings.ToLower(token)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		tokens = append(tokens, token)
		if len(tokens) > modelPromotionMaxResolveItems {
			return nil, infraerrors.BadRequest("TOO_MANY_IDENTIFIERS", fmt.Sprintf("At most %d user identifiers can be resolved at once", modelPromotionMaxResolveItems))
		}
	}
	if len(tokens) == 0 {
		return &ModelPromotionResolveUsersResult{
			Matched:   []ModelPromotionUserSummary{},
			Unmatched: []string{},
		}, nil
	}
	found, err := s.repo.ResolveUsersByIdentifiers(ctx, tokens)
	if err != nil {
		return nil, err
	}
	matchedByID := make(map[int64]ModelPromotionUserSummary, len(found))
	byEmail := make(map[string]struct{}, len(found))
	byUsername := make(map[string]struct{}, len(found))
	for _, u := range found {
		matchedByID[u.ID] = u
		if e := strings.ToLower(strings.TrimSpace(u.Email)); e != "" {
			byEmail[e] = struct{}{}
		}
		if name := strings.ToLower(strings.TrimSpace(u.Username)); name != "" {
			byUsername[name] = struct{}{}
		}
	}
	matched := make([]ModelPromotionUserSummary, 0, len(matchedByID))
	for _, u := range matchedByID {
		matched = append(matched, u)
	}
	sort.Slice(matched, func(i, j int) bool { return matched[i].ID < matched[j].ID })

	unmatched := make([]string, 0)
	for _, token := range tokens {
		lower := strings.ToLower(token)
		if _, ok := byEmail[lower]; ok {
			continue
		}
		if _, ok := byUsername[lower]; ok {
			continue
		}
		if id, parseErr := strconv.ParseInt(token, 10, 64); parseErr == nil && id > 0 {
			if _, ok := matchedByID[id]; ok {
				continue
			}
		}
		unmatched = append(unmatched, token)
	}
	return &ModelPromotionResolveUsersResult{
		Matched:   matched,
		Unmatched: unmatched,
	}, nil
}

// GetPromotionCatalog returns all configured Yingzo Agent models alongside their
// global public baseline prices (without any user-specific promotion applied).
func (s *ModelPromotionService) GetPromotionCatalog(ctx context.Context) (*ModelPromotionCatalog, error) {
	if s == nil || s.catalog == nil || s.catalog.groupRepo == nil {
		return nil, infraerrors.ServiceUnavailable("AGENT_CATALOG_UNAVAILABLE", "Yingzo Agent catalog is unavailable")
	}
	agentGroup, err := s.findSystemYingzoAgentGroup(ctx)
	if err != nil {
		return nil, err
	}
	if agentGroup == nil {
		return nil, infraerrors.NotFound("AGENT_GROUP_NOT_FOUND", "Yingzo Agent system group not found")
	}
	config, err := s.catalog.GetConfig(ctx, agentGroup.ID)
	if err != nil {
		return nil, err
	}
	channels, err := s.catalog.ListVideoChannels(ctx)
	if err != nil {
		return nil, err
	}
	publicByKey := make(map[string][]YingzoModelPrice)
	asOf := time.Now().UTC()
	if s.plaza != nil {
		if plazaData, plazaErr := s.plaza.ListYingzoModels(ctx, s.catalog, agentGroup.ID); plazaErr == nil && plazaData != nil {
			asOf = plazaData.AsOf
			for _, m := range plazaData.Models {
				publicByKey[agentModelKey(normalizeAgentPlatform(m.Platform), m.ModelCode)] = m.Prices
			}
		}
	}
	items := make([]ModelPromotionCatalogItem, 0, len(config.Models))
	for _, m := range config.Models {
		pub := publicByKey[agentModelKey(normalizeAgentPlatform(m.Platform), m.ModelCode)]
		if pub == nil {
			pub = []YingzoModelPrice{}
		}
		items = append(items, ModelPromotionCatalogItem{
			AgentGroupModel: m,
			PublicPrices:    pub,
		})
	}
	return &ModelPromotionCatalog{
		GroupID:       agentGroup.ID,
		GroupName:     agentGroup.Name,
		Currency:      "CNY",
		AsOf:          asOf,
		VideoChannels: channels,
		Models:        items,
	}, nil
}

func (s *ModelPromotionService) findSystemYingzoAgentGroup(ctx context.Context) (*Group, error) {
	active, err := s.catalog.groupRepo.ListActive(ctx)
	if err == nil {
		for i := range active {
			if active[i].IsAgent() && active[i].SystemCode == "yingzo" {
				g := active[i]
				return &g, nil
			}
		}
	}
	all, _, listErr := s.catalog.groupRepo.List(ctx, pagination.PaginationParams{Page: 1, PageSize: 500})
	if listErr != nil {
		if err != nil {
			return nil, err
		}
		return nil, listErr
	}
	for i := range all {
		if all[i].IsAgent() && all[i].SystemCode == "yingzo" {
			g := all[i]
			return &g, nil
		}
	}
	return nil, nil
}

// ValidateAndNormalize validates all constraints on a promotion payload and returns a normalized copy.
func (s *ModelPromotionService) ValidateAndNormalize(ctx context.Context, input *ModelPromotion) (*ModelPromotion, error) {
	if input == nil {
		return nil, infraerrors.BadRequest("INVALID_PROMOTION", "Promotion payload is required")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > modelPromotionMaxNameRunes {
		return nil, infraerrors.BadRequest("INVALID_PROMOTION_NAME", fmt.Sprintf("Promotion name must be 1 to %d characters", modelPromotionMaxNameRunes))
	}
	notes := strings.TrimSpace(input.Notes)
	if utf8.RuneCountInString(notes) > modelPromotionMaxNotesRunes {
		return nil, infraerrors.BadRequest("INVALID_PROMOTION_NOTES", fmt.Sprintf("Promotion notes must be at most %d characters", modelPromotionMaxNotesRunes))
	}
	if input.StartsAt.IsZero() || input.EndsAt.IsZero() {
		return nil, infraerrors.BadRequest("INVALID_PROMOTION_WINDOW", "Start time and end time are required")
	}
	startsAt := input.StartsAt.UTC()
	endsAt := input.EndsAt.UTC()
	if !endsAt.After(startsAt) {
		return nil, infraerrors.BadRequest("INVALID_PROMOTION_WINDOW", "End time must be after start time")
	}

	userSet := make(map[int64]struct{}, len(input.UserIDs))
	userIDs := make([]int64, 0, len(input.UserIDs))
	for _, uid := range input.UserIDs {
		if uid <= 0 {
			return nil, infraerrors.BadRequest("INVALID_PROMOTION_USER", "User IDs must be positive integers")
		}
		if _, exists := userSet[uid]; exists {
			continue
		}
		userSet[uid] = struct{}{}
		userIDs = append(userIDs, uid)
	}
	if len(userIDs) == 0 {
		return nil, infraerrors.BadRequest("INVALID_PROMOTION_USERS", "At least one target user is required")
	}
	sort.Slice(userIDs, func(i, j int) bool { return userIDs[i] < userIDs[j] })

	if s != nil && s.repo != nil {
		existing, err := s.repo.ListExistingUserIDs(ctx, userIDs)
		if err != nil {
			return nil, err
		}
		missing := make([]string, 0)
		for _, uid := range userIDs {
			if !existing[uid] {
				missing = append(missing, strconv.FormatInt(uid, 10))
			}
		}
		if len(missing) > 0 {
			return nil, infraerrors.BadRequest("UNKNOWN_PROMOTION_USER", "Unknown or deleted user IDs: "+strings.Join(missing, ", "))
		}
	}

	if len(input.Models) == 0 {
		return nil, infraerrors.BadRequest("INVALID_PROMOTION_MODELS", "At least one model discount rule is required")
	}

	var knownChannels map[string]bool
	loadKnownChannels := func() (map[string]bool, error) {
		if knownChannels != nil {
			return knownChannels, nil
		}
		knownChannels = map[string]bool{"": true}
		if s != nil && s.catalog != nil {
			channels, err := s.catalog.ListVideoChannels(ctx)
			if err != nil {
				return nil, err
			}
			for _, ch := range channels {
				knownChannels[ch.ID] = true
			}
		}
		return knownChannels, nil
	}

	seenModels := make(map[string]struct{}, len(input.Models))
	models := make([]ModelPromotionModelRule, 0, len(input.Models))
	for _, m := range input.Models {
		platform := normalizeAgentPlatform(m.Platform)
		modelCode := strings.TrimSpace(m.ModelCode)
		mediaType := strings.ToLower(strings.TrimSpace(m.MediaType))
		if platform == "" || modelCode == "" || len(modelCode) > 160 {
			return nil, infraerrors.BadRequest("INVALID_PROMOTION_MODEL", "Each model rule requires a valid platform and model_code")
		}
		if !isValidAgentMediaType(mediaType) {
			return nil, infraerrors.BadRequest("INVALID_PROMOTION_MODEL", fmt.Sprintf("Invalid media_type %q for model %s", m.MediaType, modelCode))
		}
		mKey := agentModelKey(platform, modelCode)
		if _, dup := seenModels[mKey]; dup {
			return nil, infraerrors.BadRequest("DUPLICATE_PROMOTION_MODEL", fmt.Sprintf("Duplicate model rule for %s/%s", platform, modelCode))
		}
		seenModels[mKey] = struct{}{}

		normalizedModel := ModelPromotionModelRule{
			Platform:  platform,
			ModelCode: modelCode,
			MediaType: mediaType,
			Tiers:     []ModelPromotionTierRule{},
		}

		if m.DefaultDiscountRatio != nil {
			r := *m.DefaultDiscountRatio
			if math.IsNaN(r) || math.IsInf(r, 0) || r < 0 || r > 1 {
				return nil, infraerrors.BadRequest("INVALID_DISCOUNT_RATIO", fmt.Sprintf("Model %s default_discount_ratio must be between 0 and 1", modelCode))
			}
			rq, _ := decimal.NewFromFloat(r).Round(6).Float64()
			normalizedModel.DefaultDiscountRatio = &rq
		}

		if UsesAgentTokenPricing(mediaType, modelCode) {
			if normalizedModel.DefaultDiscountRatio == nil {
				return nil, infraerrors.BadRequest("INVALID_DISCOUNT_RATIO", fmt.Sprintf("Token model %s requires default_discount_ratio between 0 and 1", modelCode))
			}
			if len(m.Tiers) > 0 {
				return nil, infraerrors.BadRequest("INVALID_PROMOTION_TIER", fmt.Sprintf("Token model %s does not support tier discount overrides", modelCode))
			}
			if m.InputImageDiscountMode != nil || m.InputImageDiscountValue != nil {
				return nil, infraerrors.BadRequest("INVALID_INPUT_IMAGE_DISCOUNT", fmt.Sprintf("Token model %s does not support input image discounts", modelCode))
			}
			models = append(models, normalizedModel)
			continue
		}

		supportsInputImage := (mediaType == AgentMediaTypeVideo && isMinimaxH3Model(modelCode)) ||
			(mediaType == AgentMediaTypeImage && IsSeedreamModel(modelCode))
		if m.InputImageDiscountMode != nil || m.InputImageDiscountValue != nil {
			if !supportsInputImage {
				return nil, infraerrors.BadRequest("INVALID_INPUT_IMAGE_DISCOUNT", fmt.Sprintf("Model %s does not support reference image overage discounts", modelCode))
			}
			if m.InputImageDiscountMode == nil || m.InputImageDiscountValue == nil {
				return nil, infraerrors.BadRequest("INVALID_INPUT_IMAGE_DISCOUNT", fmt.Sprintf("Model %s input_image_discount_mode and input_image_discount_value must both be set", modelCode))
			}
			mode, val, err := validateDiscountPair(*m.InputImageDiscountMode, *m.InputImageDiscountValue)
			if err != nil {
				return nil, infraerrors.BadRequest("INVALID_INPUT_IMAGE_DISCOUNT", fmt.Sprintf("Model %s reference image discount: %v", modelCode, err))
			}
			normalizedModel.InputImageDiscountMode = &mode
			normalizedModel.InputImageDiscountValue = &val
		}

		seenTiers := make(map[string]struct{}, len(m.Tiers))
		for _, tier := range m.Tiers {
			channelID := strings.TrimSpace(tier.VideoChannelID)
			isSeedanceVideo := mediaType == AgentMediaTypeVideo && IsSeedanceModel(modelCode)
			if isSeedanceVideo {
				if !validVideoChannelID(channelID) {
					return nil, infraerrors.BadRequest("INVALID_VIDEO_CHANNEL", fmt.Sprintf("Invalid video channel ID %q for %s", channelID, modelCode))
				}
				channels, chErr := loadKnownChannels()
				if chErr != nil {
					return nil, chErr
				}
				if !channels[channelID] {
					return nil, infraerrors.BadRequest("INVALID_VIDEO_CHANNEL", fmt.Sprintf("Unknown video channel ID %q for %s", channelID, modelCode))
				}
			} else if channelID != "" {
				return nil, infraerrors.BadRequest("INVALID_VIDEO_CHANNEL", fmt.Sprintf("Model %s does not support custom video channels", modelCode))
			}

			res, resErr := normalizePromotionTierResolution(mediaType, modelCode, tier.Resolution)
			if resErr != nil {
				return nil, infraerrors.BadRequest("INVALID_PROMOTION_TIER", fmt.Sprintf("Model %s tier %q: %v", modelCode, tier.Resolution, resErr))
			}
			tKey := channelID + "\x00" + res
			if _, dup := seenTiers[tKey]; dup {
				return nil, infraerrors.BadRequest("DUPLICATE_PROMOTION_TIER", fmt.Sprintf("Duplicate tier rule (%s, %s) for model %s", channelID, res, modelCode))
			}
			seenTiers[tKey] = struct{}{}

			mode, val, pairErr := validateDiscountPair(tier.DiscountMode, tier.DiscountValue)
			if pairErr != nil {
				return nil, infraerrors.BadRequest("INVALID_PROMOTION_TIER", fmt.Sprintf("Model %s tier %s: %v", modelCode, res, pairErr))
			}
			normalizedModel.Tiers = append(normalizedModel.Tiers, ModelPromotionTierRule{
				VideoChannelID: channelID,
				Resolution:     res,
				DiscountMode:   mode,
				DiscountValue:  val,
			})
		}

		if normalizedModel.DefaultDiscountRatio == nil && len(normalizedModel.Tiers) == 0 && normalizedModel.InputImageDiscountMode == nil {
			return nil, infraerrors.BadRequest("EMPTY_PROMOTION_MODEL", fmt.Sprintf("Model %s must specify a default discount ratio or at least one tier discount", modelCode))
		}
		sort.Slice(normalizedModel.Tiers, func(i, j int) bool {
			if normalizedModel.Tiers[i].VideoChannelID != normalizedModel.Tiers[j].VideoChannelID {
				return normalizedModel.Tiers[i].VideoChannelID < normalizedModel.Tiers[j].VideoChannelID
			}
			return normalizedModel.Tiers[i].Resolution < normalizedModel.Tiers[j].Resolution
		})
		models = append(models, normalizedModel)
	}

	sort.Slice(models, func(i, j int) bool {
		if models[i].Platform != models[j].Platform {
			return models[i].Platform < models[j].Platform
		}
		return models[i].ModelCode < models[j].ModelCode
	})

	return &ModelPromotion{
		ID:        input.ID,
		Name:      name,
		Notes:     notes,
		Enabled:   input.Enabled,
		StartsAt:  startsAt,
		EndsAt:    endsAt,
		CreatedBy: input.CreatedBy,
		UserIDs:   userIDs,
		Models:    models,
	}, nil
}

func normalizePromotionTierResolution(mediaType, modelCode, resolution string) (string, error) {
	resolution = strings.TrimSpace(resolution)
	if mediaType == AgentMediaTypeImage {
		if IsSeedreamModel(modelCode) {
			return normalizeSeedreamPriceTier(resolution)
		}
		if modelCode == MidjourneyModel {
			if !IsMidjourneyPriceTier(resolution) {
				return "", errors.New("unsupported Midjourney operation tier")
			}
			return resolution, nil
		}
		return normalizeAgentPriceResolution(AgentMediaTypeImage, resolution)
	}
	if mediaType == AgentMediaTypeAudio {
		if modelCode == SunoModel && !IsSunoPriceTier(resolution) {
			return "", errors.New("unsupported Suno operation or version price tier")
		}
		return normalizeAgentPriceResolution(AgentMediaTypeAudio, resolution)
	}
	return normalizeAgentPriceResolution(AgentMediaTypeVideo, resolution)
}

func validateDiscountPair(mode string, value float64) (string, float64, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "", 0, errors.New("discount value must be a finite number")
	}
	switch mode {
	case PromotionDiscountModeRatio:
		if value < 0 || value > 1 {
			return "", 0, errors.New("discount ratio must be between 0 and 1")
		}
		rounded, _ := decimal.NewFromFloat(value).Round(6).Float64()
		return mode, rounded, nil
	case PromotionDiscountModeFixedPrice:
		if value < 0 {
			return "", 0, errors.New("fixed unit price must be non-negative")
		}
		return mode, QuantizeUsageBillingAmount(value), nil
	default:
		return "", 0, fmt.Errorf("discount mode must be %q or %q", PromotionDiscountModeRatio, PromotionDiscountModeFixedPrice)
	}
}
