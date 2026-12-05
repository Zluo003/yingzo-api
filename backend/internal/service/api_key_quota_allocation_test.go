//go:build unit

package service

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

type quotaAllocationUserRepoStub struct {
	UserRepository
	users map[int64]*User
}

func (s *quotaAllocationUserRepoStub) GetByID(_ context.Context, id int64) (*User, error) {
	u, ok := s.users[id]
	if !ok {
		return nil, ErrUserNotFound
	}
	clone := *u
	return &clone, nil
}

type quotaAllocationAPIKeyRepoStub struct {
	nextID       int64
	users        map[int64]*User
	keys         map[int64]*APIKey
	deletedIDs   []int64
	listedUserID []int64
}

func newQuotaAllocationRepoStub(users map[int64]*User) *quotaAllocationAPIKeyRepoStub {
	return &quotaAllocationAPIKeyRepoStub{
		nextID: 1,
		users:  users,
		keys:   make(map[int64]*APIKey),
	}
}

func (r *quotaAllocationAPIKeyRepoStub) activeAllocated(userID, excludeID int64) float64 {
	var sum float64
	for _, k := range r.keys {
		if k.UserID != userID || k.DeletedAt != nil || k.ID == excludeID {
			continue
		}
		if k.HasQuotaLimit() {
			sum += k.GetQuotaRemaining()
		}
	}
	return QuantizeUsageBillingAmount(sum)
}

func (r *quotaAllocationAPIKeyRepoStub) syncUserAllocated(userID int64) {
	if u, ok := r.users[userID]; ok {
		u.AllocatedQuota = r.activeAllocated(userID, 0)
	}
}

func (r *quotaAllocationAPIKeyRepoStub) Create(_ context.Context, key *APIKey) error {
	if key.ID == 0 {
		key.ID = r.nextID
		r.nextID++
	}
	clone := *key
	r.keys[clone.ID] = &clone
	r.syncUserAllocated(key.UserID)
	return nil
}

func (r *quotaAllocationAPIKeyRepoStub) CreateWithAllocatedQuota(ctx context.Context, key *APIKey, initialQuota float64) error {
	u, ok := r.users[key.UserID]
	if !ok {
		return ErrUserNotFound
	}
	allocated := r.activeAllocated(key.UserID, 0)
	pool := QuantizeUsageBillingAmount(math.Max(0, u.Balance-allocated))
	if QuantizeUsageBillingAmount(initialQuota) > pool {
		return ErrInsufficientUnallocatedBalance
	}
	return r.Create(ctx, key)
}

func (r *quotaAllocationAPIKeyRepoStub) MutateAPIKeyWithQuota(
	_ context.Context,
	userID, keyID int64,
	fn func(current *APIKey, userBalance, otherAllocated float64) (APIKeyUpdateFields, error),
) (*APIKey, error) {
	u, ok := r.users[userID]
	if !ok {
		return nil, ErrUserNotFound
	}
	stored, ok := r.keys[keyID]
	if !ok || stored.DeletedAt != nil {
		return nil, ErrAPIKeyNotFound
	}
	if stored.UserID != userID {
		return nil, ErrInsufficientPerms
	}
	current := *stored
	otherAllocated := r.activeAllocated(userID, keyID)
	fields, err := fn(&current, u.Balance, otherAllocated)
	if err != nil {
		return nil, err
	}
	if !fields.IsEmpty() {
		updated := *stored
		if fields.Name {
			updated.Name = current.Name
		}
		if fields.Status {
			updated.Status = current.Status
		}
		if fields.QuotaEnabled {
			updated.QuotaEnabled = current.QuotaEnabled
		}
		if fields.Quota {
			updated.Quota = current.Quota
		}
		if fields.QuotaUsed {
			updated.QuotaUsed = current.QuotaUsed
		}
		r.keys[keyID] = &updated
		r.syncUserAllocated(userID)
		res := updated
		return &res, nil
	}
	res := *stored
	return &res, nil
}

func (r *quotaAllocationAPIKeyRepoStub) GetByID(_ context.Context, id int64) (*APIKey, error) {
	k, ok := r.keys[id]
	if !ok || k.DeletedAt != nil {
		return nil, ErrAPIKeyNotFound
	}
	clone := *k
	return &clone, nil
}

