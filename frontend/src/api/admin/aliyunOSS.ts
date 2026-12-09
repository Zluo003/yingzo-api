import { apiClient } from '../client'

export interface AliyunOSSConfig {
  schema_version?: number
  region: string
  bucket: string
  access_key_id: string
  access_key_secret?: string
  endpoint: string
  accelerate_endpoint: string
  presign_expiry_minutes: number
}

export interface AliyunOSSSettingsView extends AliyunOSSConfig {
  configured: boolean
  access_key_secret_configured: boolean
  effective_endpoint: string
  effective_accelerate_endpoint: string
}

export interface AliyunOSSTestInput extends AliyunOSSConfig {
  test_accelerate: boolean
}

export interface AliyunOSSTestCheck {
  ok: boolean
  endpoint: string
  latency_ms: number
  message: string
}

export interface AliyunOSSTestResult {
  ok: boolean
  message: string
  standard: AliyunOSSTestCheck
  accelerate?: AliyunOSSTestCheck
  transfer_acceleration_enabled?: boolean
}

export async function getSettings(): Promise<AliyunOSSSettingsView> {
  const { data } = await apiClient.get<AliyunOSSSettingsView>('/admin/aliyun-oss/settings')
  return data
}

export async function updateSettings(config: AliyunOSSConfig): Promise<AliyunOSSSettingsView> {
  const { data } = await apiClient.put<AliyunOSSSettingsView>('/admin/aliyun-oss/settings', config)
  return data
}

export async function testSettings(input: AliyunOSSTestInput): Promise<AliyunOSSTestResult> {
  const { data } = await apiClient.post<AliyunOSSTestResult>('/admin/aliyun-oss/test', input)
  return data
}

export const aliyunOSSAPI = {
  getSettings,
  updateSettings,
  testSettings,
}

export default aliyunOSSAPI
