package handler

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// GetAgentPricingCompatibility exposes the small pricing shape consumed by
// older desktop clients. It is an adapter over the Agent catalogue; the
// canonical endpoint remains /api/v1/agent/pricing.
func (h *AgentHandler) GetAgentPricingCompatibility(c *gin.Context) {
	apiKey, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || apiKey == nil || apiKey.Group == nil || !apiKey.Group.IsAgent() {
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "invalid_api_key", "message": "Invalid Agent API key"}})
		return
	}
	if h.agentModels == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "agent_pricing_unavailable", "message": "Unable to resolve current Agent pricing"}})
		return
	}
	config, err := h.agentModels.GetConfig(c.Request.Context(), apiKey.Group.ID)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "agent_pricing_unavailable", "message": "Unable to resolve current Agent pricing"}})
		return
	}
	data := make([]gin.H, 0)
	for _, model := range config.Models {
		if model.MediaType != service.AgentMediaTypeVideo || !model.Enabled || !model.Available || model.Excluded {
			continue
		}
		resolutions := make([]string, 0, len(model.Prices))
		seen := map[string]struct{}{}
		for _, price := range model.Prices {
			if price.VideoChannelID != "" && c.Query("video_channels") != "1" {
				continue
			}
			if service.IsSeedanceModel(model.ModelCode) {
				available := false
				for _, ch := range service.PublicVideoChannels(model.VideoChannels) {
					if ch.ID == price.VideoChannelID {
						available = true
						break
					}
				}
				if !available {
					continue
				}
			}
			if !agentModelPriceEnabled(price) {
				continue
			}
			resolution := strings.TrimSpace(price.Resolution)
			if resolution == "" {
				continue
			}
			if _, exists := seen[resolution]; exists {
				continue
			}
			seen[resolution] = struct{}{}
			resolutions = append(resolutions, resolution)
		}
		if len(resolutions) == 0 {
			continue
		}
		data = append(data, gin.H{
			"model_name": model.ModelCode,
			"billing_usage_schema": gin.H{
				"resolution": gin.H{"enum": resolutions},
			},
		})
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

type agentPricingSnapshotRule struct {
	FreeInputImages     *int     `json:"free_input_images,omitempty"`
	InputImageUnitPrice *float64 `json:"input_image_unit_price,omitempty"`
	VideoChannelID      string   `json:"video_channel_id"`
	Model               string   `json:"model"`
	Platform            string   `json:"platform"`
	MediaType           string   `json:"media_type"`
	Resolution          string   `json:"resolution"`
	UnitKind            string   `json:"unit_kind"`
	UnitPrice           float64  `json:"unit_price"`
	EffectiveUnitPrice  float64  `json:"effective_unit_price"`
	BillingMultiplier   float64  `json:"billing_multiplier"`
	ReferenceMultiplier float64  `json:"reference_multiplier"`
}

type agentPricingSnapshot struct {
	SchemaVersion  string                     `json:"schema_version"`
	PricingVersion string                     `json:"pricing_version"`
	Currency       string                     `json:"currency"`
	Rules          []agentPricingSnapshotRule `json:"rules"`
	FetchedAt      time.Time                  `json:"fetched_at"`
	ValidUntil     time.Time                  `json:"valid_until"`
}

const agentPricingSnapshotTTL = 24 * time.Hour

// GetAgentPricingSnapshot exposes only explicitly configured Agent pricing.
func (h *AgentHandler) GetAgentPricingSnapshot(c *gin.Context) {
	apiKey, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || apiKey.Group == nil || apiKey.GroupID == nil || !apiKey.Group.IsAgent() {
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "invalid_api_key", "message": "Invalid Agent API key"}})
		return
	}

	if h.agentModels == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "agent_pricing_unavailable", "message": "Unable to resolve current Agent pricing"}})
		return
	}
	fetchedAt := time.Now().UTC()
	config, nextBoundary, err := h.agentModels.GetConfigForUser(c.Request.Context(), apiKey.Group.ID, apiKey.UserID, fetchedAt)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "agent_pricing_unavailable", "message": "Unable to resolve current Agent pricing"}})
		return
	}
	rules := make([]agentPricingSnapshotRule, 0)
	for _, model := range config.Models {
		if !model.Enabled || !model.Available || model.Excluded {
			continue
		}
		// 文本模型：每模型一个倍率，作用在该账号所属源分组的渠道价之上。
		if service.UsesAgentTokenPricing(model.MediaType, model.ModelCode) {
			if model.RateMultiplier == nil {
				continue
			}
			rules = append(rules, agentPricingSnapshotRule{
				Model: model.ModelCode, Platform: model.Platform, MediaType: model.MediaType,
				UnitKind: "channel_price_multiplier", UnitPrice: 1,
				BillingMultiplier: *model.RateMultiplier, EffectiveUnitPrice: *model.RateMultiplier,
			})
			continue
		}
		for _, price := range model.Prices {
			var free *int
			var inputPrice *float64
			if service.IsSeedreamModel(model.ModelCode) {
				f := service.SeedreamDefaultFreeInputs(model.ModelCode)
				if model.FreeInputImages != nil {
					f = *model.FreeInputImages
				}
				free, inputPrice = &f, model.InputImageUnitPrice
				if inputPrice == nil && model.ModelCode != service.Seedream55Model {
					zero := 0.0
					inputPrice = &zero
				}
			}
			if !agentModelPriceEnabled(price) {
				continue
			}
			resolution := price.Resolution
			if service.IsSeedreamModel(model.ModelCode) && resolution == "1K" {
				resolution = "1.5K"
			}
			rules = append(rules, agentPricingSnapshotRule{
				Model: model.ModelCode, Platform: model.Platform, MediaType: model.MediaType,
				FreeInputImages: free, InputImageUnitPrice: inputPrice,
				VideoChannelID: price.VideoChannelID, Resolution: resolution, UnitKind: price.BillingUnit,
				UnitPrice: price.UnitPrice, EffectiveUnitPrice: price.UnitPrice,
				BillingMultiplier: 1,
			})
		}
	}
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].Platform != rules[j].Platform {
			return rules[i].Platform < rules[j].Platform
		}
		if rules[i].Model != rules[j].Model {
			return rules[i].Model < rules[j].Model
		}
		if rules[i].VideoChannelID != rules[j].VideoChannelID {
			return rules[i].VideoChannelID < rules[j].VideoChannelID
		}
		return rules[i].Resolution < rules[j].Resolution
	})

	validUntil := fetchedAt.Add(agentPricingSnapshotTTL)
	if nextBoundary != nil && nextBoundary.After(fetchedAt) && nextBoundary.Before(validUntil) {
		validUntil = *nextBoundary
	}
	pricingHash := hashJSON(rules)
	c.JSON(http.StatusOK, agentPricingSnapshot{
		SchemaVersion:  "3.0.0",
		PricingVersion: "price_" + pricingHash[:24],
		Currency:       "credit",
		Rules:          rules,
		FetchedAt:      fetchedAt,
		ValidUntil:     validUntil,
	})
}