func (r *quotaAllocationAPIKeyRepoStub) GetKeyAndOwnerID(_ context.Context, id int64) (string, int64, error) {
	k, ok := r.keys[id]
	if !ok || k.DeletedAt != nil {
		return "", 0, ErrAPIKeyNotFound
	}
	return k.Key, k.UserID, nil
}

func (r *quotaAllocationAPIKeyRepoStub) GetDeleteMetadata(_ context.Context, id int64) (string, int64, bool, error) {
	k, ok := r.keys[id]
	if !ok || k.DeletedAt != nil {
		return "", 0, false, ErrAPIKeyNotFound
	}
	return k.Key, k.UserID, k.HasQuotaLimit(), nil
}

func (r *quotaAllocationAPIKeyRepoStub) GetOwnerIDIncludeDeleted(_ context.Context, id int64) (int64, error) {
	k, ok := r.keys[id]
	if !ok {
		return 0, ErrAPIKeyNotFound
	}
	return k.UserID, nil
}

func (r *quotaAllocationAPIKeyRepoStub) GetByKey(context.Context, string) (*APIKey, error) {
	panic("unexpected GetByKey call")
}
func (r *quotaAllocationAPIKeyRepoStub) GetByKeyForAuth(context.Context, string) (*APIKey, error) {
	panic("unexpected GetByKeyForAuth call")
}
func (r *quotaAllocationAPIKeyRepoStub) Update(_ context.Context, key *APIKey, _ APIKeyUpdateFields) error {
	clone := *key
	r.keys[clone.ID] = &clone
	r.syncUserAllocated(key.UserID)
	return nil
}
func (r *quotaAllocationAPIKeyRepoStub) Delete(_ context.Context, id int64) error {
	return r.DeleteWithAudit(context.Background(), id)
}
func (r *quotaAllocationAPIKeyRepoStub) DeleteWithAudit(_ context.Context, id int64) error {
	k, ok := r.keys[id]
	if !ok {
		return ErrAPIKeyNotFound
	}
	now := time.Now()
	k.DeletedAt = &now
	r.deletedIDs = append(r.deletedIDs, id)
	r.syncUserAllocated(k.UserID)
	return nil
}
func (r *quotaAllocationAPIKeyRepoStub) ListByUserID(context.Context, int64, pagination.PaginationParams, APIKeyListFilters) ([]APIKey, *pagination.PaginationResult, error) {
	return nil, &pagination.PaginationResult{}, nil
}
func (r *quotaAllocationAPIKeyRepoStub) VerifyOwnership(context.Context, int64, []int64) ([]int64, error) {
	return nil, nil
}
func (r *quotaAllocationAPIKeyRepoStub) CountByUserID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *quotaAllocationAPIKeyRepoStub) ExistsByKey(context.Context, string) (bool, error) {
	return false, nil
}
func (r *quotaAllocationAPIKeyRepoStub) ListByGroupID(context.Context, int64, pagination.PaginationParams) ([]APIKey, *pagination.PaginationResult, error) {
	return nil, nil, nil
}
func (r *quotaAllocationAPIKeyRepoStub) SearchAPIKeys(context.Context, int64, string, int) ([]APIKey, error) {
	return nil, nil
}
func (r *quotaAllocationAPIKeyRepoStub) ClearGroupIDByGroupID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *quotaAllocationAPIKeyRepoStub) UpdateGroupIDByUserAndGroup(context.Context, int64, int64, int64) (int64, error) {
	return 0, nil
}
func (r *quotaAllocationAPIKeyRepoStub) CountByGroupID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *quotaAllocationAPIKeyRepoStub) ListKeysByUserID(_ context.Context, userID int64) ([]string, error) {
	r.listedUserID = append(r.listedUserID, userID)
	var out []string
	for _, k := range r.keys {
		if k.UserID == userID && k.DeletedAt == nil {
			out = append(out, k.Key)
		}
	}
	return out, nil
}
func (r *quotaAllocationAPIKeyRepoStub) ListKeysByGroupID(context.Context, int64) ([]string, error) {
	return nil, nil
}
func (r *quotaAllocationAPIKeyRepoStub) IncrementQuotaUsed(context.Context, int64, float64) (float64, error) {
	return 0, nil
}
func (r *quotaAllocationAPIKeyRepoStub) UpdateLastUsed(context.Context, int64, time.Time) error {
	return nil
}
func (r *quotaAllocationAPIKeyRepoStub) IncrementRateLimitUsage(context.Context, int64, float64) error {
	return nil
}
func (r *quotaAllocationAPIKeyRepoStub) ResetRateLimitWindows(context.Context, int64) error {
	return nil
}
func (r *quotaAllocationAPIKeyRepoStub) GetRateLimitData(context.Context, int64) (*APIKeyRateLimitData, error) {
	return nil, nil
}

