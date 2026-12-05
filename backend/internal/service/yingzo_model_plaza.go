package service

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"time"
)

// YingzoModelPrice contains final customer prices only: no account, channel or
// supplier-cost metadata. Token prices are CNY per million tokens.
type YingzoModelPrice struct {
	VideoChannelID       string   `json:"video_channel_id,omitempty"`
	VideoChannelName     string   `json:"video_channel_name,omitempty"`
	Unit                 string   `json:"unit"`
	Resolution           string   `json:"resolution,omitempty"`
	PromotionApplied     bool     `json:"promotion_applied,omitempty"`
	UnitPrice            *float64 `json:"unit_price,omitempty"`
	OriginalUnitPrice    *float64 `json:"original_unit_price,omitempty"`
	InputPrice           *float64 `json:"input_price,omitempty"`
	OriginalInputPrice   *float64 `json:"original_input_price,omitempty"`
	OutputPrice          *float64 `json:"output_price,omitempty"`
	OriginalOutputPrice  *float64 `json:"original_output_price,omitempty"`
	CacheRead            *float64 `json:"cache_read_price,omitempty"`
	OriginalCacheRead    *float64 `json:"original_cache_read_price,omitempty"`
	CacheWrite           *float64 `json:"cache_write_price,omitempty"`
	OriginalCacheWrite   *float64 `json:"original_cache_write_price,omitempty"`
	CacheWrite1h         *float64 `json:"cache_write_1h_price,omitempty"`
	OriginalCacheWrite1h *float64 `json:"original_cache_write_1h_price,omitempty"`
}

type YingzoPlazaModel struct {
	ModelCode        string             `json:"model_code"`
	Platform         string             `json:"platform"`
	MediaType        string             `json:"media_type"`
	PricingStatus    string             `json:"pricing_status"`
	PromotionApplied bool               `json:"promotion_applied,omitempty"`
	Prices           []YingzoModelPrice `json:"prices"`
}

type YingzoModelPlaza struct {
	Currency string             `json:"currency"`
	AsOf     time.Time          `json:"as_of"`
	Models   []YingzoPlazaModel `json:"models"`
}

// ListYingzoModels enumerates the configured Agent catalogue with global public prices
// (no user-specific promotional discount applied).
func (s *ModelPlazaService) ListYingzoModels(ctx context.Context, catalog *AgentModelCatalogService, groupID int64) (*YingzoModelPlaza, error) {
	return s.ListYingzoModelsForUser(ctx, catalog, groupID, 0)
}

