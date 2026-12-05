package admin

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// ModelPromotionHandler manages time-bounded promotional model discount campaigns.
type ModelPromotionHandler struct {
	svc *service.ModelPromotionService
}

// NewModelPromotionHandler constructs the admin model promotion handler.
func NewModelPromotionHandler(svc *service.ModelPromotionService) *ModelPromotionHandler {
	return &ModelPromotionHandler{svc: svc}
}

type modelPromotionTierPayload struct {
	VideoChannelID string  `json:"video_channel_id"`
	Resolution     string  `json:"resolution"`
	DiscountMode   string  `json:"discount_mode"`
	DiscountValue  float64 `json:"discount_value"`
}

type modelPromotionModelPayload struct {
	Platform                string                      `json:"platform"`
	ModelCode               string                      `json:"model_code"`
	MediaType               string                      `json:"media_type"`
	DefaultDiscountRatio    *float64                    `json:"default_discount_ratio"`
	InputImageDiscountMode  *string                     `json:"input_image_discount_mode"`
	InputImageDiscountValue *float64                    `json:"input_image_discount_value"`
	Tiers                   []modelPromotionTierPayload `json:"tiers"`
}

type saveModelPromotionRequest struct {
	Name     string                       `json:"name"`
	Notes    string                       `json:"notes"`
	Enabled  *bool                        `json:"enabled"`
	StartsAt string                       `json:"starts_at"`
	EndsAt   string                       `json:"ends_at"`
	UserIDs  []int64                      `json:"user_ids"`
	Models   []modelPromotionModelPayload `json:"models"`
}

type toggleModelPromotionRequest struct {
	Enabled *bool `json:"enabled"`
}

type resolvePromotionUsersRequest struct {
	Identifiers []string `json:"identifiers"`
}