type balanceCacheInvalidatorStub struct {
	userIDs []int64
}

func (b *balanceCacheInvalidatorStub) InvalidateUserBalance(_ context.Context, userID int64) error {
	b.userIDs = append(b.userIDs, userID)
	return nil
}

func newQuotaAllocationTestService(balance float64) (*APIKeyService, *quotaAllocationAPIKeyRepoStub, *apiKeyCacheStub, *balanceCacheInvalidatorStub, map[int64]*User) {
	users := map[int64]*User{
		1: {ID: 1, Balance: balance, Status: StatusActive},
		2: {ID: 2, Balance: 500, Status: StatusActive},
	}
	repo := newQuotaAllocationRepoStub(users)
	userRepo := &quotaAllocationUserRepoStub{users: users}
	cache := &apiKeyCacheStub{}
	balInv := &balanceCacheInvalidatorStub{}
	cfg := &config.Config{}
	cfg.Default.APIKeyPrefix = "sk-"
	svc := &APIKeyService{
		apiKeyRepo:          repo,
		userRepo:            userRepo,
		cache:               cache,
		balanceCacheInvalid: balInv,
		cfg:                 cfg,
	}
	return svc, repo, cache, balInv, users
}

func TestAPIKeyService_QuotaAllocation_CreateAndPoolLimit(t *testing.T) {
	ctx := context.Background()
	svc, _, _, balInv, users := newQuotaAllocationTestService(10000)

	enabled := true
	k1, err := svc.Create(ctx, 1, CreateAPIKeyRequest{Name: "Key 1", QuotaEnabled: &enabled, Quota: 500})
	require.NoError(t, err)
	require.True(t, k1.QuotaEnabled)
	require.Equal(t, StatusActive, k1.Status)
	require.InDelta(t, 500, k1.GetQuotaRemaining(), 1e-8)

	k2, err := svc.Create(ctx, 1, CreateAPIKeyRequest{Name: "Key 2", QuotaEnabled: &enabled, Quota: 2000})
	require.NoError(t, err)
	require.InDelta(t, 2000, k2.GetQuotaRemaining(), 1e-8)
	require.InDelta(t, 2500, users[1].AllocatedQuota, 1e-8)
	require.InDelta(t, 7500, users[1].UnallocatedBalance(), 1e-8)

	// 超出剩余公共余额池（7500）必须拒绝
	_, err = svc.Create(ctx, 1, CreateAPIKeyRequest{Name: "Key 3", QuotaEnabled: &enabled, Quota: 7500.01})
	require.ErrorIs(t, err, ErrInsufficientUnallocatedBalance)

	// 启用配额但初始额度为 0 时，初始状态必须为 quota_exhausted，防止穿透消费公共余额池
	kZero, err := svc.Create(ctx, 1, CreateAPIKeyRequest{Name: "Key Zero", QuotaEnabled: &enabled, Quota: 0})
	require.NoError(t, err)
	require.True(t, kZero.QuotaEnabled)
	require.Equal(t, StatusAPIKeyQuotaExhausted, kZero.Status)
	require.InDelta(t, 0, kZero.GetQuotaRemaining(), 1e-8)
	require.Len(t, balInv.userIDs, 3)
}