// ListYingzoModelsForUser enumerates the configured Agent catalogue for userID, applying
// any active promotional discounts while preserving the global public price in original_*.
func (s *ModelPlazaService) ListYingzoModelsForUser(ctx context.Context, catalog *AgentModelCatalogService, groupID, userID int64) (*YingzoModelPlaza, error) {
	if catalog == nil || catalog.modelRepo == nil {
		return nil, ErrAgentModelCatalogUnavailable
	}
	if err := catalog.requireAgentGroup(ctx, groupID); err != nil {
		return nil, err
	}
	models, err := catalog.modelRepo.ListModels(ctx, groupID, false)
	if err != nil {
		return nil, err
	}
	accounts, err := catalog.listCatalogAccounts(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if err := catalog.attachVideoChannels(ctx, groupID, models); err != nil {
		return nil, err
	}
	byModel := make(map[string][]*Account)
	for i := range accounts {
		for key := range agentDiscoverySet(discoverAgentModels([]Account{accounts[i]})) {
			byModel[key] = append(byModel[key], &accounts[i])
		}
	}
	result := &YingzoModelPlaza{Currency: "CNY", AsOf: time.Now(), Models: []YingzoPlazaModel{}}
	for _, model := range models {
		if !model.Enabled || model.Excluded || !isValidAgentMediaType(model.MediaType) {
			continue
		}
		entry := YingzoPlazaModel{ModelCode: model.ModelCode, Platform: model.Platform, MediaType: model.MediaType, PricingStatus: "unavailable", Prices: []YingzoModelPrice{}}
		if UsesAgentTokenPricing(model.MediaType, model.ModelCode) {
			entry.Prices = s.yingzoTextPricesForUser(ctx, catalog, groupID, userID, model, byModel[agentModelKey(model.Platform, model.ModelCode)], result.AsOf)
		} else if IsSeedanceModel(model.ModelCode) && model.MediaType == AgentMediaTypeVideo {
			for _, ch := range PublicVideoChannels(model.VideoChannels) {
				for _, p := range ch.Prices {
					orig := p.UnitPrice
					value := orig
					mp := YingzoModelPrice{VideoChannelID: ch.ID, VideoChannelName: ch.Name, Unit: p.BillingUnit, Resolution: p.Resolution, UnitPrice: &value}
					if userID > 0 && catalog.promotions != nil {
						if eff, applied := catalog.promotions.ApplyMediaUnitPrice(ctx, userID, result.AsOf, PlatformVideo, model.ModelCode, ch.ID, p.Resolution, orig); applied && eff < orig {
							value = eff
							mp.UnitPrice = &value
							mp.OriginalUnitPrice = &orig
							mp.PromotionApplied = true
						}
					}
					entry.Prices = append(entry.Prices, mp)
				}
			}
		} else {
			unit := billingUnitForAgentModel(model.ModelCode, model.MediaType)
			for _, price := range model.Prices {
				if (price.Enabled != nil && !*price.Enabled) || price.BillingUnit != unit || !validYingzoPrice(price.UnitPrice) {
					continue
				}
				if model.ModelCode == SunoModel && !IsSunoPriceTier(price.Resolution) {
					continue
				}
				if model.ModelCode == MidjourneyModel && !IsMidjourneyPriceTier(price.Resolution) {
					continue
				}
				orig := price.UnitPrice
				value := orig
				mp := YingzoModelPrice{Unit: unit, Resolution: price.Resolution, UnitPrice: &value}
				if userID > 0 && catalog.promotions != nil {
					if eff, applied := catalog.promotions.ApplyMediaUnitPrice(ctx, userID, result.AsOf, model.Platform, model.ModelCode, "", price.Resolution, orig); applied && eff < orig {
						value = eff
						mp.UnitPrice = &value
						mp.OriginalUnitPrice = &orig
						mp.PromotionApplied = true
					}
				}
				entry.Prices = append(entry.Prices, mp)
			}
		}
		for _, p := range entry.Prices {
			if p.PromotionApplied {
				entry.PromotionApplied = true
				break
			}
		}
		if len(entry.Prices) > 0 {
			entry.PricingStatus = "available"
		}
		result.Models = append(result.Models, entry)
	}
	sort.Slice(result.Models, func(i, j int) bool {
		a, b := result.Models[i], result.Models[j]
		if a.ModelCode == b.ModelCode {
			return a.Platform < b.Platform
		}
		return a.ModelCode < b.ModelCode
	})
	return result, ctx.Err()
}

func validYingzoPrice(value float64) bool {
	return value >= 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func (s *ModelPlazaService) yingzoTextPricesForUser(ctx context.Context, catalog *AgentModelCatalogService, groupID, userID int64, model AgentGroupModel, accounts []*Account, at time.Time) []YingzoModelPrice {
	prices := []YingzoModelPrice{}
	if model.RateMultiplier == nil || !validYingzoPrice(*model.RateMultiplier) || s.resolver == nil || s.billingService == nil {
		return prices
	}
	baseRate := *model.RateMultiplier
	effRate := baseRate
	promoApplied := false
	if userID > 0 && catalog != nil && catalog.promotions != nil {
		effRate, promoApplied = catalog.promotions.ApplyTextRate(ctx, userID, at, model.Platform, model.ModelCode, baseRate)
	}
	// A direct Agent-group channel price is valid even when no account currently
	// advertises the model. Otherwise resolve each eligible account's source group
	// just as the gateway does; distinct final prices are returned as variants.
	candidates := append([]*Account{{Platform: model.Platform}}, accounts...)
	seen := make(map[string]bool)
	for _, account := range candidates {
		resolved, _, err := s.resolver.ResolveAgentAccountCandidates(ctx, groupID, account, model.ModelCode)
		if err != nil {
			continue
		}
		basePrice, err := s.yingzoResolvedPrice(ctx, model, resolved, at)
		if err != nil {
			continue
		}
		price := basePrice
		if promoApplied && effRate < baseRate {
			discountedModel := model
			r := effRate
			discountedModel.RateMultiplier = &r
			if discounted, dErr := s.yingzoResolvedPrice(ctx, discountedModel, resolved, at); dErr == nil {
				price = applyOriginalTextPriceFields(discounted, basePrice)
			}
		}
		key, _ := json.Marshal(price)
		if !seen[string(key)] {
			seen[string(key)] = true
			prices = append(prices, price)
		}
	}
	return prices
}

func applyOriginalTextPriceFields(discounted, base YingzoModelPrice) YingzoModelPrice {
	changed := false
	if discounted.UnitPrice != nil && base.UnitPrice != nil && *discounted.UnitPrice < *base.UnitPrice {
		orig := *base.UnitPrice
		discounted.OriginalUnitPrice = &orig
		changed = true
	}
	if discounted.InputPrice != nil && base.InputPrice != nil && *discounted.InputPrice < *base.InputPrice {
		orig := *base.InputPrice
		discounted.OriginalInputPrice = &orig
		changed = true
	}
	if discounted.OutputPrice != nil && base.OutputPrice != nil && *discounted.OutputPrice < *base.OutputPrice {
		orig := *base.OutputPrice
		discounted.OriginalOutputPrice = &orig
		changed = true
	}
	if discounted.CacheRead != nil && base.CacheRead != nil && *discounted.CacheRead < *base.CacheRead {
		orig := *base.CacheRead
		discounted.OriginalCacheRead = &orig
		changed = true
	}
	if discounted.CacheWrite != nil && base.CacheWrite != nil && *discounted.CacheWrite < *base.CacheWrite {
		orig := *base.CacheWrite
		discounted.OriginalCacheWrite = &orig
		changed = true
	}
	if discounted.CacheWrite1h != nil && base.CacheWrite1h != nil && *discounted.CacheWrite1h < *base.CacheWrite1h {
		orig := *base.CacheWrite1h
		discounted.OriginalCacheWrite1h = &orig
		changed = true
	}
	discounted.PromotionApplied = changed
	return discounted
}

func (s *ModelPlazaService) yingzoResolvedPrice(ctx context.Context, model AgentGroupModel, resolved *ResolvedPricing, at time.Time) (YingzoModelPrice, error) {
	quote := func(tokens UsageTokens, scale float64) (*float64, error) {
		cost, err := s.billingService.CalculateCostUnified(CostInput{
			Ctx: ctx, Model: model.ModelCode, Tokens: tokens, RequestCount: 1,
			RateMultiplier: *model.RateMultiplier, Resolver: s.resolver, Resolved: resolved, PricingAt: at,
		})
		if err != nil {
			return nil, err
		}
		value := cost.ActualCost * scale
		if !validYingzoPrice(value) {
			return nil, ErrAgentChannelPricingUnavailable
		}
		return &value, nil
	}
	price := YingzoModelPrice{Unit: "million_tokens"}
	if resolved.Mode != BillingModeToken {
		price.Unit = "request"
		value, err := quote(UsageTokens{}, 1)
		price.UnitPrice = value
		return price, err
	}
	// Quote one token, then scale the display. A million-token sample would
	// accidentally select a higher context tier instead of a unit price.
	fields := []struct {
		tokens UsageTokens
		dest   **float64
	}{
		{UsageTokens{InputTokens: 1}, &price.InputPrice},
		{UsageTokens{OutputTokens: 1}, &price.OutputPrice},
		{UsageTokens{CacheReadTokens: 1}, &price.CacheRead},
		{UsageTokens{CacheCreationTokens: 1}, &price.CacheWrite},
	}
	if resolved.BasePricing != nil && resolved.BasePricing.SupportsCacheBreakdown {
		fields = append(fields, struct {
			tokens UsageTokens
			dest   **float64
		}{UsageTokens{CacheCreation1hTokens: 1, CacheCreationTokens: 1}, &price.CacheWrite1h})
	}
	for _, field := range fields {
		value, err := quote(field.tokens, 1e6)
		if err != nil {
			return price, err
		}
		*field.dest = value
	}
	return price, nil
}
