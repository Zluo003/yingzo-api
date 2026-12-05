import type {
  ModelPromotion,
  ModelPromotionCatalogItem,
  ModelPromotionModelRule,
  ModelPromotionTierRule,
  ModelPromotionUserSummary,
  PromotionDiscountMode,
  SaveModelPromotionPayload
} from '@/api/admin/modelPromotions'
import type { AgentMediaType } from '@/api/admin/agentModels'
import type { VideoChannel } from '@/api/admin/videoChannels'
import { isSeedreamModel, SEEDREAM_55_MODEL } from '@/components/account/seedream'
import { MIDJOURNEY_MODEL, MIDJOURNEY_PRICE_TIERS } from '@/components/account/midjourney'
import { isMiMoSpeechModel } from '@/components/account/speech'
import { SUNO_BILLING_TIERS } from '@/components/account/suno'
import { VIDEO_MODEL_RESOLUTIONS } from '@/views/admin/videoModelResolutions'

export type PromotionStepKey = 'users' | 'models' | 'discounts' | 'schedule'
export type InputImageDiscountChoice = 'none' | 'follow' | 'custom'

export interface TierDraft {
  video_channel_id: string
  resolution: string // display resolution (e.g. '1.5K' for Seedream 1K)
  stored_resolution: string // backend canonical resolution (e.g. '1K' for Seedream)
  billing_unit: 'second' | 'request' | 'image'
  public_price: number | null
  enabled: boolean
  discount_mode: PromotionDiscountMode
  discount_value: string
}

export interface ChannelGroupDraft {
  id: string
  name: string
  billing_unit: 'second' | 'request'
  available: boolean
  tiers: TierDraft[]
}

export interface ModelRuleDraft {
  key: string
  platform: string
  model_code: string
  media_type: AgentMediaType
  /** Media models (image/audio) toggle between uniform ratio and per-tier configuration. */
  granularity: 'uniform' | 'per_tier'
  default_discount_ratio: string
  input_image_choice: InputImageDiscountChoice
  input_image_mode: PromotionDiscountMode
  input_image_value: string
  tiers: TierDraft[]
}

export interface PromotionEditorDraft {
  id: number | null
  name: string
  notes: string
  enabled: boolean
  starts_at_local: string
  ends_at_local: string
  users: ModelPromotionUserSummary[]
  models: ModelRuleDraft[]
}

export function modelKey(platform: string, modelCode: string): string {
  const norm = platform.trim().toLowerCase() === 'seedance' ? 'video' : platform.trim().toLowerCase()
  return `${norm}:${modelCode.trim()}`
}

export function isTokenPricedModel(mediaType: AgentMediaType, modelCode: string): boolean {
  return mediaType === 'text' || isMiMoSpeechModel(modelCode)
}

export function isSeedanceVideoModel(mediaType: AgentMediaType, modelCode: string): boolean {
  return mediaType === 'video' && modelCode.trim().toLowerCase().startsWith('seedance-')
}

export function supportsReferenceImagePricing(mediaType: AgentMediaType, modelCode: string): boolean {
  return (
    (mediaType === 'video' && (modelCode === 'minimax-h3' || modelCode === 'minimax-h3-max')) ||
    (mediaType === 'image' && isSeedreamModel(modelCode))
  )
}

export function defaultFreeReferenceImages(modelCode: string): number {
  if (modelCode === SEEDREAM_55_MODEL) return 0
  if (isSeedreamModel(modelCode)) return 1
  if (modelCode === 'minimax-h3') return 5
  return 2
}

export function displayResolution(modelCode: string, stored: string): string {
  return isSeedreamModel(modelCode) && stored === '1K' ? '1.5K' : stored
}

export function canonicalResolution(modelCode: string, displayed: string): string {
  return isSeedreamModel(modelCode) && displayed === '1.5K' ? '1K' : displayed
}

export function knownResolutionsForModel(mediaType: AgentMediaType, modelCode: string): string[] {
  if (isTokenPricedModel(mediaType, modelCode)) return []
  if (mediaType === 'audio') return [...SUNO_BILLING_TIERS]
  if (mediaType === 'image') {
    if (modelCode === MIDJOURNEY_MODEL) return [...MIDJOURNEY_PRICE_TIERS]
    if (isSeedreamModel(modelCode)) return ['1K', '2K']
    return ['1K', '2K', '4K']
  }
  const spec = VIDEO_MODEL_RESOLUTIONS.find((entry) => entry.model === modelCode)
  return spec ? [...spec.resolutions] : ['480p', '720p', '1080p']
}