// List returns paginated promotion campaigns together with lifecycle stats.
// GET /api/v1/admin/model-promotions
func (h *ModelPromotionHandler) List(c *gin.Context) {
	if h == nil || h.svc == nil {
		response.Error(c, http.StatusServiceUnavailable, "Model promotion service is not configured")
		return
	}
	page, pageSize := response.ParsePagination(c)
	search := strings.TrimSpace(c.Query("search"))
	if len(search) > 160 {
		search = search[:160]
	}
	var userID *int64
	if rawUID := strings.TrimSpace(c.Query("user_id")); rawUID != "" {
		parsed, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || parsed <= 0 {
			response.BadRequest(c, "Invalid user_id query parameter")
			return
		}
		userID = &parsed
	}
	res, err := h.svc.List(c.Request.Context(), service.ModelPromotionFilter{
		Search:    search,
		Status:    c.Query("status"),
		UserID:    userID,
		ModelCode: c.Query("model_code"),
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// GetCatalog returns the Yingzo Agent global public models, video channels, and reference prices.
// GET /api/v1/admin/model-promotions/catalog
func (h *ModelPromotionHandler) GetCatalog(c *gin.Context) {
	if h == nil || h.svc == nil {
		response.Error(c, http.StatusServiceUnavailable, "Model promotion service is not configured")
		return
	}
	catalog, err := h.svc.GetPromotionCatalog(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, catalog)
}

// ResolveUsers batch-resolves emails, usernames, or numeric IDs for Step 1 user assignment.
// POST /api/v1/admin/model-promotions/resolve-users
func (h *ModelPromotionHandler) ResolveUsers(c *gin.Context) {
	if h == nil || h.svc == nil {
		response.Error(c, http.StatusServiceUnavailable, "Model promotion service is not configured")
		return
	}
	var req resolvePromotionUsersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	res, err := h.svc.ResolveUsers(c.Request.Context(), req.Identifiers)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// GetByID returns one promotion campaign with hydrated users, models, and tiers.
// GET /api/v1/admin/model-promotions/:id
func (h *ModelPromotionHandler) GetByID(c *gin.Context) {
	if h == nil || h.svc == nil {
		response.Error(c, http.StatusServiceUnavailable, "Model promotion service is not configured")
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid promotion ID")
		return
	}
	item, err := h.svc.GetByID(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

// Create creates a new promotional discount campaign.
// POST /api/v1/admin/model-promotions
func (h *ModelPromotionHandler) Create(c *gin.Context) {
	if h == nil || h.svc == nil {
		response.Error(c, http.StatusServiceUnavailable, "Model promotion service is not configured")
		return
	}
	var req saveModelPromotionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	domainInput, errMsg := req.toServiceModel()
	if errMsg != "" {
		response.BadRequest(c, errMsg)
		return
	}
	if subject, ok := middleware.GetAuthSubjectFromContext(c); ok && subject.UserID > 0 {
		uid := subject.UserID
		domainInput.CreatedBy = &uid
	}
	created, err := h.svc.Create(c.Request.Context(), domainInput)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, created)
}

// Update atomically replaces an existing promotional discount campaign.
// PUT /api/v1/admin/model-promotions/:id
func (h *ModelPromotionHandler) Update(c *gin.Context) {
	if h == nil || h.svc == nil {
		response.Error(c, http.StatusServiceUnavailable, "Model promotion service is not configured")
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid promotion ID")
		return
	}
	var req saveModelPromotionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	domainInput, errMsg := req.toServiceModel()
	if errMsg != "" {
		response.BadRequest(c, errMsg)
		return
	}
	updated, err := h.svc.Update(c.Request.Context(), id, domainInput)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, updated)
}

// SetEnabled toggles a promotion campaign's enabled flag.
// PATCH /api/v1/admin/model-promotions/:id/enabled
func (h *ModelPromotionHandler) SetEnabled(c *gin.Context) {
	if h == nil || h.svc == nil {
		response.Error(c, http.StatusServiceUnavailable, "Model promotion service is not configured")
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid promotion ID")
		return
	}
	var req toggleModelPromotionRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil {
		response.BadRequest(c, "enabled boolean field is required")
		return
	}
	updated, err := h.svc.SetEnabled(c.Request.Context(), id, *req.Enabled)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, updated)
}

// Delete removes a promotional discount campaign.
// DELETE /api/v1/admin/model-promotions/:id
func (h *ModelPromotionHandler) Delete(c *gin.Context) {
	if h == nil || h.svc == nil {
		response.Error(c, http.StatusServiceUnavailable, "Model promotion service is not configured")
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid promotion ID")
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

func (r *saveModelPromotionRequest) toServiceModel() (*service.ModelPromotion, string) {
	startsAt, err := parsePromotionTimestamp(r.StartsAt)
	if err != nil {
		return nil, "Invalid starts_at timestamp (expected RFC3339)"
	}
	endsAt, err := parsePromotionTimestamp(r.EndsAt)
	if err != nil {
		return nil, "Invalid ends_at timestamp (expected RFC3339)"
	}
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	models := make([]service.ModelPromotionModelRule, 0, len(r.Models))
	for _, m := range r.Models {
		tiers := make([]service.ModelPromotionTierRule, 0, len(m.Tiers))
		for _, t := range m.Tiers {
			tiers = append(tiers, service.ModelPromotionTierRule{
				VideoChannelID: t.VideoChannelID,
				Resolution:     t.Resolution,
				DiscountMode:   t.DiscountMode,
				DiscountValue:  t.DiscountValue,
			})
		}
		models = append(models, service.ModelPromotionModelRule{
			Platform:                m.Platform,
			ModelCode:               m.ModelCode,
			MediaType:               m.MediaType,
			DefaultDiscountRatio:    m.DefaultDiscountRatio,
			InputImageDiscountMode:  m.InputImageDiscountMode,
			InputImageDiscountValue: m.InputImageDiscountValue,
			Tiers:                   tiers,
		})
	}
	return &service.ModelPromotion{
		Name:     r.Name,
		Notes:    r.Notes,
		Enabled:  enabled,
		StartsAt: startsAt,
		EndsAt:   endsAt,
		UserIDs:  r.UserIDs,
		Models:   models,
	}, ""
}

func parsePromotionTimestamp(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if t, err := time.Parse(time.RFC3339Nano, trimmed); err == nil {
		return t.UTC(), nil
	}
	t, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}
