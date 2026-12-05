//go:build unit

package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type handlerPromoRepoStub struct {
	items  map[int64]service.ModelPromotion
	nextID int64
	users  map[int64]service.ModelPromotionUserSummary
}

func newHandlerPromoRepoStub() *handlerPromoRepoStub {
	return &handlerPromoRepoStub{
		items:  map[int64]service.ModelPromotion{},
		nextID: 1,
		users: map[int64]service.ModelPromotionUserSummary{
			10: {ID: 10, Email: "alice@example.com", Username: "alice", Status: "active"},
			11: {ID: 11, Email: "bob@example.com", Username: "bob", Status: "active"},
		},
	}
}

func (s *handlerPromoRepoStub) List(_ context.Context, _ service.ModelPromotionFilter, _ time.Time) ([]service.ModelPromotion, int64, service.ModelPromotionStats, error) {
	out := make([]service.ModelPromotion, 0, len(s.items))
	for _, p := range s.items {
		out = append(out, p)
	}
	return out, int64(len(out)), service.ModelPromotionStats{Total: int64(len(out)), Active: int64(len(out))}, nil
}

func (s *handlerPromoRepoStub) GetByID(_ context.Context, id int64) (*service.ModelPromotion, error) {
	p, ok := s.items[id]
	if !ok {
		return nil, service.ErrModelPromotionNotFound
	}
	cp := p
	return &cp, nil
}

func (s *handlerPromoRepoStub) Create(_ context.Context, input *service.ModelPromotion) (*service.ModelPromotion, error) {
	id := s.nextID
	s.nextID++
	cp := *input
	cp.ID = id
	s.items[id] = cp
	return &cp, nil
}

func (s *handlerPromoRepoStub) Update(_ context.Context, input *service.ModelPromotion) (*service.ModelPromotion, error) {
	if _, ok := s.items[input.ID]; !ok {
		return nil, service.ErrModelPromotionNotFound
	}
	cp := *input
	s.items[input.ID] = cp
	return &cp, nil
}

func (s *handlerPromoRepoStub) SetEnabled(_ context.Context, id int64, enabled bool) (*service.ModelPromotion, error) {
	p, ok := s.items[id]
	if !ok {
		return nil, service.ErrModelPromotionNotFound
	}
	p.Enabled = enabled
	s.items[id] = p
	return &p, nil
}

func (s *handlerPromoRepoStub) Delete(_ context.Context, id int64) error {
	if _, ok := s.items[id]; !ok {
		return service.ErrModelPromotionNotFound
	}
	delete(s.items, id)
	return nil
}

func (s *handlerPromoRepoStub) ListEnabledNonExpired(_ context.Context, _ time.Time) ([]service.ModelPromotion, error) {
	return nil, nil
}

func (s *handlerPromoRepoStub) ResolveUsersByIdentifiers(_ context.Context, _ []string) ([]service.ModelPromotionUserSummary, error) {
	return []service.ModelPromotionUserSummary{s.users[10], s.users[11]}, nil
}

func (s *handlerPromoRepoStub) ListExistingUserIDs(_ context.Context, ids []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	for _, id := range ids {
		if _, ok := s.users[id]; ok {
			out[id] = true
		}
	}
	return out, nil
}

func TestModelPromotionHandler_CRUDAndResolveUsers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newHandlerPromoRepoStub()
	svc := service.NewModelPromotionService(repo, nil, nil)
	h := NewModelPromotionHandler(svc)

	r := gin.New()
	g := r.Group("/api/v1/admin/model-promotions")
	g.GET("", h.List)
	g.POST("/resolve-users", h.ResolveUsers)
	g.GET("/:id", h.GetByID)
	g.POST("", h.Create)
	g.PUT("/:id", h.Update)
	g.PATCH("/:id/enabled", h.SetEnabled)
	g.DELETE("/:id", h.Delete)

	// 1. Resolve users (email + numeric ID + unmatched)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/model-promotions/resolve-users", bytes.NewBufferString(`{"identifiers":["ALICE@example.com","11","ghost@example.com"]}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resolveResp struct {
		Code int                                      `json:"code"`
		Data service.ModelPromotionResolveUsersResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resolveResp))
	require.Len(t, resolveResp.Data.Matched, 2)
	require.Equal(t, []string{"ghost@example.com"}, resolveResp.Data.Unmatched)

	// 2. Reject invalid timestamp on Create
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/model-promotions", bytes.NewBufferString(`{"name":"Bad","starts_at":"not-a-date","ends_at":"2026-12-10T00:00:00Z","user_ids":[10],"models":[]}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code)

	// 3. Create valid promotion
	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	body := map[string]any{
		"name":      "VIP Video Week",
		"notes":     "internal note",
		"enabled":   true,
		"starts_at": start,
		"ends_at":   end,
		"user_ids":  []int64{10},
		"models": []map[string]any{
			{
				"platform":               "openai",
				"model_code":             "gpt-5",
				"media_type":             "text",
				"default_discount_ratio": 0.75,
				"tiers":                  []any{},
			},
		},
	}
	raw, _ := json.Marshal(body)
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/model-promotions", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	// 4. Toggle enabled
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/admin/model-promotions/1/enabled", bytes.NewBufferString(`{"enabled":false}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.False(t, repo.items[1].Enabled)

	// 5. Update promotion
	body["name"] = "VIP Video Week Updated"
	raw, _ = json.Marshal(body)
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/model-promotions/1", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "VIP Video Week Updated", repo.items[1].Name)

	// 6. List
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/model-promotions", nil))
	require.Equal(t, http.StatusOK, w.Code)

	// 7. Delete
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/admin/model-promotions/1", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Empty(t, repo.items)
}
