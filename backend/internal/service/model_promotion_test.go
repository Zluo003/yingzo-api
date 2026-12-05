//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

type stubModelPromotionRepo struct {
	items         map[int64]ModelPromotion
	nextID        int64
	existingUsers map[int64]ModelPromotionUserSummary
	listErr       error
}

func newStubModelPromotionRepo(users ...ModelPromotionUserSummary) *stubModelPromotionRepo {
	uMap := make(map[int64]ModelPromotionUserSummary, len(users))
	for _, u := range users {
		uMap[u.ID] = u
	}
	return &stubModelPromotionRepo{
		items:         make(map[int64]ModelPromotion),
		nextID:        1,
		existingUsers: uMap,
	}
}

func (r *stubModelPromotionRepo) List(_ context.Context, _ ModelPromotionFilter, now time.Time) ([]ModelPromotion, int64, ModelPromotionStats, error) {
	if r.listErr != nil {
		return nil, 0, ModelPromotionStats{}, r.listErr
	}
	var out []ModelPromotion
	var stats ModelPromotionStats
	for _, p := range r.items {
		stats.Total++
		switch p.ComputeStatus(now) {
		case PromotionStatusActive:
			stats.Active++
		case PromotionStatusScheduled:
			stats.Scheduled++
		case PromotionStatusExpired:
			stats.Expired++
		case PromotionStatusDisabled:
			stats.Disabled++
		}
		out = append(out, p)
	}
	return out, int64(len(out)), stats, nil
}

func (r *stubModelPromotionRepo) GetByID(_ context.Context, id int64) (*ModelPromotion, error) {
	p, ok := r.items[id]
	if !ok {
		return nil, ErrModelPromotionNotFound
	}
	cp := p
	return &cp, nil
}

func (r *stubModelPromotionRepo) Create(_ context.Context, input *ModelPromotion) (*ModelPromotion, error) {
	id := r.nextID
	r.nextID++
	cp := *input
	cp.ID = id
	cp.CreatedAt = time.Now().UTC()
	cp.UpdatedAt = cp.CreatedAt
	cp.Users = make([]ModelPromotionUserSummary, 0, len(cp.UserIDs))
	for _, uid := range cp.UserIDs {
		if u, ok := r.existingUsers[uid]; ok {
			cp.Users = append(cp.Users, u)
		}
	}
	r.items[id] = cp
	return &cp, nil
}

func (r *stubModelPromotionRepo) Update(_ context.Context, input *ModelPromotion) (*ModelPromotion, error) {
	if _, ok := r.items[input.ID]; !ok {
		return nil, ErrModelPromotionNotFound
	}
	cp := *input
	cp.UpdatedAt = time.Now().UTC()
	r.items[input.ID] = cp
	return &cp, nil
}

func (r *stubModelPromotionRepo) SetEnabled(_ context.Context, id int64, enabled bool) (*ModelPromotion, error) {
	p, ok := r.items[id]
	if !ok {
		return nil, ErrModelPromotionNotFound
	}
	p.Enabled = enabled
	p.UpdatedAt = time.Now().UTC()
	r.items[id] = p
	return &p, nil
}

func (r *stubModelPromotionRepo) Delete(_ context.Context, id int64) error {
	if _, ok := r.items[id]; !ok {
		return ErrModelPromotionNotFound
	}
	delete(r.items, id)
	return nil
}

