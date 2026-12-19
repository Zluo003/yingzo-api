import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'

const { updateAccountMock, checkMixedChannelRiskMock, showErrorMock } = vi.hoisted(() => ({
  updateAccountMock: vi.fn(),
  checkMixedChannelRiskMock: vi.fn(),
  showErrorMock: vi.fn(),
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: showErrorMock,
    showSuccess: vi.fn(),
    showInfo: vi.fn(),
  }),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ isSimpleMode: true }),
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      update: updateAccountMock,
      checkMixedChannelRisk: checkMixedChannelRiskMock,
    },
    settings: {
      getWebSearchEmulationConfig: vi.fn().mockResolvedValue({ enabled: false, providers: [] }),
      getSettings: vi.fn().mockResolvedValue({}),
    },
    tlsFingerprintProfiles: { list: vi.fn().mockResolvedValue([]) },
  },
}))

vi.mock('@/api/admin/accounts', () => ({
  getAntigravityDefaultModelMapping: vi.fn().mockResolvedValue([]),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key }),
  }
})

import EditAccountModal from '../EditAccountModal.vue'
import ModelWhitelistSelector from '../ModelWhitelistSelector.vue'

const BaseDialogStub = defineComponent({
  name: 'BaseDialog',
  props: { show: { type: Boolean, default: false } },
  template: '<div v-if="show"><slot /><slot name="footer" /></div>',
})

function buildVideoAccount(extra: Record<string, unknown> = {}) {
  return {
    id: 11,
    name: 'Seedance Account',
    notes: '',
    platform: 'video',
    type: 'apikey',
    credentials: {
      api_key: 'sk-video',
      model_mapping: {
        'seedance-2.0': 'seedance-2.0',
        'seedance-2.0-fast': 'seedance-2.0-fast',
        'seedance-2.5': 'seedance-2.5',
        'grok-imagine-video-1.5': 'grok-imagine-video-1.5',
        'kling-v3-omni': 'kling-v3-omni',
      },
    },
    extra: {
      video_provider: 'newtoken',
      base_url: 'https://newtoken.club',
      api_path: '/v1/videos',
      poll_interval_ms: 5000,
      poll_timeout_ms: 900000,
      request_timeout_ms: 300000,
      connect_timeout_ms: 15000,
      ...extra,
    },
    proxy_id: null,
    concurrency: 1,
    priority: 1,
    rate_multiplier: 1,
    status: 'active',
    group_ids: [],
    expires_at: null,
    auto_pause_on_expired: false,
  } as any
}

function mountModal(account: ReturnType<typeof buildVideoAccount>) {
  return mount(EditAccountModal, {
    props: { show: true, account, proxies: [], groups: [] },
    global: {
      stubs: {
        BaseDialog: BaseDialogStub,
        Select: true,
        Icon: true,
        ProxySelector: true,
        ProxyAdBanner: true,
        GroupSelector: true,
        ModelWhitelistSelector: true,
        GrokBaseUrlPresets: true,
        CnBaseUrlPresets: true,
        HeaderOverrideEditor: true,
        HelpTooltip: true,
        QuotaLimitCard: true,
        OllamaCloudUsageSettings: true,
        Toggle: true,
      },
    },
  })
}

const resolutionChip = (wrapper: ReturnType<typeof mount>, model: string, resolution: string) =>
  wrapper.get(`[data-testid="video-resolution-${model}-${resolution}"]`)

const durationChip = (wrapper: ReturnType<typeof mount>, model: string, seconds: number) =>
  wrapper.get(`[data-testid="video-duration-${model}-${seconds}"]`)

async function submitEdit(wrapper: ReturnType<typeof mount>) {
  await wrapper.get('form#edit-account-form').trigger('submit.prevent')
  await flushPromises()
  return updateAccountMock.mock.calls.at(-1)?.[1] as Record<string, any>
}

