import { formatNumber, getIntlLocale, message, t as tr } from './i18n/index.js';
import { Trans } from 'react-i18next';
import { useCallback, useEffect, useState } from 'react';
import { request } from './lib.js';
import {
  maskApiKey,
  previewQuotaAdjustment,
  resolveKeyQuotaMetrics,
  resolveUserBalanceSummary
} from './api-keys.js';

const QUOTA_PRESETS = [50, 100, 500, 1000];
const PAGE_SIZE = 10;

function formatAmount(value) {
  return formatNumber(Number(value || 0), {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2
  });
}

function dateOnly(value) {
  if (!value) return '—';
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleDateString(getIntlLocale(), {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit'
  });
}

function keyStatusMeta(status) {
  switch (status) {
    case 'active':
      return { label: tr("启用"), className: 'status status-active' };
    case 'quota_exhausted':
      return { label: tr("额度已用完"), className: 'status status-exhausted' };
    case 'expired':
      return { label: tr("已过期"), className: 'status status-disabled' };
    case 'disabled':
    case 'inactive':
    default:
      return { label: tr("已停用"), className: 'status status-disabled' };
  }
}

export default function ApiKeysPage({ user, setUser }) {
  const [keys, setKeys] = useState([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [profile, setProfile] = useState(user || null);
  const [agentGroupId, setAgentGroupId] = useState(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [modalError, setModalError] = useState('');
  const [toast, setToast] = useState('');
  const [modal, setModal] = useState(null);

  // Create form state
  const [name, setName] = useState('Yingzo Agent');
  const [quotaEnabled, setQuotaEnabled] = useState(false);
  const [initialQuota, setInitialQuota] = useState('');

  // Adjust quota modal state
  const [adjustMode, setAdjustMode] = useState('increase');
  const [adjustAmount, setAdjustAmount] = useState('');

  // Edit modal state
  const [editStatus, setEditStatus] = useState('active');
  const [editQuotaEnabled, setEditQuotaEnabled] = useState(false);
  const [editInitialQuota, setEditInitialQuota] = useState('');

  const showToast = useCallback(msg => {
    setToast(msg);
    setTimeout(() => setToast(current => current === msg ? '' : current), 2600);
  }, []);

  const syncProfile = useCallback(nextProfile => {
    if (!nextProfile) return;
    setProfile(nextProfile);
    setUser?.(prev => {
      const merged = { ...(prev || {}), ...nextProfile };
      try {
        localStorage.setItem('auth_user', JSON.stringify(merged));
      } catch {/* ignore */}
      return merged;
    });
  }, [setUser]);

  const loadData = useCallback(async (targetPage = page) => {
    setLoading(true);
    setLoadError('');
    try {
      const [keyData, groupData, profileData] = await Promise.all([
        request(`/keys?page=${targetPage}&page_size=${PAGE_SIZE}`),
        request('/groups/available'),
        request('/user/profile')
      ]);
      const items = Array.isArray(keyData) ? keyData : keyData?.items || [];
      const count = Number(keyData?.total ?? items.length);
      const lastPage = Math.max(1, Math.ceil(count / PAGE_SIZE));
      if (targetPage > lastPage) {
        setPage(lastPage);
        return;
      }
      setKeys(items);
      setTotal(count);
      const groups = Array.isArray(groupData) ? groupData : groupData?.items || [];
      const agent = groups.find(g => g.kind === 'agent' && g.system_code === 'yingzo') ||
        groups.find(g => String(g.name || '').toLowerCase().includes('yingzo agent'));
      if (agent) {
        setAgentGroupId(agent.id);
      } else {
        setLoadError(message("未找到 Yingzo Agent 分组，无法创建 Key"));
      }
      if (profileData) {
        syncProfile(profileData);
      }
    } catch (err) {
      setLoadError(message("无法加载数据：{{value1}}", { value1: err.message }));
    } finally {
      setLoading(false);
    }
  }, [page, syncProfile]);

  useEffect(() => {
    loadData(page);
  }, [loadData, page]);

  const balanceSummary = resolveUserBalanceSummary(profile || user);
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  function openCreate() {
    setName('Yingzo Agent');
    setQuotaEnabled(false);
    setInitialQuota('');
    setModalError('');
    setModal({ type: 'create' });
  }

  function openAdjust(k, defaultMode = 'increase') {
    const metrics = resolveKeyQuotaMetrics(k);
    setAdjustMode(metrics.hasQuota ? defaultMode : 'increase');
    setAdjustAmount('');
    setModalError('');
    setModal({ type: 'adjust', key: k });
  }

  function openEdit(k) {
    const metrics = resolveKeyQuotaMetrics(k);
    setName(k.name || 'Yingzo Agent');
    setEditStatus(k.status === 'disabled' || k.status === 'inactive' ? 'disabled' : 'active');
    setEditQuotaEnabled(metrics.hasQuota);
    setEditInitialQuota('');
    setModalError('');
    setModal({ type: 'edit', key: k });
  }

  function openDelete(k) {
    setModalError('');
    setModal({ type: 'delete', key: k });
  }

  async function createKey() {
    const trimmed = name.trim();
    if (!trimmed) return setModalError(message("请输入 Key 名称"));
    if (!agentGroupId) return setModalError(message("未找到 Yingzo Agent 分组，无法创建 Key"));
    let quotaValue = 0;
    if (quotaEnabled) {
      const parsed = initialQuota === '' ? 0 : Number(initialQuota);
      if (!Number.isFinite(parsed) || parsed < 0) {
        return setModalError(message("请输入大于或等于 0 的有效金额"));
      }
      if (parsed > balanceSummary.availableBalance) {
        return setModalError(message("分配额度不能超过当前公共余额池"));
      }
      quotaValue = parsed;
    }
    setBusy(true);
    setModalError('');
    try {
      await request('/keys', {
        method: 'POST',
        body: JSON.stringify({
          name: trimmed,
          group_id: agentGroupId,
          quota_enabled: quotaEnabled,
          quota: quotaEnabled ? quotaValue : 0
        })
      });
      setModal(null);
      if (page !== 1) {
        setPage(1);
      } else {
        await loadData(1);
      }
      showToast(message("API Key 已创建"));
    } catch (err) {
      setModalError(err.message);
    } finally {
      setBusy(false);
    }
  }

  async function submitAdjust() {
    if (!modal?.key) return;
    const preview = previewQuotaAdjustment({
      key: modal.key,
      mode: adjustMode,
      amountInput: adjustAmount,
      availableBalance: balanceSummary.availableBalance
    });
    if (!preview.valid) {
      if (preview.reason === 'exceeds_pool') {
        return setModalError(message("增加额度不能超过当前公共余额池"));
      }
      if (preview.reason === 'exceeds_remaining') {
        return setModalError(message("减少额度不能超过该 Key 当前剩余额度"));
      }
      return setModalError(message("请输入大于 0 的有效金额"));
    }
    setBusy(true);
    setModalError('');
    try {
      await request(`/keys/${modal.key.id}`, {
        method: 'PUT',
        body: JSON.stringify({
          quota_enabled: true,
          quota_delta: preview.delta
        })
      });
      setModal(null);
      await loadData(page);
      showToast(message("额度已更新"));
    } catch (err) {
      setModalError(err.message);
    } finally {
      setBusy(false);
    }
  }

  async function submitEdit() {
    if (!modal?.key) return;
    const trimmed = name.trim();
    if (!trimmed) return setModalError(message("请输入 Key 名称"));
    const target = modal.key;
    const prevMetrics = resolveKeyQuotaMetrics(target);
    const payload = { name: trimmed };
    const wasDisabled = target.status === 'disabled' || target.status === 'inactive';
    if ((editStatus === 'disabled') !== wasDisabled) {
      payload.status = editStatus;
    }
    if (editQuotaEnabled !== prevMetrics.hasQuota) {
      payload.quota_enabled = editQuotaEnabled;
      if (editQuotaEnabled && editInitialQuota !== '') {
        const parsed = Number(editInitialQuota);
        if (!Number.isFinite(parsed) || parsed < 0) {
          return setModalError(message("请输入大于或等于 0 的有效金额"));
        }
        if (parsed > balanceSummary.availableBalance) {
          return setModalError(message("分配额度不能超过当前公共余额池"));
        }
        if (parsed > 0) {
          payload.quota_delta = parsed;
        }
      }
    }
    setBusy(true);
    setModalError('');
    try {
      await request(`/keys/${target.id}`, {
        method: 'PUT',
        body: JSON.stringify(payload)
      });
      setModal(null);
      await loadData(page);
      showToast(message("API Key 已更新"));
    } catch (err) {
      setModalError(err.message);
    } finally {
      setBusy(false);
    }
  }

  async function toggleStatus(k) {
    const isDisabled = k.status === 'disabled' || k.status === 'inactive';
    const nextStatus = isDisabled ? 'active' : 'disabled';
    setBusy(true);
    setLoadError('');
    try {
      await request(`/keys/${k.id}`, {
        method: 'PUT',
        body: JSON.stringify({ status: nextStatus })
      });
      await loadData(page);
      showToast(isDisabled ? message("API Key 已启用") : message("API Key 已停用"));
    } catch (err) {
      setLoadError(err.message);
    } finally {
      setBusy(false);
    }
  }

  async function deleteKey() {
    if (!modal?.key) return;
    setBusy(true);
    setModalError('');
    try {
      await request(`/keys/${modal.key.id}`, { method: 'DELETE' });
      setModal(null);
      await loadData(page);
      showToast(message("API Key 已删除"));
    } catch (err) {
      setModalError(err.message);
    } finally {
      setBusy(false);
    }
  }

  async function copyKey(k) {
    try {
      await navigator.clipboard.writeText(k.key);
      showToast(message("API Key 已复制"));
    } catch {
      showToast(message("复制失败，请检查浏览器权限"));
    }
  }

  const adjustTargetMetrics = modal?.type === 'adjust' ? resolveKeyQuotaMetrics(modal.key) : null;
  const adjustPreview = modal?.type === 'adjust' ? previewQuotaAdjustment({
    key: modal.key,
    mode: adjustMode,
    amountInput: adjustAmount,
    availableBalance: balanceSummary.availableBalance
  }) : null;
  const editTargetMetrics = modal?.type === 'edit' ? resolveKeyQuotaMetrics(modal.key) : null;
  const deleteTargetMetrics = modal?.type === 'delete' ? resolveKeyQuotaMetrics(modal.key) : null;

  return <>
    <div className="page-head">
      <div>
        <p className="kicker">YINGZO / WORKSPACE</p>
        <h1>{tr("API Key 管理")}</h1>
        <p className="muted">{tr("管理多个访问凭证与专属额度分配，已分配额度将占用账户余额。")}</p>
      </div>
    </div>

    <div className="stats key-balance-stats">
      <div>
        <small>{tr("公共余额池")}</small>
        <strong>¥{formatAmount(balanceSummary.availableBalance)}</strong>
        <span className="stat-hint">{tr("未启用配额的 Key 共用此池")}</span>
      </div>
      <div>
        <small>{tr("Key 已分配剩余额度")}</small>
        <strong>¥{formatAmount(balanceSummary.allocatedQuota)}</strong>
        <span className="stat-hint">{tr("已锁定在各配额 Key 中")}</span>
      </div>
      <div>
        <small>{tr("账户总余额")}</small>
        <strong>¥{formatAmount(balanceSummary.totalBalance)}</strong>
        <span className="stat-hint">{tr("公共余额池与已分配剩余之和")}</span>
      </div>
    </div>

    <div className="toolbar">
      <button className="dark" onClick={openCreate} disabled={busy}>{tr("创建 Key +")}</button>
    </div>

    {loadError && <div className="error key-page-error" role="alert">{tr(loadError)}</div>}

    <div className="panel key-table-panel">
      <div className="key-table-scroll">
        <div className="key-table">
          <div className="table-head key-head">
            <span>{tr("名称")}</span>
            <span>Key</span>
            <span>{tr("额度配置")}</span>
            <span>{tr("状态")}</span>
            <span>{tr("创建时间")}</span>
            <span>{tr("操作")}</span>
          </div>
          {loading ? <div className="empty">{tr("正在加载…")}</div> : keys.length ? keys.map(k => {
            const metrics = resolveKeyQuotaMetrics(k);
            const st = keyStatusMeta(k.status);
            const isDisabled = k.status === 'disabled' || k.status === 'inactive';
            return <div className="table-row key-row" key={k.id}>
              <span className="key-name-cell">{k.name || 'Yingzo Agent'}</span>
              <span className="key-value">
                <span className="mono key-masked">{maskApiKey(k)}</span>
                {k.key && <button className="icon-button" title={tr("复制 API Key")} onClick={() => copyKey(k)}>{tr("复制")}</button>}
              </span>
              <span className="key-quota-cell">
                {metrics.hasQuota ? <>
                  <div className="key-quota-line">
                    <strong>{tr("剩余 ¥{{value1}}", { value1: formatAmount(metrics.remaining) })}</strong>
                    <span className="key-quota-meta">{tr("总额 ¥{{value1}} · 已用 ¥{{value2}}", {
                      value1: formatAmount(metrics.quota),
                      value2: formatAmount(metrics.used)
                    })}</span>
                  </div>
                  <div className="quota-bar" aria-hidden="true">
                    <i className={metrics.remaining <= 0 ? 'exhausted' : ''} style={{ width: `${metrics.percentUsed}%` }} />
                  </div>
                </> : <span className="quota-pool-badge">{tr("共用余额池")}</span>}
              </span>
              <span className={st.className}>● {st.label}</span>
              <span>{dateOnly(k.created_at)}</span>
              <span className="actions key-actions">
                <button onClick={() => openAdjust(k, 'increase')} disabled={busy}>
                  {metrics.hasQuota ? tr("调整额度") : tr("配置额度")}
                </button>
                <button onClick={() => toggleStatus(k)} disabled={busy}>
                  {isDisabled ? tr("启用") : tr("停用")}
                </button>
                <button onClick={() => openEdit(k)} disabled={busy}>{tr("编辑")}</button>
                <button className="danger" onClick={() => openDelete(k)} disabled={busy}>{tr("删除")}</button>
              </span>
            </div>;
          }) : <div className="empty">
            <strong>{tr("还没有 API Key")}</strong>
            <p>{tr("创建一个 Key，让 Yingzo Agent 连接你的创作工作区。")}</p>
            <button className="dark" onClick={openCreate}>{tr("创建第一个 Key")}</button>
          </div>}
        </div>
      </div>

      {total > PAGE_SIZE && <div className="usage-foot key-foot">
        <span>{tr("{{value1}}共 {{value2}} 条记录", { value1: '', value2: total })}</span>
        <div className="pager">
          <button disabled={loading || busy || page <= 1} onClick={() => setPage(p => Math.max(1, p - 1))}>{tr("上一页")}</button>
          <span><Trans i18nKey="第 <0/> / <1/> 页" components={[<>{page}</>, <>{pages}</>]} /></span>
          <button disabled={loading || busy || page >= pages} onClick={() => setPage(p => Math.min(pages, p + 1))}>{tr("下一页")}</button>
        </div>
      </div>}
    </div>

    {modal && <div className="modal-backdrop" onMouseDown={e => e.target === e.currentTarget && !busy && setModal(null)}>
      <div className="modal-card key-modal-card">
        {modal.type === 'create' && <>
          <div className="modal-brand"><img className="logo" src="/assets/yingzo-logo.png" alt="Yingzo" /><span>YINGZO / WORKSPACE</span></div>
          <h2>{tr("创建 API Key")}</h2>
          <p className="muted">{tr("此 Key 将固定绑定到 Yingzo Agent 分组。")}</p>
          <label>
            {tr("Key 名称")}
            <input autoFocus value={name} onChange={e => setName(e.target.value)} onKeyDown={e => e.key === 'Enter' && createKey()} placeholder={tr("例如：我的创作工作区")} />
          </label>
          <label className="toggle-row">
            <input type="checkbox" checked={quotaEnabled} onChange={e => {
              setQuotaEnabled(e.target.checked);
              setModalError('');
            }} />
            <span>
              <strong>{tr("启用专属额度")}</strong>
              <small className="muted">{tr("开启后该 Key 仅能使用分配额度，且从公共余额池中扣除占用。")}</small>
            </span>
          </label>
          {quotaEnabled && <div className="quota-editor-box">
            <label>
              {tr("初始分配额度（元）")}
              <input
                type="number"
                min="0"
                max={balanceSummary.availableBalance}
                step="0.01"
                value={initialQuota}
                onChange={e => {
                  setInitialQuota(e.target.value);
                  setModalError('');
                }}
                placeholder={tr("输入金额，可填 0 稍后追加")}
              />
            </label>
            <div className="quota-presets">
              {QUOTA_PRESETS.map(preset => <button
                type="button"
                key={preset}
                disabled={preset > balanceSummary.availableBalance}
                className={Number(initialQuota) === preset ? 'selected' : ''}
                onClick={() => {
                  setInitialQuota(String(preset));
                  setModalError('');
                }}
              >¥{preset}</button>)}
            </div>
            <p className="quota-hint">{tr("当前可分配上限：¥{{value1}}", { value1: formatAmount(balanceSummary.availableBalance) })}</p>
          </div>}
          {modalError && <div className="error">{tr(modalError)}</div>}
          <div className="modal-actions">
            <button className="outline" onClick={() => setModal(null)} disabled={busy}>{tr("取消")}</button>
            <button className="dark" onClick={createKey} disabled={busy}>{busy ? tr("处理中…") : tr("确认创建 →")}</button>
          </div>
        </>}

        {modal.type === 'adjust' && adjustTargetMetrics && adjustPreview && <>
          <h2>{adjustTargetMetrics.hasQuota ? tr("调整 Key 额度") : tr("配置 Key 专属额度")}</h2>
          <p className="muted">{modal.key.name || 'Yingzo Agent'}</p>
          <div className="quota-current-grid">
            <div>
              <small>{tr("当前 Key 剩余额度")}</small>
              <strong>¥{formatAmount(adjustTargetMetrics.hasQuota ? adjustTargetMetrics.remaining : 0)}</strong>
            </div>
            <div>
              <small>{tr("当前公共余额池")}</small>
              <strong>¥{formatAmount(balanceSummary.availableBalance)}</strong>
            </div>
          </div>
          {adjustTargetMetrics.hasQuota && <div className="mode-switch" role="tablist">
            <button type="button" className={adjustMode === 'increase' ? 'active' : ''} onClick={() => {
              setAdjustMode('increase');
              setModalError('');
            }}>{tr("增加额度")}</button>
            <button type="button" className={adjustMode === 'decrease' ? 'active' : ''} onClick={() => {
              setAdjustMode('decrease');
              setModalError('');
            }}>{tr("减少额度")}</button>
          </div>}
          <label>
            {adjustMode === 'decrease' ? tr("减少金额（退回公共余额池）") : tr("增加金额（从公共余额池划入）")}
            <input
              autoFocus
              type="number"
              min="0.01"
              step="0.01"
              value={adjustAmount}
              onChange={e => {
                setAdjustAmount(e.target.value);
                setModalError('');
              }}
              onKeyDown={e => e.key === 'Enter' && submitAdjust()}
              placeholder={tr("输入金额")}
            />
          </label>
          <div className="quota-presets">
            {QUOTA_PRESETS.map(preset => {
              const limit = adjustMode === 'decrease' ? (adjustTargetMetrics.remaining || 0) : balanceSummary.availableBalance;
              return <button
                type="button"
                key={preset}
                disabled={preset > limit}
                className={Number(adjustAmount) === preset ? 'selected' : ''}
                onClick={() => {
                  setAdjustAmount(String(preset));
                  setModalError('');
                }}
              >{adjustMode === 'decrease' ? `-¥${preset}` : `+¥${preset}`}</button>;
            })}
            {adjustMode === 'decrease' && (adjustTargetMetrics.remaining || 0) > 0 && <button
              type="button"
              onClick={() => {
                setAdjustAmount(String(adjustTargetMetrics.remaining));
                setModalError('');
              }}
            >{tr("全部退回")}</button>}
          </div>
          <div className="quota-preview-box">
            <div>
              <span>{tr("调整后本 Key 剩余额度")}</span>
              <strong>¥{formatAmount(adjustPreview.nextKeyRemaining)}</strong>
            </div>
            <div>
              <span>{tr("调整后公共余额池")}</span>
              <strong>¥{formatAmount(adjustPreview.nextPoolBalance)}</strong>
            </div>
          </div>
          {modalError && <div className="error">{tr(modalError)}</div>}
          <div className="modal-actions">
            <button className="outline" onClick={() => setModal(null)} disabled={busy}>{tr("取消")}</button>
            <button className="dark" onClick={submitAdjust} disabled={busy}>{busy ? tr("处理中…") : tr("确认调整 →")}</button>
          </div>
        </>}

        {modal.type === 'edit' && editTargetMetrics && <>
          <h2>{tr("编辑 API Key")}</h2>
          <p className="muted">{tr("可修改名称、启用状态及专属配额开关。")}</p>
          <label>
            {tr("Key 名称")}
            <input autoFocus value={name} onChange={e => setName(e.target.value)} onKeyDown={e => e.key === 'Enter' && submitEdit()} placeholder={tr("例如：我的创作工作区")} />
          </label>
          <label>
            {tr("状态")}
            <select value={editStatus} onChange={e => setEditStatus(e.target.value)}>
              <option value="active">{tr("启用")}</option>
              <option value="disabled">{tr("已停用")}</option>
            </select>
          </label>
          {editStatus === 'disabled' && editQuotaEnabled && <p className="quota-hint">{tr("停用期间将保留已分配额度不释放；删除或关闭配额才会退回余额池。")}</p>}
          <label className="toggle-row">
            <input type="checkbox" checked={editQuotaEnabled} onChange={e => {
              setEditQuotaEnabled(e.target.checked);
              setModalError('');
            }} />
            <span>
              <strong>{tr("启用专属额度")}</strong>
              <small className="muted">{tr("关闭后该 Key 将恢复共用公共余额池。")}</small>
            </span>
          </label>
          {editTargetMetrics.hasQuota && !editQuotaEnabled && editTargetMetrics.remaining > 0 && (
            <div className="quota-notice">
              {tr("关闭配额后，该 Key 当前剩余的 ¥{{value1}} 额度将自动退回公共余额池。", { value1: formatAmount(editTargetMetrics.remaining) })}
            </div>
          )}
          {!editTargetMetrics.hasQuota && editQuotaEnabled && <div className="quota-editor-box">
            <label>
              {tr("初始分配额度（元）")}
              <input
                type="number"
                min="0"
                max={balanceSummary.availableBalance}
                step="0.01"
                value={editInitialQuota}
                onChange={e => {
                  setEditInitialQuota(e.target.value);
                  setModalError('');
                }}
                placeholder={tr("输入金额，可填 0 稍后追加")}
              />
            </label>
            <p className="quota-hint">{tr("当前可分配上限：¥{{value1}}", { value1: formatAmount(balanceSummary.availableBalance) })}</p>
          </div>}
          {modalError && <div className="error">{tr(modalError)}</div>}
          <div className="modal-actions">
            <button className="outline" onClick={() => setModal(null)} disabled={busy}>{tr("取消")}</button>
            <button className="dark" onClick={submitEdit} disabled={busy}>{busy ? tr("处理中…") : tr("保存 →")}</button>
          </div>
        </>}

        {modal.type === 'delete' && deleteTargetMetrics && <>
          <h2>{tr("确认删除 API Key？")}</h2>
          <p className="muted"><Trans i18nKey="删除“<0/>”后将无法恢复，也无法再使用它访问工作区。" components={[<>{modal.key.name || 'Yingzo Agent'}</>]} /></p>
          {deleteTargetMetrics.hasQuota && deleteTargetMetrics.remaining > 0 && (
            <div className="quota-notice">
              {tr("删除后，该 Key 剩余未使用的 ¥{{value1}} 额度将自动退回公共余额池。", { value1: formatAmount(deleteTargetMetrics.remaining) })}
            </div>
          )}
          {modalError && <div className="error">{tr(modalError)}</div>}
          <div className="modal-actions">
            <button className="outline" onClick={() => setModal(null)} disabled={busy}>{tr("取消")}</button>
            <button className="dark danger-button" onClick={deleteKey} disabled={busy}>{busy ? tr("删除中…") : tr("确认删除")}</button>
          </div>
        </>}
      </div>
    </div>}

    {toast && <div className="toast" onClick={() => setToast('')}>{tr(toast)}</div>}
  </>;
}
