import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import SeedreamAccountModal from '../SeedreamAccountModal.vue'
import type { Account, AdminGroup } from '@/types'
const { create, update } = vi.hoisted(() => ({ create: vi.fn(), update: vi.fn() }))
vi.mock('@/api', () => ({ adminAPI: { accounts: { create, update } } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (s: string) => s }) }))
const groups = [{ id: 7, name: 'Agent', platform: 'openai', kind: 'agent' }] as AdminGroup[]
function panel(account?: Account) {
  return mount(SeedreamAccountModal, { props: { show: true, groups, proxies: [], account }, global: { stubs: { BaseDialog: { template: '<div><slot/><slot name="footer"/></div>' } } } })
}
describe('Seedream account panel', () => {
  beforeEach(() => { vi.clearAllMocks(); create.mockResolvedValue({ id: 1 }); update.mockResolvedValue({ id: 1 }) })
  it('creates a restricted image account from the dedicated panel', async () => {
    const w = panel()
    await w.get('[data-testid="seedream-name"]').setValue('MJ account')
    await w.get('[data-testid="seedream-api-key"]').setValue('new-secret')
    await w.get('form').trigger('submit'); await flushPromises()
    expect(create).toHaveBeenCalledWith(expect.objectContaining({ platform: 'openai', type: 'apikey', group_ids: [7], credentials: { api_key: 'new-secret', base_url: 'https://api.apimart.ai', model_mapping: { 'seedream-5-0-pro': 'seedream-5-0-pro', 'seedream-5-0-flash': 'seedream-5-0-flash', 'seedream-5-5': 'seedream-5-5' } }, extra: { image_account: true, image_provider: 'apimart_seedream' } }))
    expect(w.emitted('created')?.[0]).toEqual([{ imageModels: ['seedream-5-0-pro', 'seedream-5-0-flash', 'seedream-5-5'] }])
  })
  it('creates a MaiToken Seedream account with dotted model mapping and MaiToken base URL', async () => {
    const w = panel()
    await w.get('[data-testid="seedream-provider"]').setValue('maitoken_seedream')
    await flushPromises()
    expect((w.get('[data-testid="seedream-base-url"]').element as HTMLInputElement).value).toBe('https://api.mai-token.com')
    await w.get('[data-testid="seedream-name"]').setValue('MaiToken Seedream')
    await w.get('[data-testid="seedream-api-key"]').setValue('sk-mai-secret')
    await w.get('form').trigger('submit'); await flushPromises()
    expect(create).toHaveBeenCalledWith(expect.objectContaining({
      platform: 'openai',
      type: 'apikey',
      group_ids: [7],
      credentials: {
        api_key: 'sk-mai-secret',
        base_url: 'https://api.mai-token.com',
        model_mapping: { 'seedream-5-0-pro': 'seedream-5.0-pro', 'seedream-5-0-flash': 'seedream-5.0-flash', 'seedream-5-5': 'seedream-5.5' },
      },
      extra: { image_account: true, image_provider: 'maitoken_seedream' },
    }))
  })
  it('keeps the stored secret and provider when editing without a replacement', async () => {
    const w = panel({ id: 3, name: 'Existing MJ', group_ids: [7], credentials: { api_key: '***', base_url: 'https://api.apimart.ai' }, extra: { image_provider: 'apimart_seedream', custom_flag: true } } as unknown as Account)
    await w.get('form').trigger('submit'); await flushPromises()
    expect(update).toHaveBeenCalledWith(3, expect.objectContaining({ name: 'Existing MJ', extra: expect.objectContaining({ custom_flag: true, image_provider: 'apimart_seedream' }) }))
    expect(update.mock.calls[0][1].credentials).not.toHaveProperty('api_key')

    const wMai = panel({ id: 4, name: 'Existing MaiToken', group_ids: [7], credentials: { api_key: '***', base_url: 'https://api.mai-token.com' }, extra: { image_provider: 'maitoken_seedream' } } as unknown as Account)
    expect((wMai.get('[data-testid="seedream-provider"]').element as HTMLSelectElement).value).toBe('maitoken_seedream')
    await wMai.get('form').trigger('submit'); await flushPromises()
    expect(update).toHaveBeenCalledWith(4, expect.objectContaining({
      name: 'Existing MaiToken',
      credentials: expect.objectContaining({
        base_url: 'https://api.mai-token.com',
        model_mapping: { 'seedream-5-0-pro': 'seedream-5.0-pro', 'seedream-5-0-flash': 'seedream-5.0-flash', 'seedream-5-5': 'seedream-5.5' },
      }),
      extra: expect.objectContaining({ image_provider: 'maitoken_seedream' }),
    }))
    expect(update.mock.calls[1][1].credentials).not.toHaveProperty('api_key')
  })
  it('rejects endpoint paths before saving', async () => {
    const w = panel()
    await w.get('[data-testid="seedream-name"]').setValue('MJ')
    await w.get('[data-testid="seedream-api-key"]').setValue('secret')
    await w.get('[data-testid="seedream-base-url"]').setValue('https://api.apimart.ai/v1/images')
    await w.get('form').trigger('submit'); await flushPromises()
    expect(create).not.toHaveBeenCalled(); expect(w.get('[role="alert"]').text()).toBe('midjourney.invalidUrl')
  })
})