describe('EditAccountModal video resolutions', () => {
  beforeEach(() => {
    updateAccountMock.mockReset().mockImplementation((_id: number, payload: unknown) => payload)
    checkMixedChannelRiskMock.mockReset().mockResolvedValue({ has_risk: false })
    showErrorMock.mockReset()
  })

  it('restores and disables media review while preserving provider settings', async () => {
    const wrapper = mountModal(buildVideoAccount({ media_input_audit_enabled: true }))
    await flushPromises()
    const toggle = wrapper.get('[data-testid="media-input-audit-enabled"]')
    expect((toggle.element as HTMLInputElement).checked).toBe(true)
    await toggle.setValue(false)
    const payload = await submitEdit(wrapper)
    expect(payload.extra.media_input_audit_enabled).toBeUndefined()
    expect(payload.extra.video_provider).toBe('newtoken')
  })

  it.each([
    { 'seedance-2.0': 'seedance-2.0', 'seedance-2.5': 'seedance-2.5' },
    { 'seedance-2.0': 'seedance2.0-933-2', 'seedance-2.5': 'seedance2.5' },
    { 'seedance-2.0': 'seedance2.0-933-2', 'seedance-2.5': 'seedance-2.5' },
  ])('restores and preserves a narrowed xingguang model selection: %j', async (mapping) => {
    const account = buildVideoAccount({ video_provider: 'xingguang' })
    account.credentials.model_mapping = mapping
    const wrapper = mountModal(account)
    await flushPromises()

    expect(wrapper.getComponent(ModelWhitelistSelector).props('modelValue')).toEqual(['seedance-2.0', 'seedance-2.5'])
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.0-720p"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="video-duration-seedance-2.5-5"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.0-fast-720p"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="video-resolution-grok-imagine-video-1.5-720p"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="video-resolution-kling-v3-omni-720p"]').exists()).toBe(false)

    const payload = await submitEdit(wrapper)
    expect(payload.credentials.model_mapping).toEqual(mapping)
    expect(Object.keys(payload.extra.video_model_resolutions)).toEqual(['seedance-2.0', 'seedance-2.5'])
    expect(Object.keys(payload.extra.video_model_durations)).toEqual(['seedance-2.0', 'seedance-2.5'])
  })

  it('restores vipprompt and preserves custom names when editing', async () => {
    const account = buildVideoAccount({ video_provider: 'vipprompt', base_url: 'https://www.vipprompt.cn', poll_interval_ms: 10000 })
    const mapping = {
      'seedance-2.0': 'sd-2.0-S2 支持真人933',
      'seedance-2.5': 'SD-2.5-M支持真人满血稳定版',
      'kling-v4': '自定义 Kling v4（官渠）',
    }
    account.credentials.model_mapping = mapping
    const wrapper = mountModal(account)
    await flushPromises()
    expect((wrapper.get('select').element as HTMLSelectElement).value).toBe('vipprompt')
    const payload = await submitEdit(wrapper)
    expect(payload.extra.video_provider).toBe('vipprompt')
    expect(payload.extra.base_url).toBe('https://www.vipprompt.cn')
    expect(payload.extra.poll_interval_ms).toBe(10000)
    expect(payload.credentials.model_mapping).toEqual(mapping)
  })

  it('edits a saved upstream model name and can clear it to use the adapter default', async () => {
    const account = buildVideoAccount({ video_provider: 'xingguang' })
    account.credentials.model_mapping = { 'seedance-2.0': 'seedance2.0-933' }
    const wrapper = mountModal(account)
    await flushPromises()

    const input = wrapper.get('[data-testid="video-upstream-model-seedance-2.0"]')
    expect((input.element as HTMLInputElement).value).toBe('seedance2.0-933')
    await input.setValue(' seedance2.0-933-2 ')
    expect((await submitEdit(wrapper)).credentials.model_mapping).toEqual({ 'seedance-2.0': 'seedance2.0-933-2' })

    await input.setValue('')
    expect((await submitEdit(wrapper)).credentials.model_mapping).toEqual({ 'seedance-2.0': 'seedance-2.0' })
  })

  it('removes mappings when deselected and rejects an empty selection instead of enabling every model', async () => {
    const account = buildVideoAccount({ video_provider: 'xingguang' })
    account.credentials.model_mapping = {
      'seedance-2.0': 'seedance2.0-933-2',
      'seedance-2.5': 'seedance2.5',
    }
    const wrapper = mountModal(account)
    await flushPromises()

    wrapper.getComponent(ModelWhitelistSelector).vm.$emit('update:modelValue', ['seedance-2.5'])
    await flushPromises()
    expect((await submitEdit(wrapper)).credentials.model_mapping).toEqual({ 'seedance-2.5': 'seedance2.5' })

    updateAccountMock.mockClear()
    wrapper.getComponent(ModelWhitelistSelector).vm.$emit('update:modelValue', [])
    await flushPromises()
    expect(wrapper.find('[data-testid^="video-resolution-"]').exists()).toBe(false)
    await submitEdit(wrapper)
    expect(updateAccountMock).not.toHaveBeenCalled()
    expect(showErrorMock).toHaveBeenCalledWith('admin.accounts.video.modelsRequired')
  })

  it('loads legacy accounts with no model restriction as an explicit selection of all models', async () => {
    const account = buildVideoAccount()
    const allModels = ['seedance-2.0', 'seedance-2.0-fast', 'seedance-2.0-mini', 'seedance-2.5', 'seedance-2.5-flash', 'seedance-2.6', 'seedance-2.6-flash', 'grok-imagine-video-1.5', 'minimax-h3', 'minimax-h3-max', 'kling-v3-omni', 'kling-v4', 'vidu-q4-preview', 'magi-2', 'happywan']
    delete account.credentials.model_mapping
    const wrapper = mountModal(account)
    await flushPromises()

    expect(wrapper.getComponent(ModelWhitelistSelector).props('modelValue')).toEqual(allModels)
    expect(Object.keys((await submitEdit(wrapper)).credentials.model_mapping)).toEqual(allModels)
  })

  it('restores Vidu and preserves Q4 Preview routing restrictions', async () => {
    const account = buildVideoAccount({
      video_provider: 'vidu', base_url: 'https://api.vidu.cn', api_path: '/ent/v2/tasks',
      video_model_resolutions: { 'vidu-q4-preview': ['540p', '4K'] },
      video_model_durations: { 'vidu-q4-preview': [3, 16] }
    })
    account.credentials.model_mapping = { 'vidu-q4-preview': 'viduq4-preview' }
    const wrapper = mountModal(account)
    await flushPromises()
    expect(wrapper.get('option[value="vidu"]').text()).toBe('admin.accounts.video.providers.vidu')
    const payload = await submitEdit(wrapper)
    expect(payload.extra.video_provider).toBe('vidu')
    expect(payload.extra.api_path).toBe('/ent/v2/tasks')
    expect(payload.extra.video_model_resolutions['vidu-q4-preview']).toEqual(['540p', '4K'])
    expect(payload.extra.video_model_durations['vidu-q4-preview']).toEqual([3, 16])
    expect(payload.credentials.model_mapping).toEqual({ 'vidu-q4-preview': 'viduq4-preview' })
  })

  it('restores the official adapter and preserves custom account settings', async () => {
    const account = buildVideoAccount({
      video_provider: 'newtoken_official', base_url: 'https://custom.example',
      api_path: '/custom/tasks', poll_interval_ms: 7000, request_timeout_ms: 240000,
      video_model_resolutions: { 'seedance-2.0-mini': ['720p'] },
      video_model_durations: { 'seedance-2.0-mini': [8] },
      video_model_capabilities: { 'seedance-2.0-mini': { max_reference_images: 1 } }
    })
    account.credentials.model_mapping = { 'seedance-2.0-mini': 'custom-mini' }
    const wrapper = mountModal(account)
    await flushPromises()
    expect(wrapper.get('option[value="newtoken_official"]').text()).toBe('admin.accounts.video.providers.newtoken_official')
    expect(wrapper.get('[data-testid="video-upstream-model-seedance-2.0-mini"]').element).toHaveProperty('value', 'custom-mini')
    const payload = await submitEdit(wrapper)
    expect(payload.extra.video_provider).toBe('newtoken_official')
    expect(payload.extra.base_url).toBe('https://custom.example')
    expect(payload.extra.api_path).toBe('/custom/tasks')
    expect(payload.extra.poll_interval_ms).toBe(7000)
    expect(payload.extra.request_timeout_ms).toBe(240000)
    expect(payload.extra.video_model_resolutions['seedance-2.0-mini']).toEqual(['720p'])
    expect(payload.extra.video_model_durations['seedance-2.0-mini']).toEqual([8])
    expect(payload.extra.video_model_capabilities['seedance-2.0-mini'].max_reference_images).toBe(1)
    expect(payload.credentials.model_mapping).toEqual({ 'seedance-2.0-mini': 'custom-mini' })
  })

  it('restores maitoken with Seedance 2.5 4K, 2.6 series defaults, and custom settings', async () => {
    const account = buildVideoAccount({
      video_provider: 'maitoken',
      base_url: 'https://api.mai-token.com',
      api_path: '/v1/videos',
      poll_interval_ms: 5000,
      video_model_resolutions: {
        'seedance-2.5': ['720p', '4K'],
        'seedance-2.6': ['720p', '4K'],
        'seedance-2.6-flash': ['1080p']
      },
      video_model_durations: {
        'seedance-2.6': [4, 15, 30],
        'seedance-2.6-flash': [5, 10]
      },
      video_model_capabilities: {
        'seedance-2.6': { max_reference_images: 12 },
        'seedance-2.6-flash': { max_reference_videos: 2 }
      }
    })
    account.credentials.model_mapping = {
      'seedance-2.5': 'seedance-2.5',
      'seedance-2.6': 'seedance-2.6',
      'seedance-2.6-flash': 'sdj-2.6-flash-vip'
    }
    const wrapper = mountModal(account)
    await flushPromises()

    expect(wrapper.get('option[value="maitoken"]').text()).toBe('admin.accounts.video.providers.maitoken')
    expect((wrapper.get('select').element as HTMLSelectElement).value).toBe('maitoken')
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.5-4K"]').exists()).toBe(true)
    expect(resolutionChip(wrapper, 'seedance-2.5', '4K').attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.6-480p"]').exists()).toBe(false)
    expect(resolutionChip(wrapper, 'seedance-2.6', '4K').attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.6-flash-4K"]').exists()).toBe(false)
    expect(resolutionChip(wrapper, 'seedance-2.6-flash', '1080p').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-testid="video-upstream-model-seedance-2.5"]').attributes('placeholder')).toBe('sdj-2.5')
    expect(wrapper.get('[data-testid="video-upstream-model-seedance-2.6"]').attributes('placeholder')).toBe('sdj-2.6')
    expect(wrapper.get('[data-testid="video-upstream-model-seedance-2.6-flash"]').attributes('placeholder')).toBe('sdj-2.6-flash')
    expect(wrapper.get('[data-testid="video-upstream-model-seedance-2.6-flash"]').element).toHaveProperty('value', 'sdj-2.6-flash-vip')

    const payload = await submitEdit(wrapper)
    expect(payload.extra.video_provider).toBe('maitoken')
    expect(payload.extra.base_url).toBe('https://api.mai-token.com')
    expect(payload.extra.api_path).toBe('/v1/videos')
    expect(payload.extra.video_model_resolutions).toEqual({
      'seedance-2.5': ['720p', '4K'],
      'seedance-2.6': ['720p', '4K'],
      'seedance-2.6-flash': ['1080p']
    })
    expect(payload.extra.video_model_durations['seedance-2.6']).toEqual([4, 15, 30])
    expect(payload.extra.video_model_durations['seedance-2.6-flash']).toEqual([5, 10])
    expect(payload.extra.video_model_capabilities['seedance-2.6'].max_reference_images).toBe(12)
    expect(payload.extra.video_model_capabilities['seedance-2.6-flash'].max_reference_videos).toBe(2)
    expect(payload.credentials.model_mapping).toEqual({
      'seedance-2.5': 'seedance-2.5',
      'seedance-2.6': 'seedance-2.6',
      'seedance-2.6-flash': 'sdj-2.6-flash-vip'
    })
  })

  it('restores the saved resolution whitelist from extra', async () => {
    const wrapper = mountModal(
      buildVideoAccount({ video_model_resolutions: { 'seedance-2.0': ['720p', '1080p'] } })
    )
    await flushPromises()

    expect(resolutionChip(wrapper, 'seedance-2.0', '720p').attributes('aria-pressed')).toBe('true')
    expect(resolutionChip(wrapper, 'seedance-2.0', '1080p').attributes('aria-pressed')).toBe('true')
    // 已保存之外 official 档位未勾选但可点：不再按上游禁用。
    expect(resolutionChip(wrapper, 'seedance-2.0', '480p').attributes('disabled')).toBeUndefined()
    expect(resolutionChip(wrapper, 'seedance-2.0', '480p').attributes('aria-pressed')).toBe('false')
    expect(resolutionChip(wrapper, 'seedance-2.0', '4K').attributes('disabled')).toBeUndefined()
    // 未在 extra 中配置的模型 => 后端语义是"不限制"，界面应显示全部官方档位。
    // 若显示为空，运营会误以为这个账号不支持该模型，与后端行为相反。
    expect(resolutionChip(wrapper, 'seedance-2.5', '720p').attributes('aria-pressed')).toBe('true')
  })

  it('saves the edited whitelist back into extra and keeps the other extras', async () => {
    const wrapper = mountModal(
      buildVideoAccount({
        video_model_resolutions: { 'seedance-2.0': ['720p', '1080p'] },
        video_model_durations: { 'seedance-2.0': [5, 10] },
      })
    )
    await flushPromises()

    await resolutionChip(wrapper, 'seedance-2.0', '1080p').trigger('click')
    await durationChip(wrapper, 'seedance-2.0', 10).trigger('click')
    await flushPromises()

    const payload = await submitEdit(wrapper)
    // 未配置过的模型按官方全档提交（等价于不限制，但把当前意图显式固化）。
    expect(payload.extra.video_model_resolutions).toEqual({
      'seedance-2.0': ['720p'],
      'seedance-2.0-fast': ['480p', '720p'],
      'seedance-2.5': ['480p', '720p', '1080p'],
      'grok-imagine-video-1.5': ['480p', '720p', '1080p'],
      'kling-v3-omni': ['720p', '1080p', '4K'],
    })
    expect(payload.extra.video_model_durations['seedance-2.0']).toEqual([5])
    expect(payload.extra.video_model_durations['seedance-2.0-fast']).toEqual(
      [4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15]
    )
    expect(payload.extra.video_provider).toBe('newtoken')
    expect(payload.extra.poll_interval_ms).toBe(5000)
  })

  it('defaults an unconfigured account to every official tier and can narrow it', async () => {
    const account = buildVideoAccount()
    delete (account.extra as Record<string, unknown>).video_model_resolutions
    delete (account.extra as Record<string, unknown>).video_model_durations
    const wrapper = mountModal(account)
    await flushPromises()

    // 未配置过 => 官方档位全勾（含 4K）。
    expect(resolutionChip(wrapper, 'seedance-2.0', '480p').attributes('aria-pressed')).toBe('true')
    expect(resolutionChip(wrapper, 'seedance-2.0', '4K').attributes('aria-pressed')).toBe('true')
    expect(resolutionChip(wrapper, 'seedance-2.0', '4K').attributes('disabled')).toBeUndefined()
    // 2.0-fast 官方档位不含 4K，该 chip 不存在。
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.0-fast-4K"]').exists()).toBe(false)

    // 取消 480p
    await resolutionChip(wrapper, 'seedance-2.0', '480p').trigger('click')
    await flushPromises()

    const payload = await submitEdit(wrapper)
    expect(payload.extra.video_model_resolutions).toEqual({
      'seedance-2.0': ['720p', '1080p', '4K'],
      'seedance-2.0-fast': ['480p', '720p'],
      'seedance-2.5': ['480p', '720p', '1080p'],
      'grok-imagine-video-1.5': ['480p', '720p', '1080p'],
      'kling-v3-omni': ['720p', '1080p', '4K'],
    })
  })

  it('refuses to uncheck the last resolution of a model', async () => {
    // 勾空在下游等价于"不限制该模型的分辨率"。允许取消最后一档，会让运营以为
    // 禁用了全部分辨率，实际却把限制放开了；要禁用模型应走模型白名单。
    const wrapper = mountModal(
      buildVideoAccount({ video_model_resolutions: { 'seedance-2.0': ['720p'] } })
    )
    await flushPromises()

    await resolutionChip(wrapper, 'seedance-2.0', '720p').trigger('click')
    await flushPromises()
    expect(resolutionChip(wrapper, 'seedance-2.0', '720p').attributes('aria-pressed')).toBe('true')

    const payload = await submitEdit(wrapper)
    expect(payload.extra.video_model_resolutions).toEqual({
      'seedance-2.0': ['720p'],
      'seedance-2.0-fast': ['480p', '720p'],
      'seedance-2.5': ['480p', '720p', '1080p'],
      'grok-imagine-video-1.5': ['480p', '720p', '1080p'],
      'kling-v3-omni': ['720p', '1080p', '4K'],
    })
    expect(payload.extra.video_provider).toBe('newtoken')
  })

  it('keeps resolution checks untouched when the upstream is switched', async () => {
    const wrapper = mountModal(
      buildVideoAccount({ video_model_resolutions: { 'seedance-2.0': ['1080p'] } })
    )
    await flushPromises()

    // 模型/档位与上游解耦：切上游只影响端点等默认值，勾选原样保留。
    await wrapper.get('select').setValue('aigod')
    await flushPromises()
    expect(resolutionChip(wrapper, 'seedance-2.0', '1080p').attributes('aria-pressed')).toBe('true')
    expect(resolutionChip(wrapper, 'seedance-2.0', '480p').attributes('disabled')).toBeUndefined()

    await wrapper.get('select').setValue('newtoken')
    await flushPromises()
    expect(resolutionChip(wrapper, 'seedance-2.0', '1080p').attributes('aria-pressed')).toBe('true')

    const payload = await submitEdit(wrapper)
    expect(payload.extra.video_provider).toBe('newtoken')
    expect(payload.extra.video_model_resolutions['seedance-2.0']).toEqual(['1080p'])
  })

  it('renders duration chips for every model and restores saved durations', async () => {
    const wrapper = mountModal(
      buildVideoAccount({ video_model_durations: { 'seedance-2.0-fast': [5, 10] } })
    )
    await flushPromises()

    // grok 从 1 秒起、可灵从 3 秒起；已保存之外的可点但未勾选。
    expect(durationChip(wrapper, 'grok-imagine-video-1.5', 1).attributes('aria-pressed')).toBe('true')
    expect(durationChip(wrapper, 'kling-v3-omni', 3).attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('[data-testid="video-duration-kling-v3-omni-1"]').exists()).toBe(false)
    expect(durationChip(wrapper, 'seedance-2.0-fast', 5).attributes('aria-pressed')).toBe('true')
    expect(durationChip(wrapper, 'seedance-2.0-fast', 10).attributes('aria-pressed')).toBe('true')
    expect(durationChip(wrapper, 'seedance-2.0-fast', 8).attributes('aria-pressed')).toBe('false')
    expect(durationChip(wrapper, 'seedance-2.0-fast', 8).attributes('disabled')).toBeUndefined()
  })
})

it('loads and updates delivery without losing other account settings', async () => {
  const wrapper = mountModal(buildVideoAccount({ video_result_delivery: 'direct', custom_setting: 'keep' }))
  await flushPromises()
  expect(wrapper.get('[data-testid="video-result-delivery"]').element).toHaveProperty('value', 'direct')
  await wrapper.get('[data-testid="video-result-delivery"]').setValue('s3')
  const payload = await submitEdit(wrapper)
  expect(payload.extra.video_result_delivery).toBe('s3')
  expect(payload.extra.custom_setting).toBe('keep')
  wrapper.unmount()
})