export function buildTierDrafts(
  catalogItem: ModelPromotionCatalogItem | undefined,
  allChannels: VideoChannel[],
  mediaType: AgentMediaType,
  modelCode: string,
  existingTiers: ModelPromotionTierRule[] = []
): TierDraft[] {
  if (isTokenPricedModel(mediaType, modelCode)) return []

  const existingMap = new Map<string, ModelPromotionTierRule>()
  for (const tier of existingTiers) {
    const canon = canonicalResolution(modelCode, tier.resolution)
    existingMap.set(`${tier.video_channel_id || ''}\0${canon}`, tier)
  }

  const out: TierDraft[] = []
  const seen = new Set<string>()
  const addRow = (
    channelId: string,
    storedRes: string,
    unit: 'second' | 'request' | 'image',
    publicPrice: number | null
  ) => {
    const key = `${channelId}\0${storedRes}`
    if (seen.has(key)) return
    seen.add(key)
    const matched = existingMap.get(key)
    out.push({
      video_channel_id: channelId,
      resolution: displayResolution(modelCode, storedRes),
      stored_resolution: storedRes,
      billing_unit: unit,
      public_price: publicPrice,
      enabled: Boolean(matched),
      discount_mode: matched?.discount_mode ?? 'ratio',
      discount_value: matched ? String(matched.discount_value) : '0.8'
    })
  }

  if (isSeedanceVideoModel(mediaType, modelCode)) {
    const channels = catalogItem?.video_channels?.length
      ? catalogItem.video_channels
      : allChannels.length
        ? allChannels
        : [{ id: '', name: '', enabled: true, available: true }]
    const knownRes = knownResolutionsForModel(mediaType, modelCode)

    const channelIds = new Set<string>()
    for (const ch of channels) channelIds.add(ch.id || '')
    for (const p of catalogItem?.prices ?? []) channelIds.add(p.video_channel_id || '')
    for (const t of existingTiers) channelIds.add(t.video_channel_id || '')

    for (const chId of channelIds) {
      const chPrices = (catalogItem?.prices ?? []).filter((p) => (p.video_channel_id || '') === chId)
      const chUnit: 'second' | 'request' =
        chPrices.find((p) => p.billing_unit === 'request')?.billing_unit === 'request' ? 'request' : 'second'
      const priceByRes = new Map<string, number>()
      for (const p of chPrices) {
        if (p.enabled !== false && Number.isFinite(p.unit_price)) {
          priceByRes.set(p.resolution, p.unit_price)
        }
      }
      const resList = new Set<string>(knownRes)
      for (const p of chPrices) resList.add(p.resolution)
      for (const t of existingTiers) {
        if ((t.video_channel_id || '') === chId) resList.add(canonicalResolution(modelCode, t.resolution))
      }
      for (const res of resList) {
        const pub = priceByRes.has(res) ? (priceByRes.get(res) as number) : null
        addRow(chId, res, chUnit, pub)
      }
    }
    return out
  }

  const defaultUnit: 'second' | 'request' | 'image' =
    mediaType === 'video'
      ? 'second'
      : mediaType === 'audio' || modelCode === MIDJOURNEY_MODEL
        ? 'request'
        : 'image'
  const priceByRes = new Map<string, { price: number; unit: 'second' | 'request' | 'image' }>()
  for (const p of catalogItem?.prices ?? []) {
    if ((p.video_channel_id || '') !== '') continue
    if (p.enabled !== false && Number.isFinite(p.unit_price)) {
      priceByRes.set(canonicalResolution(modelCode, p.resolution), {
        price: p.unit_price,
        unit: p.billing_unit ?? defaultUnit
      })
    }
  }
  const resList = new Set<string>(knownResolutionsForModel(mediaType, modelCode))
  for (const r of priceByRes.keys()) resList.add(r)
  for (const t of existingTiers) resList.add(canonicalResolution(modelCode, t.resolution))

  for (const res of resList) {
    const info = priceByRes.get(res)
    addRow('', res, info?.unit ?? defaultUnit, info ? info.price : null)
  }
  return out
}

export function createModelRuleDraft(
  catalogItem: ModelPromotionCatalogItem,
  allChannels: VideoChannel[]
): ModelRuleDraft {
  const isVideo = catalogItem.media_type === 'video'
  const isToken = isTokenPricedModel(catalogItem.media_type, catalogItem.model_code)
  const supportsRef = supportsReferenceImagePricing(catalogItem.media_type, catalogItem.model_code)
  const tiers = buildTierDrafts(catalogItem, allChannels, catalogItem.media_type, catalogItem.model_code)
  return {
    key: modelKey(catalogItem.platform, catalogItem.model_code),
    platform: catalogItem.platform,
    model_code: catalogItem.model_code,
    media_type: catalogItem.media_type,
    granularity: isVideo ? 'per_tier' : 'uniform',
    default_discount_ratio: isVideo ? '' : isToken ? '0.8' : '0.8',
    input_image_choice: supportsRef && !isVideo ? 'follow' : 'none',
    input_image_mode: 'ratio',
    input_image_value: '0.8',
    tiers
  }
}