func (r *stubModelPromotionRepo) ListEnabledNonExpired(_ context.Context, since time.Time) ([]ModelPromotion, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	out := make([]ModelPromotion, 0)
	for _, p := range r.items {
		if p.Enabled && p.EndsAt.After(since) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (r *stubModelPromotionRepo) ResolveUsersByIdentifiers(_ context.Context, _ []string) ([]ModelPromotionUserSummary, error) {
	out := make([]ModelPromotionUserSummary, 0, len(r.existingUsers))
	for _, u := range r.existingUsers {
		out = append(out, u)
	}
	return out, nil
}

func (r *stubModelPromotionRepo) ListExistingUserIDs(_ context.Context, userIDs []int64) (map[int64]bool, error) {
	out := make(map[int64]bool, len(userIDs))
	for _, id := range userIDs {
		if _, ok := r.existingUsers[id]; ok {
			out[id] = true
		}
	}
	return out, nil
}

type promoTestAgentModelRepo struct {
	models   []AgentGroupModel
	channels []VideoChannel
}

func (r *promoTestAgentModelRepo) SyncDiscovered(context.Context, int64, []AgentModelDiscovery, time.Time) error {
	return nil
}
func (r *promoTestAgentModelRepo) ListModels(context.Context, int64, bool) ([]AgentGroupModel, error) {
	out := make([]AgentGroupModel, len(r.models))
	copy(out, r.models)
	return out, nil
}
func (r *promoTestAgentModelRepo) GetModelByID(_ context.Context, _, id int64) (*AgentGroupModel, error) {
	for i := range r.models {
		if r.models[i].ID == id {
			cp := r.models[i]
			return &cp, nil
		}
	}
	return nil, ErrAgentModelNotConfigured
}
func (r *promoTestAgentModelRepo) GetEnabledModel(_ context.Context, _ int64, platform, modelCode string) (*AgentGroupModel, error) {
	for i := range r.models {
		if normalizeAgentPlatform(r.models[i].Platform) == normalizeAgentPlatform(platform) && r.models[i].ModelCode == modelCode && r.models[i].Enabled && r.models[i].Available && !r.models[i].Excluded {
			cp := r.models[i]
			return &cp, nil
		}
	}
	return nil, ErrAgentModelNotConfigured
}
func (r *promoTestAgentModelRepo) UpdateModelConfig(context.Context, int64, int64, string, bool, *float64, *int, *float64, []AgentModelPrice) error {
	return nil
}
func (r *promoTestAgentModelRepo) DeleteModel(context.Context, int64, int64) error { return nil }
func (r *promoTestAgentModelRepo) ListVideoChannels(context.Context) ([]VideoChannel, error) {
	return r.channels, nil
}
func (r *promoTestAgentModelRepo) SaveVideoChannel(context.Context, VideoChannel) error { return nil }

type promoTestGroupRepo struct {
	GroupRepository
	group Group
}

func (r *promoTestGroupRepo) GetByIDLite(context.Context, int64) (*Group, error) {
	cp := r.group
	return &cp, nil
}
func (r *promoTestGroupRepo) ListActive(context.Context) ([]Group, error) {
	return []Group{r.group}, nil
}
func (r *promoTestGroupRepo) List(context.Context, pagination.PaginationParams) ([]Group, *pagination.PaginationResult, error) {
	return []Group{r.group}, &pagination.PaginationResult{Total: 1}, nil
}

type promoTestAccountRepo struct {
	AccountRepository
	accounts []Account
}

func (r *promoTestAccountRepo) ListModelAvailabilityCandidates(context.Context, *int64, []string, bool) ([]Account, error) {
	return r.accounts, nil
}

func TestModelPromotionService_MathOverlapWindowAndCapping(t *testing.T) {
	ctx := context.Background()
	channelOfficial := "11111111-1111-4111-8111-111111111111"
	now := time.Now().UTC().Truncate(time.Second)
	start := now.Add(-time.Hour)
	end := now.Add(2 * time.Hour)

	repo := newStubModelPromotionRepo(
		ModelPromotionUserSummary{ID: 10, Email: "vip@example.com", Username: "vip", Status: "active"},
		ModelPromotionUserSummary{ID: 20, Email: "normal@example.com", Username: "normal", Status: "active"},
	)
	modelRepo := &promoTestAgentModelRepo{
		channels: []VideoChannel{
			{ID: "", Name: "默认通道", Enabled: true},
			{ID: channelOfficial, Name: "官转", Enabled: true},
		},
	}
	catalog := NewAgentModelCatalogService(nil, nil, modelRepo)
	svc := NewModelPromotionService(repo, catalog, nil)

	// Campaign 1: text 0.8, seedance-2.5 default 720p ratio 0.8, official 1080p fixed 0.9, seedream uniform 0.7
	_, err := svc.Create(ctx, &ModelPromotion{
		Name:     "VIP Promo A",
		Enabled:  true,
		StartsAt: start,
		EndsAt:   end,
		UserIDs:  []int64{10},
		Models: []ModelPromotionModelRule{
			{
				Platform:             PlatformDeepseek,
				ModelCode:            "deepseek-v4-pro",
				MediaType:            AgentMediaTypeText,
				DefaultDiscountRatio: floatPtr(0.8),
			},
			{
				Platform:  PlatformVideo,
				ModelCode: "seedance-2.5",
				MediaType: AgentMediaTypeVideo,
				Tiers: []ModelPromotionTierRule{
					{VideoChannelID: "", Resolution: "720p", DiscountMode: PromotionDiscountModeRatio, DiscountValue: 0.8},
					{VideoChannelID: channelOfficial, Resolution: "1080p", DiscountMode: PromotionDiscountModeFixedPrice, DiscountValue: 0.9},
					{VideoChannelID: channelOfficial, Resolution: "480p", DiscountMode: PromotionDiscountModeFixedPrice, DiscountValue: 5.0}, // intentionally above public price
				},
			},
			{
				Platform:             PlatformOpenAI,
				ModelCode:            Seedream55Model,
				MediaType:            AgentMediaTypeImage,
				DefaultDiscountRatio: floatPtr(0.7),
				Tiers: []ModelPromotionTierRule{
					{VideoChannelID: "", Resolution: "1.5K", DiscountMode: PromotionDiscountModeFixedPrice, DiscountValue: 0.12},
				},
			},
		},
	})
	require.NoError(t, err)

	// Campaign 2 overlapping on user 10: deeper text ratio 0.5, worse official 1080p fixed 1.1, custom Seedream ref image fixed 0.01
	_, err = svc.Create(ctx, &ModelPromotion{
		Name:     "Flash Promo B",
		Enabled:  true,
		StartsAt: start,
		EndsAt:   now.Add(30 * time.Minute),
		UserIDs:  []int64{10},
		Models: []ModelPromotionModelRule{
			{
				Platform:             PlatformDeepseek,
				ModelCode:            "deepseek-v4-pro",
				MediaType:            AgentMediaTypeText,
				DefaultDiscountRatio: floatPtr(0.5),
			},
			{
				Platform:  PlatformVideo,
				ModelCode: "seedance-2.5",
				MediaType: AgentMediaTypeVideo,
				Tiers: []ModelPromotionTierRule{
					{VideoChannelID: channelOfficial, Resolution: "1080p", DiscountMode: PromotionDiscountModeFixedPrice, DiscountValue: 1.1},
				},
			},
			{
				Platform:                PlatformOpenAI,
				ModelCode:               Seedream55Model,
				MediaType:               AgentMediaTypeImage,
				InputImageDiscountMode:  strPtr(PromotionDiscountModeFixedPrice),
				InputImageDiscountValue: floatPtr(0.01),
			},
		},
	})
	require.NoError(t, err)

	// Campaign 3 disabled: must NEVER apply even with 0 (free)
	_, err = svc.Create(ctx, &ModelPromotion{
		Name:     "Disabled Free Promo",
		Enabled:  false,
		StartsAt: start,
		EndsAt:   end,
		UserIDs:  []int64{10},
		Models: []ModelPromotionModelRule{
			{
				Platform:             PlatformDeepseek,
				ModelCode:            "deepseek-v4-pro",
				MediaType:            AgentMediaTypeText,
				DefaultDiscountRatio: floatPtr(0),
			},
		},
	})
	require.NoError(t, err)

	// Non-stacking text: min(0.8, 0.5) = 0.5, NOT 0.4
	rate, applied := svc.ApplyTextRate(ctx, 10, now, PlatformDeepseek, "deepseek-v4-pro", 1.2)
	require.True(t, applied)
	require.Equal(t, 0.6, rate)

	// Non-target user gets public price
	rateOther, appliedOther := svc.ApplyTextRate(ctx, 20, now, PlatformDeepseek, "deepseek-v4-pro", 1.2)
	require.False(t, appliedOther)
	require.Equal(t, 1.2, rateOther)

	// Exact decimal quantization: 0.3 * 0.8 == 0.24 (no IEEE-754 drift)
	pDefault720, ok := svc.ApplyMediaUnitPrice(ctx, 10, now, PlatformVideo, "seedance-2.5", "", "720p", 0.3)
	require.True(t, ok)
	require.Equal(t, 0.24, pDefault720)

	// Unchecked resolution stays at public price
	pDefault1080, ok := svc.ApplyMediaUnitPrice(ctx, 10, now, PlatformVideo, "seedance-2.5", "", "1080p", 1.2)
	require.False(t, ok)
	require.Equal(t, 1.2, pDefault1080)

	// Overlapping fixed prices: min(0.9, 1.1) = 0.9
	pOfficial1080, ok := svc.ApplyMediaUnitPrice(ctx, 10, now, PlatformVideo, "seedance-2.5", channelOfficial, "1080p", 1.5)
	require.True(t, ok)
	require.Equal(t, 0.9, pOfficial1080)

	// Fixed price ABOVE public price (5.0 > 0.4) is capped at public price 0.4 (never raises price)
	pOfficial480, ok := svc.ApplyMediaUnitPrice(ctx, 10, now, PlatformVideo, "seedance-2.5", channelOfficial, "480p", 0.4)
	require.False(t, ok)
	require.Equal(t, 0.4, pOfficial480)

	// Seedream: 1.5K stored as 1K -> explicit fixed 0.12 overrides default 0.7 (0.2*0.7=0.14)
	pSeedream1K, ok := svc.ApplyMediaUnitPrice(ctx, 10, now, PlatformOpenAI, Seedream55Model, "", "1K", 0.2)
	require.True(t, ok)
	require.Equal(t, 0.12, pSeedream1K)

	// Seedream 2K falls back to default_discount_ratio 0.7
	pSeedream2K, ok := svc.ApplyMediaUnitPrice(ctx, 10, now, PlatformOpenAI, Seedream55Model, "", "2K", 0.4)
	require.True(t, ok)
	require.Equal(t, 0.28, pSeedream2K)

	// Seedream reference image: Campaign A default 0.7 (0.05*0.7=0.035) vs Campaign B fixed 0.01 -> 0.01 wins
	refPrice, ok := svc.ApplyInputImageUnitPrice(ctx, 10, now, PlatformOpenAI, Seedream55Model, floatPtr(0.05))
	require.True(t, ok)
	require.NotNil(t, refPrice)
	require.Equal(t, 0.01, *refPrice)

	// Window half-open [starts_at, ends_at): active at start, expired exactly at end
	_, activeAtStart := svc.ApplyTextRate(ctx, 10, start, PlatformDeepseek, "deepseek-v4-pro", 1.0)
	require.True(t, activeAtStart)
	_, activeBeforeStart := svc.ApplyTextRate(ctx, 10, start.Add(-time.Second), PlatformDeepseek, "deepseek-v4-pro", 1.0)
	require.False(t, activeBeforeStart)
	_, activeAtEnd := svc.ApplyTextRate(ctx, 10, end, PlatformDeepseek, "deepseek-v4-pro", 1.0)
	require.False(t, activeAtEnd)

	// NextBoundaryAt picks earliest boundary after now (Campaign B ends in 30m)
	boundary := svc.NextBoundaryAt(ctx, 10, now)
	require.NotNil(t, boundary)
	require.Equal(t, now.Add(30*time.Minute), *boundary)

	// After Campaign B ends (now + 35m), Campaign A's 0.8 applies and next boundary is end (now + 2h)
	afterB := now.Add(35 * time.Minute)
	rateAfterB, appliedAfterB := svc.ApplyTextRate(ctx, 10, afterB, PlatformDeepseek, "deepseek-v4-pro", 1.0)
	require.True(t, appliedAfterB)
	require.Equal(t, 0.8, rateAfterB)
	boundaryAfterB := svc.NextBoundaryAt(ctx, 10, afterB)
	require.NotNil(t, boundaryAfterB)
	require.Equal(t, end, *boundaryAfterB)
}

func TestModelPromotionService_ValidationRejectsInvalidInputs(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	repo := newStubModelPromotionRepo(ModelPromotionUserSummary{ID: 1, Email: "a@example.com", Status: "active"})
	modelRepo := &promoTestAgentModelRepo{
		channels: []VideoChannel{{ID: "", Name: "默认通道", Enabled: true}},
	}
	catalog := NewAgentModelCatalogService(nil, nil, modelRepo)
	svc := NewModelPromotionService(repo, catalog, nil)

	cases := []struct {
		name  string
		input *ModelPromotion
	}{
		{
			name:  "empty name",
			input: &ModelPromotion{Name: "   ", StartsAt: now, EndsAt: now.Add(time.Hour), UserIDs: []int64{1}, Models: []ModelPromotionModelRule{{Platform: PlatformOpenAI, ModelCode: "gpt-5", MediaType: AgentMediaTypeText, DefaultDiscountRatio: floatPtr(0.8)}}},
		},
		{
			name:  "end before start",
			input: &ModelPromotion{Name: "bad window", StartsAt: now, EndsAt: now, UserIDs: []int64{1}, Models: []ModelPromotionModelRule{{Platform: PlatformOpenAI, ModelCode: "gpt-5", MediaType: AgentMediaTypeText, DefaultDiscountRatio: floatPtr(0.8)}}},
		},
		{
			name:  "unknown user id",
			input: &ModelPromotion{Name: "missing user", StartsAt: now, EndsAt: now.Add(time.Hour), UserIDs: []int64{999}, Models: []ModelPromotionModelRule{{Platform: PlatformOpenAI, ModelCode: "gpt-5", MediaType: AgentMediaTypeText, DefaultDiscountRatio: floatPtr(0.8)}}},
		},
		{
			name:  "text model with tiers",
			input: &ModelPromotion{Name: "text tier", StartsAt: now, EndsAt: now.Add(time.Hour), UserIDs: []int64{1}, Models: []ModelPromotionModelRule{{Platform: PlatformOpenAI, ModelCode: "gpt-5", MediaType: AgentMediaTypeText, DefaultDiscountRatio: floatPtr(0.8), Tiers: []ModelPromotionTierRule{{Resolution: "1K", DiscountMode: PromotionDiscountModeRatio, DiscountValue: 0.5}}}}},
		},
		{
			name:  "unknown video channel",
			input: &ModelPromotion{Name: "bad channel", StartsAt: now, EndsAt: now.Add(time.Hour), UserIDs: []int64{1}, Models: []ModelPromotionModelRule{{Platform: PlatformVideo, ModelCode: "seedance-2.5", MediaType: AgentMediaTypeVideo, Tiers: []ModelPromotionTierRule{{VideoChannelID: "22222222-2222-4222-8222-222222222222", Resolution: "720p", DiscountMode: PromotionDiscountModeRatio, DiscountValue: 0.8}}}}},
		},
		{
			name:  "ratio out of range",
			input: &ModelPromotion{Name: "ratio > 1", StartsAt: now, EndsAt: now.Add(time.Hour), UserIDs: []int64{1}, Models: []ModelPromotionModelRule{{Platform: PlatformOpenAI, ModelCode: "gpt-5", MediaType: AgentMediaTypeText, DefaultDiscountRatio: floatPtr(1.2)}}},
		},
		{
			name:  "empty media rule",
			input: &ModelPromotion{Name: "empty media", StartsAt: now, EndsAt: now.Add(time.Hour), UserIDs: []int64{1}, Models: []ModelPromotionModelRule{{Platform: PlatformVideo, ModelCode: "magi-2", MediaType: AgentMediaTypeVideo}}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Create(ctx, tc.input)
			require.Error(t, err)
		})
	}
}

func TestAgentCatalogAndPlaza_ApplyPromotionsWithoutMutatingBase(t *testing.T) {
	ctx := context.Background()
	groupID := int64(5)
	channelOfficial := "33333333-3333-4333-8333-333333333333"
	now := time.Now().UTC()

	modelRepo := &promoTestAgentModelRepo{
		channels: []VideoChannel{
			{ID: "", Name: "默认通道", Enabled: true},
			{ID: channelOfficial, Name: "官转", Enabled: true},
		},
		models: []AgentGroupModel{
			{
				ID: 1, GroupID: groupID, Platform: PlatformVideo, ModelCode: "seedance-2.5",
				MediaType: AgentMediaTypeVideo, Enabled: true, Available: true,
				Prices: []AgentModelPrice{
					{VideoChannelID: "", Resolution: "720p", BillingUnit: "second", UnitPrice: 0.5, Enabled: boolPtr(true)},
					{VideoChannelID: channelOfficial, Resolution: "1080p", BillingUnit: "second", UnitPrice: 1.5, Enabled: boolPtr(true)},
				},
			},
			{
				ID: 2, GroupID: groupID, Platform: PlatformOpenAI, ModelCode: "gpt-image-1",
				MediaType: AgentMediaTypeImage, Enabled: true, Available: true,
				Prices: []AgentModelPrice{
					{VideoChannelID: "", Resolution: "1K", BillingUnit: "image", UnitPrice: 0.2, Enabled: boolPtr(true)},
				},
			},
		},
	}
	accounts := &promoTestAccountRepo{
		accounts: []Account{
			{ID: 101, Platform: PlatformVideo, Status: StatusActive, Schedulable: true, Credentials: map[string]any{"model_mapping": map[string]any{"seedance-2.5": "seedance-2.5"}}},
			{ID: 102, Platform: PlatformVideo, Status: StatusActive, Schedulable: true, Credentials: map[string]any{"model_mapping": map[string]any{"seedance-2.5": "seedance-2.5"}}, Extra: map[string]any{VideoModelChannelsExtraKey: map[string]any{"seedance-2.5": channelOfficial}}},
			{ID: 103, Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true, Credentials: map[string]any{"model_mapping": map[string]any{"gpt-image-1": "gpt-image-1"}}},
		},
	}
	groups := &promoTestGroupRepo{group: Group{ID: groupID, Name: "Yingzo Agent", Kind: "agent", SystemCode: "yingzo", Status: StatusActive}}
	catalog := NewAgentModelCatalogService(accounts, groups, modelRepo)
	promoRepo := newStubModelPromotionRepo(ModelPromotionUserSummary{ID: 42, Email: "vip42@example.com", Status: "active"})
	plaza := &ModelPlazaService{}
	promoSvc := NewModelPromotionService(promoRepo, catalog, plaza)

	_, err := promoSvc.Create(ctx, &ModelPromotion{
		Name:     "VIP Channel Discount",
		Enabled:  true,
		StartsAt: now.Add(-time.Minute),
		EndsAt:   now.Add(time.Hour),
		UserIDs:  []int64{42},
		Models: []ModelPromotionModelRule{
			{
				Platform:  PlatformVideo,
				ModelCode: "seedance-2.5",
				MediaType: AgentMediaTypeVideo,
				Tiers: []ModelPromotionTierRule{
					{VideoChannelID: channelOfficial, Resolution: "1080p", DiscountMode: PromotionDiscountModeFixedPrice, DiscountValue: 0.99},
				},
			},
			{
				Platform:             PlatformOpenAI,
				ModelCode:            "gpt-image-1",
				MediaType:            AgentMediaTypeImage,
				DefaultDiscountRatio: floatPtr(0.5),
			},
		},
	})
	require.NoError(t, err)

	// Target user gets discounted Seedance official channel 1080p and discounted image price
	price, _, err := catalog.ResolveVideoChannelPriceForUser(ctx, groupID, 42, now, "seedance-2.5", "1080p", channelOfficial)
	require.NoError(t, err)
	require.Equal(t, 0.99, price.UnitPrice)

	// Default channel 720p stays unchanged
	defaultPrice, _, err := catalog.ResolveVideoChannelPriceForUser(ctx, groupID, 42, now, "seedance-2.5", "720p", "")
	require.NoError(t, err)
	require.Equal(t, 0.5, defaultPrice.UnitPrice)

	// Base repo slice was NOT mutated
	require.Equal(t, 1.5, modelRepo.models[0].Prices[1].UnitPrice)

	// Model Plaza shows original_unit_price for user 42 and omits promotion for user 99
	vipPlaza, err := plaza.ListYingzoModelsForUser(ctx, catalog, groupID, 42)
	require.NoError(t, err)
	imgModel := vipPlaza.Models[0]
	require.Equal(t, "gpt-image-1", imgModel.ModelCode)
	require.True(t, imgModel.PromotionApplied)
	require.NotNil(t, imgModel.Prices[0].UnitPrice)
	require.Equal(t, 0.1, *imgModel.Prices[0].UnitPrice)
	require.NotNil(t, imgModel.Prices[0].OriginalUnitPrice)
	require.Equal(t, 0.2, *imgModel.Prices[0].OriginalUnitPrice)

	publicPlaza, err := plaza.ListYingzoModelsForUser(ctx, catalog, groupID, 99)
	require.NoError(t, err)
	require.False(t, publicPlaza.Models[0].PromotionApplied)
	require.Nil(t, publicPlaza.Models[0].Prices[0].OriginalUnitPrice)
	require.Equal(t, 0.2, *publicPlaza.Models[0].Prices[0].UnitPrice)
}
