import { t as tr } from './i18n/index.js';

function roundQuota(value) {
  const num = Number(value);
  if (!Number.isFinite(num)) return 0;
  const rounded = Math.round(num * 1e8) / 1e8;
  return Object.is(rounded, -0) ? 0 : rounded;
}

export function resolveUserBalanceSummary(user) {
  const rawTotal = Number(user?.balance ?? 0);
  const totalBalance = Number.isFinite(rawTotal) ? roundQuota(rawTotal) : 0;
  const rawAllocated = Number(user?.allocated_quota ?? 0);
  const allocatedQuota = Number.isFinite(rawAllocated) ? Math.max(0, roundQuota(rawAllocated)) : 0;
  const hasExplicitAvailable = user?.available_balance !== null && user?.available_balance !== undefined && user?.available_balance !== '';
  const rawAvailable = hasExplicitAvailable ? Number(user.available_balance) : totalBalance - allocatedQuota;
  const availableBalance = Number.isFinite(rawAvailable) ? Math.max(0, roundQuota(rawAvailable)) : 0;
  return {
    totalBalance,
    allocatedQuota,
    availableBalance
  };
}

export function resolveKeyQuotaMetrics(key) {
  const rawQuota = Number(key?.quota ?? 0);
  const quota = Number.isFinite(rawQuota) ? Math.max(0, roundQuota(rawQuota)) : 0;
  const rawUsed = Number(key?.quota_used ?? 0);
  const used = Number.isFinite(rawUsed) ? Math.max(0, roundQuota(rawUsed)) : 0;
  const hasQuota = Boolean(key?.quota_enabled || quota > 0);
  if (!hasQuota) {
    return {
      hasQuota: false,
      quota: 0,
      used,
      remaining: null,
      percentUsed: 0
    };
  }
  const hasExplicitRemaining = key?.quota_remaining !== null && key?.quota_remaining !== undefined && key?.quota_remaining !== '';
  const rawRemaining = hasExplicitRemaining ? Number(key.quota_remaining) : quota - used;
  const remaining = Number.isFinite(rawRemaining) ? Math.max(0, roundQuota(rawRemaining)) : 0;
  const percentUsed = quota > 0 ? Math.max(0, Math.min(100, used / quota * 100)) : 100;
  return {
    hasQuota: true,
    quota,
    used,
    remaining,
    percentUsed
  };
}

export function previewQuotaAdjustment({
  key,
  mode = 'increase',
  amountInput,
  availableBalance = 0
}) {
  const metrics = resolveKeyQuotaMetrics(key);
  const currentRemaining = metrics.hasQuota ? metrics.remaining : 0;
  const rawPool = Number(availableBalance);
  const pool = Number.isFinite(rawPool) ? Math.max(0, roundQuota(rawPool)) : 0;
  const parsed = typeof amountInput === 'string' && amountInput.trim() === '' ? NaN : Number(amountInput);
  const amount = roundQuota(parsed);
  if (!Number.isFinite(parsed) || parsed <= 0 || amount <= 0) {
    return {
      valid: false,
      delta: 0,
      nextKeyRemaining: currentRemaining,
      nextPoolBalance: pool,
      reason: 'invalid_amount'
    };
  }
  if (mode === 'decrease') {
    if (amount > currentRemaining) {
      return {
        valid: false,
        delta: -amount,
        nextKeyRemaining: currentRemaining,
        nextPoolBalance: pool,
        reason: 'exceeds_remaining'
      };
    }
    return {
      valid: true,
      delta: -amount,
      nextKeyRemaining: roundQuota(Math.max(0, currentRemaining - amount)),
      nextPoolBalance: roundQuota(pool + amount),
      reason: ''
    };
  }
  if (amount > pool) {
    return {
      valid: false,
      delta: amount,
      nextKeyRemaining: currentRemaining,
      nextPoolBalance: pool,
      reason: 'exceeds_pool'
    };
  }
  return {
    valid: true,
    delta: amount,
    nextKeyRemaining: roundQuota(currentRemaining + amount),
    nextPoolBalance: roundQuota(Math.max(0, pool - amount)),
    reason: ''
  };
}

export function maskApiKey(key) {
  const raw = String(key?.key || '').trim();
  if (raw.length >= 8) {
    const prefixMatch = raw.match(/^[a-zA-Z0-9]+[-_]/);
    const prefix = prefixMatch && prefixMatch[0].length <= 6 ? prefixMatch[0] : raw.slice(0, 3);
    return `${prefix}••••••••${raw.slice(-4)}`;
  }
  return `yk_••••••••${String(key?.id ?? '').slice(-4)}`;
}

export function formatKeyOptionLabel(option) {
  const baseName = String(option?.name || '').trim() || (option?.id ? `#${option.id}` : 'Yingzo Agent');
  if (option?.deleted) {
    return tr("{{value1}}（已删除）", {
      value1: baseName
    });
  }
  return baseName;
}
