import test from 'node:test'
import assert from 'node:assert/strict'
import {
  resolveUserBalanceSummary,
  resolveKeyQuotaMetrics,
  previewQuotaAdjustment,
  maskApiKey,
  formatKeyOptionLabel,
} from './api-keys.js'

test('resolveUserBalanceSummary derives unallocated pool and honors explicit available_balance', () => {
  assert.deepEqual(resolveUserBalanceSummary({ balance: 10000, allocated_quota: 2500 }), {
    totalBalance: 10000,
    allocatedQuota: 2500,
    availableBalance: 7500,
  })
  assert.deepEqual(resolveUserBalanceSummary({ balance: 10000, allocated_quota: 2500, available_balance: 7499.5 }), {
    totalBalance: 10000,
    allocatedQuota: 2500,
    availableBalance: 7499.5,
  })
  assert.deepEqual(resolveUserBalanceSummary({ balance: 100, allocated_quota: 500 }), {
    totalBalance: 100,
    allocatedQuota: 500,
    availableBalance: 0,
  })
  assert.deepEqual(resolveUserBalanceSummary(null), {
    totalBalance: 0,
    allocatedQuota: 0,
    availableBalance: 0,
  })
})

test('resolveKeyQuotaMetrics distinguishes shared-pool keys, active quota keys, and zero-quota keys', () => {
  assert.deepEqual(resolveKeyQuotaMetrics({ quota_enabled: false, quota: 0, quota_used: 12 }), {
    hasQuota: false,
    quota: 0,
    used: 12,
    remaining: null,
    percentUsed: 0,
  })
  assert.deepEqual(resolveKeyQuotaMetrics({ quota_enabled: true, quota: 500, quota_used: 400 }), {
    hasQuota: true,
    quota: 500,
    used: 400,
    remaining: 100,
    percentUsed: 80,
  })
  assert.deepEqual(resolveKeyQuotaMetrics({ quota_enabled: true, quota: 0, quota_used: 0, quota_remaining: 0 }), {
    hasQuota: true,
    quota: 0,
    used: 0,
    remaining: 0,
    percentUsed: 100,
  })
})

test('previewQuotaAdjustment matches allocation example, overdraft recovery, and validation limits', () => {
  const key1 = { quota_enabled: true, quota: 500, quota_used: 400 }
  assert.deepEqual(previewQuotaAdjustment({ key: key1, mode: 'increase', amountInput: '1000', availableBalance: 7500 }), {
    valid: true,
    delta: 1000,
    nextKeyRemaining: 1100,
    nextPoolBalance: 6500,
    reason: '',
  })

  const overdrafted = { quota_enabled: true, quota: 500, quota_used: 505 }
  assert.deepEqual(previewQuotaAdjustment({ key: overdrafted, mode: 'increase', amountInput: 100, availableBalance: 7495 }), {
    valid: true,
    delta: 100,
    nextKeyRemaining: 100,
    nextPoolBalance: 7395,
    reason: '',
  })

  assert.equal(previewQuotaAdjustment({ key: key1, mode: 'increase', amountInput: 8000, availableBalance: 7500 }).reason, 'exceeds_pool')
  assert.deepEqual(previewQuotaAdjustment({ key: key1, mode: 'decrease', amountInput: 100, availableBalance: 7500 }), {
    valid: true,
    delta: -100,
    nextKeyRemaining: 0,
    nextPoolBalance: 7600,
    reason: '',
  })
  assert.equal(previewQuotaAdjustment({ key: key1, mode: 'decrease', amountInput: 120, availableBalance: 7500 }).reason, 'exceeds_remaining')
  assert.equal(previewQuotaAdjustment({ key: key1, mode: 'increase', amountInput: '', availableBalance: 7500 }).reason, 'invalid_amount')
  assert.equal(previewQuotaAdjustment({ key: key1, mode: 'increase', amountInput: -5, availableBalance: 7500 }).reason, 'invalid_amount')
})

test('maskApiKey and formatKeyOptionLabel handle credentials and deleted markers', () => {
  assert.equal(maskApiKey({ id: 9, key: 'sk-1234567890abcd' }), 'sk-••••••••abcd')
  assert.equal(maskApiKey({ id: 12345 }), 'yk_••••••••2345')
  assert.equal(formatKeyOptionLabel({ id: 1, name: 'Prod Key', deleted: false }), 'Prod Key')
  assert.equal(formatKeyOptionLabel({ id: 2, name: 'Old Key', deleted: true }), 'Old Key（已删除）')
  assert.equal(formatKeyOptionLabel({ id: 3, name: '', deleted: true }), '#3（已删除）')
})
