//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type accountProfileAPIKeyRepoStub struct {
	service.APIKeyRepository
	key *service.APIKey
	err error
}

func (s *accountProfileAPIKeyRepoStub) GetByID(_ context.Context, _ int64) (*service.APIKey, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.key == nil {
		return nil, service.ErrAPIKeyNotFound
	}
	clone := *s.key
	return &clone, nil
}

func TestAccountProfileReturnsCurrentUserConcurrency(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, limit := range []int{1, 10, 30, 0, -1} {
		repo := &userHandlerRepoStub{user: &service.User{
			ID: 42, Username: "creator", Balance: 10, Concurrency: limit,
		}}
		h := &GatewayHandler{userService: service.NewUserService(repo, nil, nil, nil)}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1/account", nil)
		c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{UserID: 42})
		// A cached auth subject may lag an administrator's quota change.
		c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 42, Concurrency: 8})
		h.AccountProfile(c)
		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		var payload map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
		require.Equal(t, "yingzo.account", payload["object"])
		require.Equal(t, float64(limit), payload["concurrency"])
		require.Equal(t, float64(10), payload["remaining"])
		require.Equal(t, "CNY", payload["unit"])
	}
}

func TestAccountProfileConcurrencyRequiresAuthentication(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/account", nil)
	(&GatewayHandler{}).AccountProfile(c)
	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestAccountProfile_QuotaKeyAndSharedPoolBalance(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("quota key reads fresh DB remaining quota instead of stale auth snapshot or total balance", func(t *testing.T) {
		userRepo := &userHandlerRepoStub{user: &service.User{
			ID: 42, Username: "creator", Balance: 9600, AllocatedQuota: 2100, Concurrency: 10,
		}}
		keyRepo := &accountProfileAPIKeyRepoStub{key: &service.APIKey{
			ID: 7, UserID: 42, Name: "Key 1", QuotaEnabled: true, Quota: 500, QuotaUsed: 400,
		}}
		h := &GatewayHandler{
			userService:   service.NewUserService(userRepo, nil, nil, nil),
			apiKeyService: service.NewAPIKeyService(keyRepo, nil, nil, nil, nil, nil, &config.Config{}),
		}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1/account", nil)
		// 上下文持有的认证缓存快照 quota_used 滞后为 0
		c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{
			ID: 7, UserID: 42, QuotaEnabled: true, Quota: 500, QuotaUsed: 0,
		})
		c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 42})

		h.AccountProfile(c)
		require.Equal(t, http.StatusOK, w.Code)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
		require.Equal(t, float64(100), payload["balance"])
		require.Equal(t, float64(100), payload["remaining"])
		require.Equal(t, true, payload["quota_enabled"])
		require.Equal(t, "CNY", payload["unit"])
	})

	t.Run("quota key with zero limit returns zero instead of shared pool", func(t *testing.T) {
		userRepo := &userHandlerRepoStub{user: &service.User{
			ID: 42, Username: "creator", Balance: 10000, AllocatedQuota: 2500, Concurrency: 10,
		}}
		h := &GatewayHandler{userService: service.NewUserService(userRepo, nil, nil, nil)}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1/account", nil)
		c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{
			ID: 8, UserID: 42, QuotaEnabled: true, Quota: 0, QuotaUsed: 0,
		})
		c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 42})

		h.AccountProfile(c)
		require.Equal(t, http.StatusOK, w.Code)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
		require.Equal(t, float64(0), payload["balance"])
		require.Equal(t, float64(0), payload["remaining"])
		require.Equal(t, true, payload["quota_enabled"])
		require.Equal(t, "CNY", payload["unit"])
	})

	t.Run("non-quota key returns unallocated shared balance pool", func(t *testing.T) {
		userRepo := &userHandlerRepoStub{user: &service.User{
			ID: 42, Username: "creator", Balance: 10000, AllocatedQuota: 2500, Concurrency: 10,
		}}
		h := &GatewayHandler{userService: service.NewUserService(userRepo, nil, nil, nil)}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1/account", nil)
		c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{
			ID: 9, UserID: 42, QuotaEnabled: false, Quota: 0,
		})
		c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 42})

		h.AccountProfile(c)
		require.Equal(t, http.StatusOK, w.Code)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
		require.Equal(t, float64(7500), payload["balance"])
		require.Equal(t, float64(7500), payload["remaining"])
		require.Equal(t, false, payload["quota_enabled"])
		require.Equal(t, "CNY", payload["unit"])
	})
}