export function createDraftFromPromotion(
  promo: ModelPromotion,
  catalogMap: Map<string, ModelPromotionCatalogItem>,
  allChannels: VideoChannel[],
  asClone = false,
  cloneSuffix = ' (Copy)'
): PromotionEditorDraft {
  const models: ModelRuleDraft[] = promo.models.map((rule) => {
    const k = modelKey(rule.platform, rule.model_code)
    const catalogItem = catalogMap.get(k)
    const isVideo = rule.media_type === 'video'
    const isToken = isTokenPricedModel(rule.media_type, rule.model_code)
    const hasTiers = (rule.tiers?.length ?? 0) > 0
    let inputChoice: InputImageDiscountChoice = 'none'
    if (rule.input_image_discount_mode && rule.input_image_discount_value != null) {
      inputChoice = 'custom'
    } else if (supportsReferenceImagePricing(rule.media_type, rule.model_code) && rule.default_discount_ratio != null) {
      inputChoice = 'follow'
    }
    return {
      key: k,
      platform: rule.platform,
      model_code: rule.model_code,
      media_type: rule.media_type,
      granularity: isToken ? 'uniform' : isVideo || hasTiers ? 'per_tier' : 'uniform',
      default_discount_ratio: rule.default_discount_ratio != null ? String(rule.default_discount_ratio) : '',
      input_image_choice: inputChoice,
      input_image_mode: rule.input_image_discount_mode ?? 'ratio',
      input_image_value: rule.input_image_discount_value != null ? String(rule.input_image_discount_value) : '0.8',
      tiers: buildTierDrafts(catalogItem, allChannels, rule.media_type, rule.model_code, rule.tiers ?? [])
    }
  })

  const starts = asClone ? new Date() : new Date(promo.starts_at)
  const ends = asClone ? new Date(starts.getTime() + 7 * 24 * 60 * 60 * 1000) : new Date(promo.ends_at)
  const users: ModelPromotionUserSummary[] =
    promo.users?.length > 0
      ? promo.users.map((u) => ({ ...u }))
      : promo.user_ids.map((id) => ({ id, email: '', username: '', status: 'active' }))

  return {
    id: asClone ? null : promo.id,
    name: asClone ? `${promo.name}${cloneSuffix}`.slice(0, 120) : promo.name,
    notes: promo.notes ?? '',
    enabled: asClone ? false : promo.enabled,
    starts_at_local: toDatetimeLocalValue(starts),
    ends_at_local: toDatetimeLocalValue(ends),
    users,
    models
  }
}

export function createEmptyDraft(): PromotionEditorDraft {
  const start = new Date()
  start.setSeconds(0, 0)
  const end = new Date(start.getTime() + 7 * 24 * 60 * 60 * 1000)
  return {
    id: null,
    name: '',
    notes: '',
    enabled: true,
    starts_at_local: toDatetimeLocalValue(start),
    ends_at_local: toDatetimeLocalValue(end),
    users: [],
    models: []
  }
}