func TestAPIKeyService_QuotaAllocation_DynamicAdjustAndOverdraft(t *testing.T) {
	ctx := context.Background()
	// 初始充值 10000，Key1 配 500 已用 400（总余额 9600，Key1 剩 100），Key2 配 2000（公共池 7500）
	svc, repo, _, _, users := newQuotaAllocationTestService(9600)
	repo.keys[1] = &APIKey{ID: 1, UserID: 1, Key: "sk-key1", Name: "Key 1", Status: StatusActive, QuotaEnabled: true, Quota: 500, QuotaUsed: 400}
	repo.keys[2] = &APIKey{ID: 2, UserID: 1, Key: "sk-key2", Name: "Key 2", Status: StatusActive, QuotaEnabled: true, Quota: 2000, QuotaUsed: 0}
	repo.syncUserAllocated(1)
	require.InDelta(t, 7500, users[1].UnallocatedBalance(), 1e-8)

	// Key1 增加额度 1000 -> 剩余变为 1100，总额 1500，公共余额池变为 6500
	delta := 1000.0
	updated, err := svc.Update(ctx, 1, 1, UpdateAPIKeyRequest{QuotaDelta: &delta})
	require.NoError(t, err)
	require.InDelta(t, 1500, updated.Quota, 1e-8)
	require.InDelta(t, 1100, updated.GetQuotaRemaining(), 1e-8)
	require.InDelta(t, 6500, users[1].UnallocatedBalance(), 1e-8)

	// 流式轻微超支后增加额度：quota=500, used=505 -> 加 100 后 quota=605、剩余精确为 100、状态恢复 active
	repo.keys[3] = &APIKey{ID: 3, UserID: 1, Key: "sk-key3", Name: "Key 3", Status: StatusAPIKeyQuotaExhausted, QuotaEnabled: true, Quota: 500, QuotaUsed: 505}
	repo.syncUserAllocated(1)
	add100 := 100.0
	recovered, err := svc.Update(ctx, 3, 1, UpdateAPIKeyRequest{QuotaDelta: &add100})
	require.NoError(t, err)
	require.Equal(t, StatusActive, recovered.Status)
	require.InDelta(t, 605, recovered.Quota, 1e-8)
	require.InDelta(t, 100, recovered.GetQuotaRemaining(), 1e-8)
	require.InDelta(t, 6400, users[1].UnallocatedBalance(), 1e-8)
}

