/**
 * Admin Model Promotions API
 * Time-bounded promotional discounts for specific users and Yingzo Agent models.
 */
import { apiClient } from '../client'
import type { AgentGroupModel, AgentMediaType } from './agentModels'
import type { VideoChannel } from './videoChannels'

export type PromotionDiscountMode = 'ratio' | 'fixed_price'
export type PromotionStatus = 'active' | 'scheduled' | 'expired' | 'disabled'

export interface ModelPromotionUserSummary {
  id: number
  email: string
  username: string
  status: string
}

export interface ModelPromotionTierRule {
  id?: number
  promotion_model_id?: number
  video_channel_id: string
  resolution: string
  discount_mode: PromotionDiscountMode
  discount_value: number
}

export interface ModelPromotionModelRule {
  id?: number
  promotion_id?: number
  platform: string
  model_code: string
  media_type: AgentMediaType
  default_discount_ratio?: number | null
  input_image_discount_mode?: PromotionDiscountMode | null
  input_image_discount_value?: number | null
  tiers: ModelPromotionTierRule[]
}

export interface ModelPromotion {
  id: number
  name: string
  notes: string
  enabled: boolean
  status: PromotionStatus
  starts_at: string
  ends_at: string
  created_by?: number | null
  created_at: string
  updated_at: string
  user_ids: number[]
  users: ModelPromotionUserSummary[]
  models: ModelPromotionModelRule[]
}

export interface ModelPromotionStats {
  total: number
  active: number
  scheduled: number
  expired: number
  disabled: number
}

export interface ModelPromotionListResult {
  items: ModelPromotion[]
  total: number
  page: number
  page_size: number
  stats: ModelPromotionStats
}

export interface ModelPromotionPublicPrice {
  video_channel_id?: string
  video_channel_name?: string
  unit: string
  resolution?: string
  unit_price?: number
  input_price?: number
  output_price?: number
  cache_read_price?: number
  cache_write_price?: number
  cache_write_1h_price?: number
}

export interface ModelPromotionCatalogItem extends AgentGroupModel {
  public_prices: ModelPromotionPublicPrice[]
}

export interface ModelPromotionCatalog {
  group_id: number
  group_name: string
  currency: string
  as_of: string
  video_channels: VideoChannel[]
  models: ModelPromotionCatalogItem[]
}

export interface ResolvePromotionUsersResult {
  matched: ModelPromotionUserSummary[]
  unmatched: string[]
}

export interface SaveModelPromotionPayload {
  name: string
  notes: string
  enabled: boolean
  starts_at: string
  ends_at: string
  user_ids: number[]
  models: ModelPromotionModelRule[]
}

export interface ListModelPromotionsParams {
  page?: number
  page_size?: number
  search?: string
  status?: PromotionStatus | ''
  user_id?: number
  model_code?: string
}

export async function list(params: ListModelPromotionsParams = {}): Promise<ModelPromotionListResult> {
  const { data } = await apiClient.get<ModelPromotionListResult>('/admin/model-promotions', { params })
  return data
}

export async function getCatalog(): Promise<ModelPromotionCatalog> {
  const { data } = await apiClient.get<ModelPromotionCatalog>('/admin/model-promotions/catalog')
  return data
}

export async function resolveUsers(identifiers: string[]): Promise<ResolvePromotionUsersResult> {
  const { data } = await apiClient.post<ResolvePromotionUsersResult>('/admin/model-promotions/resolve-users', {
    identifiers
  })
  return data
}

export async function getById(id: number): Promise<ModelPromotion> {
  const { data } = await apiClient.get<ModelPromotion>(`/admin/model-promotions/${id}`)
  return data
}

export async function create(payload: SaveModelPromotionPayload): Promise<ModelPromotion> {
  const { data } = await apiClient.post<ModelPromotion>('/admin/model-promotions', payload)
  return data
}

export async function update(id: number, payload: SaveModelPromotionPayload): Promise<ModelPromotion> {
  const { data } = await apiClient.put<ModelPromotion>(`/admin/model-promotions/${id}`, payload)
  return data
}

export async function setEnabled(id: number, enabled: boolean): Promise<ModelPromotion> {
  const { data } = await apiClient.patch<ModelPromotion>(`/admin/model-promotions/${id}/enabled`, { enabled })
  return data
}

export async function remove(id: number): Promise<{ deleted: boolean }> {
  const { data } = await apiClient.delete<{ deleted: boolean }>(`/admin/model-promotions/${id}`)
  return data
}

export const modelPromotionsAPI = {
  list,
  getCatalog,
  resolveUsers,
  getById,
  create,
  update,
  setEnabled,
  remove
}

export default modelPromotionsAPI