export function toDatetimeLocalValue(date: Date): string {
  if (Number.isNaN(date.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

export function parseFiniteNumber(raw: string): number | null {
  const trimmed = String(raw ?? '').trim()
  if (!trimmed) return null
  const num = Number(trimmed)
  return Number.isFinite(num) ? num : null
}

export function computeEffectivePrice(
  publicPrice: number | null,
  mode: PromotionDiscountMode,
  rawValue: string
): { effective: number | null; exceedsPublic: boolean } {
  const val = parseFiniteNumber(rawValue)
  if (val === null || val < 0) return { effective: null, exceedsPublic: false }
  if (mode === 'ratio') {
    if (val > 1) return { effective: null, exceedsPublic: false }
    if (publicPrice === null) return { effective: null, exceedsPublic: false }
    const eff = roundPrice(publicPrice * val)
    return { effective: eff, exceedsPublic: false }
  }
  const fixed = roundPrice(val)
  if (publicPrice !== null && fixed > publicPrice) {
    return { effective: publicPrice, exceedsPublic: true }
  }
  return { effective: fixed, exceedsPublic: false }
}

export function roundPrice(value: number): number {
  return Math.round((value + Number.EPSILON) * 1e8) / 1e8
}

export function formatYuan(value: number | null | undefined): string {
  if (value === null || value === undefined || !Number.isFinite(value)) return '—'
  if (value === 0) return '¥0'
  if (value < 0.0001) return `¥${value.toPrecision(4)}`
  return `¥${Number(value.toFixed(6))}`
}

export function formatRatioFold(ratio: number, locale: string): string {
  if (ratio === 0) return '0'
  if (locale.startsWith('zh')) {
    const fold = Number((ratio * 10).toFixed(2))
    return String(fold)
  }
  return String(Number(ratio.toFixed(4)))
}

export interface BuildPayloadError {
  step: PromotionStepKey
  key: string
  params?: Record<string, string>
}

export function buildSavePayload(
  draft: PromotionEditorDraft
): { payload?: SaveModelPromotionPayload; error?: BuildPayloadError } {
  const name = draft.name.trim()
  if (!name) {
    return { error: { step: 'users', key: 'modelPromotions.validation.nameRequired' } }
  }
  if (draft.users.length === 0) {
    return { error: { step: 'users', key: 'modelPromotions.validation.usersRequired' } }
  }
  if (draft.models.length === 0) {
    return { error: { step: 'models', key: 'modelPromotions.validation.modelsRequired' } }
  }

  const models: ModelPromotionModelRule[] = []
  for (const m of draft.models) {
    const isToken = isTokenPricedModel(m.media_type, m.model_code)
    const defaultRatio = parseFiniteNumber(m.default_discount_ratio)

    if (isToken) {
      if (defaultRatio === null || defaultRatio < 0 || defaultRatio > 1) {
        return {
          error: {
            step: 'discounts',
            key: 'modelPromotions.validation.invalidRatio',
            params: { model: m.model_code }
          }
        }
      }
      models.push({
        platform: m.platform,
        model_code: m.model_code,
        media_type: m.media_type,
        default_discount_ratio: defaultRatio,
        tiers: []
      })
      continue
    }

    if (m.default_discount_ratio.trim() !== '' && (defaultRatio === null || defaultRatio < 0 || defaultRatio > 1)) {
      return {
        error: {
          step: 'discounts',
          key: 'modelPromotions.validation.invalidRatio',
          params: { model: m.model_code }
        }
      }
    }

    const tiers: ModelPromotionTierRule[] = []
    if (m.granularity === 'per_tier') {
      for (const tier of m.tiers) {
        if (!tier.enabled) continue
        const val = parseFiniteNumber(tier.discount_value)
        const invalid =
          val === null ||
          val < 0 ||
          (tier.discount_mode === 'ratio' && val > 1)
        if (invalid) {
          return {
            error: {
              step: 'discounts',
              key: 'modelPromotions.validation.invalidTierValue',
              params: { model: m.model_code, tier: tier.resolution }
            }
          }
        }
        tiers.push({
          video_channel_id: tier.video_channel_id || '',
          resolution: tier.stored_resolution,
          discount_mode: tier.discount_mode,
          discount_value: val
        })
      }
    }

    let inputMode: PromotionDiscountMode | null = null
    let inputVal: number | null = null
    if (supportsReferenceImagePricing(m.media_type, m.model_code) && m.input_image_choice === 'custom') {
      const val = parseFiniteNumber(m.input_image_value)
      const invalid = val === null || val < 0 || (m.input_image_mode === 'ratio' && val > 1)
      if (invalid) {
        return {
          error: {
            step: 'discounts',
            key: 'modelPromotions.validation.invalidInputImageValue',
            params: { model: m.model_code }
          }
        }
      }
      inputMode = m.input_image_mode
      inputVal = val
    }

    const effectiveDefaultRatio =
      m.granularity === 'uniform' ? defaultRatio : m.default_discount_ratio.trim() === '' ? null : defaultRatio

    if (effectiveDefaultRatio === null && tiers.length === 0 && inputMode === null) {
      return {
        error: {
          step: 'discounts',
          key: 'modelPromotions.validation.modelDiscountRequired',
          params: { model: m.model_code }
        }
      }
    }

    models.push({
      platform: m.platform,
      model_code: m.model_code,
      media_type: m.media_type,
      default_discount_ratio: effectiveDefaultRatio,
      input_image_discount_mode: inputMode,
      input_image_discount_value: inputVal,
      tiers
    })
  }

  if (!draft.starts_at_local || !draft.ends_at_local) {
    return { error: { step: 'schedule', key: 'modelPromotions.validation.windowRequired' } }
  }
  const starts = new Date(draft.starts_at_local)
  const ends = new Date(draft.ends_at_local)
  if (Number.isNaN(starts.getTime()) || Number.isNaN(ends.getTime())) {
    return { error: { step: 'schedule', key: 'modelPromotions.validation.windowRequired' } }
  }
  if (ends.getTime() <= starts.getTime()) {
    return { error: { step: 'schedule', key: 'modelPromotions.validation.windowOrder' } }
  }

  return {
    payload: {
      name,
      notes: draft.notes.trim(),
      enabled: draft.enabled,
      starts_at: starts.toISOString(),
      ends_at: ends.toISOString(),
      user_ids: draft.users.map((u) => u.id),
      models
    }
  }
}