func TestAPIKeyService_QuotaAllocation_DecreaseDisableReactivateAndDelete(t *testing.T) {
	ctx := context.Background()
	svc, repo, _, balInv, users := newQuotaAllocationTestService(1000)
	repo.keys[1] = &APIKey{ID: 1, UserID: 1, Key: "sk-k1", Name: "Key 1", Status: StatusActive, QuotaEnabled: true, Quota: 500, QuotaUsed: 300}
	repo.keys[2] = &APIKey{ID: 2, UserID: 1, Key: "sk-k2", Name: "Key 2", Status: StatusActive, QuotaEnabled: true, Quota: 400, QuotaUsed: 100}
	repo.syncUserAllocated(1)
	require.InDelta(t, 500, users[1].UnallocatedBalance(), 1e-8)

	// 减少超过剩余（200）必须拒绝
	tooMuch := -250.0
	_, err := svc.Update(ctx, 1, 1, UpdateAPIKeyRequest{QuotaDelta: &tooMuch})
	require.ErrorIs(t, err, ErrAPIKeyQuotaDecreaseExceedsRemaining)

	// 减到剩余 0 时仍保持 quota_enabled=true 且状态落为 quota_exhausted
	drainAll := -200.0
	drained, err := svc.Update(ctx, 1, 1, UpdateAPIKeyRequest{QuotaDelta: &drainAll})
	require.NoError(t, err)
	require.True(t, drained.QuotaEnabled)
	require.Equal(t, StatusAPIKeyQuotaExhausted, drained.Status)
	require.InDelta(t, 300, drained.Quota, 1e-8)
	require.InDelta(t, 0, drained.GetQuotaRemaining(), 1e-8)
	require.InDelta(t, 700, users[1].UnallocatedBalance(), 1e-8)

	// 停用 Key 规范化 inactive -> disabled 且保留配额不释放
	inactive := "inactive"
	disabledKey, err := svc.Update(ctx, 2, 1, UpdateAPIKeyRequest{Status: &inactive})
	require.NoError(t, err)
	require.Equal(t, StatusAPIKeyDisabled, disabledKey.Status)
	require.InDelta(t, 300, disabledKey.GetQuotaRemaining(), 1e-8)
	require.InDelta(t, 700, users[1].UnallocatedBalance(), 1e-8)

	// 重新启用已耗尽 Key 必须保持 quota_exhausted
	_, err = svc.Update(ctx, 1, 1, UpdateAPIKeyRequest{Status: &inactive})
	require.NoError(t, err)
	active := StatusActive
	reenabled, err := svc.Update(ctx, 1, 1, UpdateAPIKeyRequest{Status: &active})
	require.NoError(t, err)
	require.Equal(t, StatusAPIKeyQuotaExhausted, reenabled.Status)

	// 关闭配额释放剩余额度回公共池
	disableQuota := false
	unlimited, err := svc.Update(ctx, 2, 1, UpdateAPIKeyRequest{QuotaEnabled: &disableQuota})
	require.NoError(t, err)
	require.False(t, unlimited.QuotaEnabled)
	require.InDelta(t, 0, unlimited.Quota, 1e-8)
	require.InDelta(t, 1000, users[1].UnallocatedBalance(), 1e-8)

	// 删除配额 Key 触发 auth cache（按 userID）与 balance cache 失效
	repo.keys[3] = &APIKey{ID: 3, UserID: 1, Key: "sk-k3", Name: "Key 3", Status: StatusActive, QuotaEnabled: true, Quota: 250, QuotaUsed: 50}
	repo.syncUserAllocated(1)
	require.InDelta(t, 800, users[1].UnallocatedBalance(), 1e-8)
	prevBalCalls := len(balInv.userIDs)
	prevListCalls := len(repo.listedUserID)
	require.NoError(t, svc.Delete(ctx, 3, 1))
	require.InDelta(t, 1000, users[1].UnallocatedBalance(), 1e-8)
	require.Greater(t, len(balInv.userIDs), prevBalCalls)
	require.Greater(t, len(repo.listedUserID), prevListCalls)

	// 已软删除 Key 的历史记录筛选鉴权：本人允许，他人拒绝
	require.NoError(t, svc.VerifyUserKeyHistoryAccess(ctx, 1, 3))
	require.ErrorIs(t, svc.VerifyUserKeyHistoryAccess(ctx, 2, 3), ErrInsufficientPerms)
	require.ErrorIs(t, svc.VerifyUserKeyHistoryAccess(ctx, 1, 999), ErrAPIKeyNotFound)
}

func TestCheckBillingEligibility_IsolatesQuotaKeyFromEmptySharedPool(t *testing.T) {
	// 公共余额池为 0
	cache := &balanceEligibilityCacheStub{balance: 0}
	cfg := &config.Config{}
	cfg.Billing.MinimumBalanceReserve = 0.01
	svc := NewBillingCacheService(cache, nil, nil, nil, nil, nil, cfg, nil)
	t.Cleanup(svc.Stop)

	user := &User{ID: 1, Balance: 500, AllocatedQuota: 500}

	// 未启用配额的 Key 受公共余额池为 0 拦截
	err := svc.CheckBillingEligibility(context.Background(), user, &APIKey{ID: 1, QuotaEnabled: false, Quota: 0}, nil, nil, "")
	require.ErrorIs(t, err, ErrInsufficientBalance)

	// 启用配额且有剩余额度的 Key 允许通过
	err = svc.CheckBillingEligibility(context.Background(), user, &APIKey{ID: 2, QuotaEnabled: true, Quota: 500, QuotaUsed: 100}, nil, nil, "")
	require.NoError(t, err)

	// 启用配额且额度已耗尽的 Key 返回 ErrAPIKeyQuotaExhausted
	err = svc.CheckBillingEligibility(context.Background(), user, &APIKey{ID: 3, QuotaEnabled: true, Quota: 500, QuotaUsed: 500}, nil, nil, "")
	require.ErrorIs(t, err, ErrAPIKeyQuotaExhausted)
}
