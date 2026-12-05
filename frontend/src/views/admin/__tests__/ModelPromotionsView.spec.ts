import { describe, it, expect, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import ModelPromotionsView from '../ModelPromotionsView.vue'
import zhMessages from '@/i18n/locales/zh'

const mockList = vi.fn()
const mockGetCatalog = vi.fn()
const mockResolveUsers = vi.fn()
const mockCreate = vi.fn()
const mockUpdate = vi.fn()
const mockSetEnabled = vi.fn()
const mockRemove = vi.fn()
const mockUsersList = vi.fn()

vi.mock('@/api', () => ({
  adminAPI: {
    modelPromotions: {
      list: (...args: unknown[]) => mockList(...args),
      getCatalog: (...args: unknown[]) => mockGetCatalog(...args),
      resolveUsers: (...args: unknown[]) => mockResolveUsers(...args),
      create: (...args: unknown[]) => mockCreate(...args),
      update: (...args: unknown[]) => mockUpdate(...args),
      setEnabled: (...args: unknown[]) => mockSetEnabled(...args),
      remove: (...args: unknown[]) => mockRemove(...args)
    },
    users: {
      list: (...args: unknown[]) => mockUsersList(...args)
    }
  }
}))

const i18n = createI18n({
  legacy: false,
  locale: 'zh',
  messages: { zh: zhMessages }
})

const OFFICIAL_CHANNEL_ID = '11111111-1111-4111-8111-111111111111'

describe('ModelPromotionsView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockList.mockResolvedValue({
      items: [
        {
          id: 1,
          name: '现有促销活动',
          notes: '测试备注',
          enabled: true,
          status: 'active',
          starts_at: '2026-12-01T00:00:00Z',
          ends_at: '2026-12-31T00:00:00Z',
          created_at: '2026-12-01T00:00:00Z',
          updated_at: '2026-12-01T00:00:00Z',
          user_ids: [10],
          users: [{ id: 10, email: 'vip@example.com', username: 'vip', status: 'active' }],
          models: [
            {
              platform: 'deepseek',
              model_code: 'deepseek-v4-pro',
              media_type: 'text',
              default_discount_ratio: 0.8,
              tiers: []
            }
          ]
        }
      ],
      total: 1,
      page: 1,
      page_size: 20,
      stats: { total: 1, active: 1, scheduled: 0, expired: 0, disabled: 0 }
    })

    mockGetCatalog.mockResolvedValue({
      group_id: 2,
      group_name: 'Yingzo Agent',
      currency: 'CNY',
      as_of: '2026-12-05T00:00:00Z',
      video_channels: [
        { id: '', name: '默认通道', enabled: true, available: true },
        { id: OFFICIAL_CHANNEL_ID, name: '官转', enabled: true, available: true }
      ],
      models: [
        {
          id: 101,
          group_id: 2,
          platform: 'video',
          model_code: 'seedance-2.5',
          media_type: 'video',
          enabled: true,
          available: true,
          excluded: false,
          discovered_at: '',
          last_seen_at: '',
          created_at: '',
          updated_at: '',
          rate_multiplier: null,
          prices: [
            { video_channel_id: '', resolution: '720p', billing_unit: 'second', unit_price: 0.5, enabled: true },
            { video_channel_id: OFFICIAL_CHANNEL_ID, resolution: '1080p', billing_unit: 'second', unit_price: 1.5, enabled: true }
          ],
          video_channels: [
            { id: '', name: '默认通道', enabled: true, available: true },
            { id: OFFICIAL_CHANNEL_ID, name: '官转', enabled: true, available: true }
          ],
          public_prices: []
        },
        {
          id: 102,
          group_id: 2,
          platform: 'deepseek',
          model_code: 'deepseek-v4-pro',
          media_type: 'text',
          enabled: true,
          available: true,
          excluded: false,
          discovered_at: '',
          last_seen_at: '',
          created_at: '',
          updated_at: '',
          rate_multiplier: 1.2,
          prices: [],
          public_prices: [{ unit: 'million_tokens', input_price: 5, output_price: 15 }]
        }
      ]
    })

    mockUsersList.mockResolvedValue({
      items: [
        { id: 10, email: 'vip@example.com', username: 'vip', status: 'active' },
        { id: 12, email: 'creator@example.com', username: 'creator', status: 'active' }
      ],
      total: 2,
      page: 1,
      page_size: 15
    })

    mockCreate.mockResolvedValue({ id: 2 })
    mockSetEnabled.mockResolvedValue({ id: 1, enabled: false })
  })

  function mountView() {
    return mount(ModelPromotionsView, {
      global: {
        plugins: [i18n],
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          Teleport: true,
          Transition: false,
          Icon: { template: '<span />' }
        }
      }
    })
  }

  it('renders existing promotion list and completes 4-step creation with video channel & resolution discounts', async () => {
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.find('[data-testid="promo-row-1"]').text()).toContain('现有促销活动')
    expect(wrapper.find('[data-testid="promo-row-1"]').text()).toContain('vip@example.com')

    // Open create wizard
    await wrapper.find('[data-testid="promo-create-btn"]').trigger('click')
    await flushPromises()

    // Name
    await wrapper.find('[data-testid="promo-name-input"]').setValue('双十二创作者特惠')

    // Step 1: Select user 12
    await wrapper.find('[data-testid="promo-user-option-12"] input[type="checkbox"]').trigger('change')
    expect(wrapper.find('[data-testid="promo-selected-users-count"]').text()).toContain('1')

    // Next -> Step 2: Select Seedance 2.5 video model & deepseek-v4-pro text model
    await wrapper.find('[data-testid="promo-step-next"]').trigger('click')
    await wrapper.find('[data-testid="promo-model-card-video-seedance-2.5"] input[type="checkbox"]').trigger('change')
    await wrapper.find('[data-testid="promo-model-card-deepseek-deepseek-v4-pro"] input[type="checkbox"]').trigger('change')

    // Next -> Step 3: Configure Seedance per channel & resolution + text ratio
    await wrapper.find('[data-testid="promo-step-next"]').trigger('click')
    await wrapper.find('[data-testid="promo-tier-enable-seedance-2.5-default-720p"]').setValue(true)
    await wrapper.find('[data-testid="promo-tier-value-seedance-2.5-default-720p"]').setValue('0.75')

    await wrapper
      .find(`[data-testid="promo-tier-enable-seedance-2.5-${OFFICIAL_CHANNEL_ID}-1080p"]`)
      .setValue(true)
    await wrapper
      .find(`[data-testid="promo-tier-mode-seedance-2.5-${OFFICIAL_CHANNEL_ID}-1080p"]`)
      .setValue('fixed_price')
    await wrapper
      .find(`[data-testid="promo-tier-value-seedance-2.5-${OFFICIAL_CHANNEL_ID}-1080p"]`)
      .setValue('0.88')

    await wrapper.find('[data-testid="promo-ratio-input-deepseek-v4-pro"]').setValue('0.7')

    // Next -> Step 4: Effective period & save
    await wrapper.find('[data-testid="promo-step-next"]').trigger('click')
    await wrapper.find('[data-testid="promo-starts-at"]').setValue('2026-12-10T00:00')
    await wrapper.find('[data-testid="promo-ends-at"]').setValue('2026-12-20T23:59')
    await wrapper.find('[data-testid="promo-save-btn"]').trigger('click')
    await flushPromises()

    expect(mockCreate).toHaveBeenCalledTimes(1)
    const payload = mockCreate.mock.calls[0][0]
    expect(payload.name).toBe('双十二创作者特惠')
    expect(payload.user_ids).toEqual([12])
    expect(payload.enabled).toBe(true)

    const videoRule = payload.models.find((m: { model_code: string }) => m.model_code === 'seedance-2.5')
    expect(videoRule.tiers).toEqual([
      { video_channel_id: '', resolution: '720p', discount_mode: 'ratio', discount_value: 0.75 },
      { video_channel_id: OFFICIAL_CHANNEL_ID, resolution: '1080p', discount_mode: 'fixed_price', discount_value: 0.88 }
    ])

    const textRule = payload.models.find((m: { model_code: string }) => m.model_code === 'deepseek-v4-pro')
    expect(textRule.default_discount_ratio).toBe(0.7)
    expect(textRule.tiers).toEqual([])
  })
})
