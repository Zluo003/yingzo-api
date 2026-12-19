import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { createAccountMock } = vi.hoisted(() => ({
  createAccountMock: vi.fn(),
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: vi.fn(),
    showSuccess: vi.fn(),
    showWarning: vi.fn(),
  }),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ isSimpleMode: true }),
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      create: createAccountMock,
      probeUpstreamBilling: vi.fn(),
      syncUpstreamModels: vi.fn(),
      checkMixedChannelRisk: vi.fn().mockResolvedValue({ has_risk: false }),
      importCodexSession: vi.fn(),
      createOpenAICodexPAT: vi.fn(),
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

import CreateAccountModal from '../CreateAccountModal.vue'
import ModelWhitelistSelector from '../ModelWhitelistSelector.vue'

const BaseDialogStub = defineComponent({
  name: 'BaseDialog',
  props: { show: { type: Boolean, default: false } },
  template: '<div v-if="show"><slot /><slot name="footer" /></div>',
})

const passthroughStub = (name: string) =>
  defineComponent({ name, template: '<div><slot /></div>' })

/**
 * 视频入口在真实界面里是 show: false → true 打开的，弹窗的初始化逻辑挂在
 * show 的 watcher 上，因此测试必须复现这个翻转，而不是直接以 show: true 挂载。
 */
async function mountVideoModal() {
  const wrapper = mount(CreateAccountModal, {
    props: { show: false, proxies: [], groups: [], mode: 'video' as const },
    global: {
      stubs: {
        BaseDialog: BaseDialogStub,
        OAuthAuthorizationFlow: passthroughStub('OAuthAuthorizationFlow'),
        ConfirmDialog: true,
        Select: true,
        Icon: true,
        PlatformIcon: true,
        ProxySelector: true,
        ProxyAdBanner: true,
        GroupSelector: passthroughStub('GroupSelector'),
        ModelWhitelistSelector: true,
        QuotaLimitCard: true,
      },
    },
  })
  await wrapper.setProps({ show: true })
  await flushPromises()
  return wrapper
}

async function submitVideoAccount(wrapper: ReturnType<typeof mount>) {
  await wrapper.get('form#create-account-form input[type="text"]').setValue('video account')
  await wrapper.get('form#create-account-form input[type="password"]').setValue('sk-video')
  await wrapper.get('form#create-account-form').trigger('submit.prevent')
  await flushPromises()
  return createAccountMock.mock.calls.at(-1)?.[0]
}

async function selectXingguang(wrapper: ReturnType<typeof mount>) {
  await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
  for (const model of ['seedance-2.0-fast', 'grok-imagine-video-1.5', 'kling-v3-omni', 'kling-v4']) {
    await wrapper.get(`[data-testid="video-model-${model}"]`).trigger('click')
  }
  await wrapper.get('[data-testid="video-provider-select"]').setValue('xingguang')
  await flushPromises()
}

describe('CreateAccountModal video mode', () => {
  beforeEach(() => {
    createAccountMock.mockReset().mockResolvedValue({})
  })

  it('hides the platform selector and locks the form to the video platform', async () => {
    const wrapper = await mountVideoModal()

    // The segmented platform control is not rendered in video mode.
    expect(wrapper.text()).not.toContain('admin.accounts.platform')

    await wrapper.get('form#create-account-form input[type="text"]').setValue('video account')
    await wrapper.get('form#create-account-form input[type="password"]').setValue('sk-video')
    await wrapper.get('form#create-account-form').trigger('submit.prevent')
    await flushPromises()

    const payload = createAccountMock.mock.calls[0]?.[0]
    expect(payload.platform).toBe('video')
    expect(payload.type).toBe('apikey')
  })

  it('links the platform options to the selected models', async () => {
    const wrapper = await mountVideoModal()

    // 默认全选模型：只有 mikuapi 能服务全部五个模型。
    const select = wrapper.get('[data-testid="video-provider-select"]')
    const optionValues = () =>
      select.findAll('option').map((option) => option.element.value)
    expect(optionValues()).toEqual(['mikuapi'])

    // 取消 grok / kling 后，五个平台都能服务剩余的 Seedance 系列。
    await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="video-model-grok-imagine-video-1.5"]').trigger('click')
    await wrapper.get('[data-testid="video-model-kling-v3-omni"]').trigger('click')
    await wrapper.get('[data-testid="video-model-kling-v4"]').trigger('click')
    await flushPromises()

    // jingyu 不服务 seedance-2.0-fast，因此不在可服务平台里。
    expect(optionValues()).toEqual(['aigod', 'newtoken_official', 'newtoken', 'mikuapi', 'maitoken'])
    // 早期清理掉的上游不能悄悄回来。
    expect(optionValues()).not.toContain('ycyapi')
  })

  it('selects Vidu for Q4 Preview and saves its task path and allowed tiers', async () => {
    const wrapper = await mountVideoModal()
    await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
    for (const model of ['seedance-2.0', 'seedance-2.0-fast', 'seedance-2.5', 'grok-imagine-video-1.5', 'kling-v3-omni', 'kling-v4', 'vidu-q4-preview']) {
      await wrapper.get(`[data-testid="video-model-${model}"]`).trigger('click')
    }
    await flushPromises()
    const select = wrapper.get('[data-testid="video-provider-select"]')
    expect(select.findAll('option').map(option => option.element.value)).toEqual(['vidu'])
    const payload = await submitVideoAccount(wrapper)
    expect(payload.extra.video_provider).toBe('vidu')
    expect(payload.extra.base_url).toBe('https://api.vidu.cn')
    expect(payload.extra.api_path).toBe('/ent/v2/tasks')
    expect(payload.extra.poll_interval_ms).toBe(5000)
    expect(payload.extra.video_model_resolutions['vidu-q4-preview']).toEqual(['540p', '720p', '1080p', '2K', '4K'])
    expect(payload.extra.video_model_durations['vidu-q4-preview']).toEqual(Array.from({ length: 14 }, (_, i) => i + 3))
    expect(payload.credentials.model_mapping).toEqual({ 'vidu-q4-preview': 'vidu-q4-preview' })
  })

  it('selects secure-skill for magi-2 and saves its 1080p tier and 5-30 second range', async () => {
    const wrapper = await mountVideoModal()
    await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
    for (const model of ['seedance-2.0', 'seedance-2.0-fast', 'seedance-2.5', 'grok-imagine-video-1.5', 'kling-v3-omni', 'kling-v4', 'magi-2']) {
      await wrapper.get(`[data-testid="video-model-${model}"]`).trigger('click')
    }
    await flushPromises()
    const select = wrapper.get('[data-testid="video-provider-select"]')
    expect(select.findAll('option').map(option => option.element.value)).toEqual(['secureskill'])
    const payload = await submitVideoAccount(wrapper)
    expect(payload.extra.video_provider).toBe('secureskill')
    expect(payload.extra.base_url).toBe('https://token.secure-skill.com')
    expect(payload.extra.api_path).toBe('/v1/videos')
    expect(payload.extra.poll_interval_ms).toBe(10000)
    expect(payload.extra.poll_timeout_ms).toBe(1800000)
    expect(payload.extra.video_model_resolutions['magi-2']).toEqual(['1080p'])
    expect(payload.extra.video_model_durations['magi-2']).toEqual(Array.from({ length: 26 }, (_, i) => i + 5))
    expect(payload.credentials.model_mapping).toEqual({ 'magi-2': 'magi-2' })
  })

  it('offers newtoken_official, xingguang and maitoken for happywan and saves tiers, range, and custom mapping', async () => {
    const wrapper = await mountVideoModal()
    await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
    for (const model of ['seedance-2.0', 'seedance-2.0-fast', 'seedance-2.5', 'grok-imagine-video-1.5', 'kling-v3-omni', 'kling-v4', 'happywan']) {
      await wrapper.get(`[data-testid="video-model-${model}"]`).trigger('click')
    }
    await flushPromises()
    const select = wrapper.get('[data-testid="video-provider-select"]')
    expect(select.findAll('option').map(option => option.element.value)).toEqual(['newtoken_official', 'xingguang', 'maitoken'])
    await wrapper.get('[data-testid="video-upstream-model-happywan"]').setValue('happywan-prime')
    const officialPayload = await submitVideoAccount(wrapper)
    expect(officialPayload.extra.video_provider).toBe('newtoken_official')
    expect(officialPayload.extra.base_url).toBe('https://newtoken.club')
    expect(officialPayload.extra.api_path).toBe('/api/v3/contents/generations/tasks')
    expect(officialPayload.extra.video_model_resolutions['happywan']).toEqual(['480p', '720p', '1080p'])
    expect(officialPayload.extra.video_model_durations['happywan']).toEqual(Array.from({ length: 44 }, (_, i) => i + 2))
    expect(officialPayload.credentials.model_mapping).toEqual({ 'happywan': 'happywan-prime' })

    await select.setValue('xingguang')
    await flushPromises()
    const xingguangPayload = await submitVideoAccount(wrapper)
    expect(xingguangPayload.extra.video_provider).toBe('xingguang')
    expect(xingguangPayload.extra.base_url).toBe('https://xingapi.top')
    expect(xingguangPayload.extra.api_path).toBe('/v1/videos')
    expect(xingguangPayload.credentials.model_mapping).toEqual({ 'happywan': 'happywan-prime' })

    await select.setValue('maitoken')
    await flushPromises()
    const maitokenPayload = await submitVideoAccount(wrapper)
    expect(maitokenPayload.extra.video_provider).toBe('maitoken')
    expect(maitokenPayload.extra.base_url).toBe('https://api.mai-token.com')
    expect(maitokenPayload.extra.api_path).toBe('/v1/videos')
    expect(maitokenPayload.extra.poll_interval_ms).toBe(5000)
    expect(maitokenPayload.credentials.model_mapping).toEqual({ 'happywan': 'happywan-prime' })
  })

  it('selects the official adapter for Mini and preserves account overrides', async () => {
    const wrapper = await mountVideoModal()
    await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
    for (const model of ['grok-imagine-video-1.5', 'kling-v3-omni', 'kling-v4', 'seedance-2.0-mini']) {
      await wrapper.get(`[data-testid="video-model-${model}"]`).trigger('click')
    }
    await flushPromises()
    const select = wrapper.get('[data-testid="video-provider-select"]')
    expect(select.findAll('option').map(option => option.element.value)).toEqual(['newtoken_official', 'maitoken'])
    const mini = wrapper.get('[data-testid="video-upstream-model-seedance-2.0-mini"]')
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.5-4K"]').exists()).toBe(true)
    expect(mini.attributes('placeholder')).toBe('doubao-seedance-2-0-mini-260615')
    await mini.setValue('my-official-mini')
    await wrapper.get('[data-testid="video-resolution-seedance-2.0-mini-480p"]').trigger('click')
    const payload = await submitVideoAccount(wrapper)
    expect(payload.extra.video_provider).toBe('newtoken_official')
    expect(payload.extra.base_url).toBe('https://newtoken.club')
    expect(payload.extra.api_path).toBe('/api/v3/contents/generations/tasks')
    expect(payload.extra.request_timeout_ms).toBe(300000)
    expect(payload.extra.video_model_resolutions['seedance-2.0-mini']).toEqual(['720p'])
    expect(payload.credentials.model_mapping).toEqual({
      'seedance-2.0': 'seedance-2.0',
      'seedance-2.0-fast': 'seedance-2.0-fast',
      'seedance-2.0-mini': 'my-official-mini',
      'seedance-2.5': 'seedance-2.5'
    })
  })

  it('selects maitoken for Seedance 2.6 / 2.6-flash, exposes 2.5 4K and sdj-* defaults', async () => {
    const wrapper = await mountVideoModal()
    await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
    for (const model of [
      'seedance-2.0',
      'seedance-2.0-fast',
      'grok-imagine-video-1.5',
      'kling-v3-omni',
      'kling-v4',
      'seedance-2.6',
      'seedance-2.6-flash'
    ]) {
      await wrapper.get(`[data-testid="video-model-${model}"]`).trigger('click')
    }
    await flushPromises()

    const select = wrapper.get('[data-testid="video-provider-select"]')
    expect(select.findAll('option').map(option => option.element.value)).toEqual(['maitoken'])
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.5-4K"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.6-480p"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.6-4K"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.6-flash-480p"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.6-flash-4K"]').exists()).toBe(false)

    expect(wrapper.get('[data-testid="video-upstream-model-seedance-2.5"]').attributes('placeholder')).toBe('sdj-2.5')
    expect(wrapper.get('[data-testid="video-upstream-model-seedance-2.6"]').attributes('placeholder')).toBe('sdj-2.6')
    const flashInput = wrapper.get('[data-testid="video-upstream-model-seedance-2.6-flash"]')
    expect(flashInput.attributes('placeholder')).toBe('sdj-2.6-flash')
    await flashInput.setValue('sdj-2.6-flash-custom')

    const payload = await submitVideoAccount(wrapper)
    expect(payload.extra.video_provider).toBe('maitoken')
    expect(payload.extra.base_url).toBe('https://api.mai-token.com')
    expect(payload.extra.api_path).toBe('/v1/videos')
    expect(payload.extra.poll_interval_ms).toBe(5000)
    expect(payload.extra.video_model_resolutions).toEqual({
      'seedance-2.5': ['480p', '720p', '1080p', '4K'],
      'seedance-2.6': ['720p', '1080p', '4K'],
      'seedance-2.6-flash': ['720p', '1080p']
    })
    expect(payload.extra.video_model_durations['seedance-2.6']).toEqual(
      Array.from({ length: 27 }, (_, i) => i + 4)
    )
    expect(payload.extra.video_model_durations['seedance-2.6-flash']).toEqual(
      Array.from({ length: 27 }, (_, i) => i + 4)
    )
    expect(payload.credentials.model_mapping).toEqual({
      'seedance-2.5': 'seedance-2.5',
      'seedance-2.6': 'seedance-2.6',
      'seedance-2.6-flash': 'sdj-2.6-flash-custom'
    })
  })

  it('auto-switches the platform to the only upstream serving the selected model', async () => {
    const wrapper = await mountVideoModal()

    // 只勾 kling：平台应自动切到 mikuapi（唯一可服务它的上游）。
    await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
    await flushPromises()
    for (const model of [
      'seedance-2.0',
      'seedance-2.0-fast',
      'seedance-2.5',
      'grok-imagine-video-1.5'
    ]) {
      await wrapper.get(`[data-testid="video-model-${model}"]`).trigger('click')
    }
    await flushPromises()

    const payload = await submitVideoAccount(wrapper)
    expect(payload.extra.video_provider).toBe('mikuapi')
  })

  it('switches base URL + timeouts when mikuapi is picked', async () => {
    const wrapper = await mountVideoModal()

    await wrapper.get('[data-testid="video-provider-select"]').setValue('mikuapi')
    await flushPromises()

    await wrapper.get('form#create-account-form input[type="text"]').setValue('mikuapi account')
    await wrapper.get('form#create-account-form input[type="password"]').setValue('sk-mikuapi')
    await wrapper.get('form#create-account-form').trigger('submit.prevent')
    await flushPromises()

    const payload = createAccountMock.mock.calls[0]?.[0]
    expect(payload.extra.video_provider).toBe('mikuapi')
    expect(payload.extra.base_url).toBe('https://mikuapi.org')
    expect(payload.extra.api_path).toBe('/v1/videos')
    expect(payload.extra.poll_interval_ms).toBe(5000)
    expect(payload.extra.poll_timeout_ms).toBe(900000)
  })

  it('switches base URL + timeouts when newtoken is picked after narrowing models', async () => {
    const wrapper = await mountVideoModal()

    // 默认全选模型时平台自动落在 mikuapi；先取消 grok/kling 让 newtoken 可选。
    await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="video-model-grok-imagine-video-1.5"]').trigger('click')
    await wrapper.get('[data-testid="video-model-kling-v3-omni"]').trigger('click')
    await wrapper.get('[data-testid="video-model-kling-v4"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="video-provider-select"]').setValue('newtoken')
    await flushPromises()

    await wrapper.get('form#create-account-form input[type="text"]').setValue('newtoken account')
    await wrapper.get('form#create-account-form input[type="password"]').setValue('sk-newtoken')
    await wrapper.get('form#create-account-form').trigger('submit.prevent')
    await flushPromises()

    const payload = createAccountMock.mock.calls[0]?.[0]
    expect(payload.extra.video_provider).toBe('newtoken')
    expect(payload.extra.base_url).toBe('https://newtoken.club')
    expect(payload.extra.api_path).toBe('/v1/videos')
    expect(payload.extra.poll_interval_ms).toBe(5000)
    // aigod / newtoken 统一 15 分钟
    expect(payload.extra.poll_timeout_ms).toBe(900000)
  })

  it('whitelists exactly the shipped video models by default', async () => {
    const wrapper = await mountVideoModal()

    await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
    await flushPromises()
    for (const model of [
      'seedance-2.0',
      'seedance-2.0-fast',
      'seedance-2.5',
      'grok-imagine-video-1.5',
      'kling-v3-omni',
      'kling-v4'
    ]) {
      expect(wrapper.find(`[data-testid="video-model-${model}"]`).exists()).toBe(true)
    }

    await wrapper.get('form#create-account-form input[type="text"]').setValue('video account')
    await wrapper.get('form#create-account-form input[type="password"]').setValue('sk-video')
    await wrapper.get('form#create-account-form').trigger('submit.prevent')
    await flushPromises()

    expect(createAccountMock.mock.calls[0]?.[0].credentials.model_mapping).toEqual({
      'seedance-2.0': 'seedance-2.0',
      'seedance-2.0-fast': 'seedance-2.0-fast',
      'seedance-2.5': 'seedance-2.5',
      'grok-imagine-video-1.5': 'grok-imagine-video-1.5',
      'kling-v3-omni': 'kling-v3-omni',
      'kling-v4': 'kling-v4',
    })
  })

  it('narrows the whitelist when a model is unchecked', async () => {
    const wrapper = await mountVideoModal()

    await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="video-model-seedance-2.0-fast"]').trigger('click')
    await flushPromises()

    await wrapper.get('form#create-account-form input[type="text"]').setValue('video account')
    await wrapper.get('form#create-account-form input[type="password"]').setValue('sk-video')
    await wrapper.get('form#create-account-form').trigger('submit.prevent')
    await flushPromises()

    expect(createAccountMock.mock.calls[0]?.[0].credentials.model_mapping).toEqual({
      'seedance-2.0': 'seedance-2.0',
      'seedance-2.5': 'seedance-2.5',
      'grok-imagine-video-1.5': 'grok-imagine-video-1.5',
      'kling-v3-omni': 'kling-v3-omni',
      'kling-v4': 'kling-v4',
    })
  })

  it('enables media review only for an explicitly checked account', async () => {
    const normal = await mountVideoModal()
    const ordinary = await submitVideoAccount(normal)
    expect(ordinary.extra.media_input_audit_enabled).toBeUndefined()
    normal.unmount()
    createAccountMock.mockClear()
    const audited = await mountVideoModal()
    await audited.get('[data-testid="media-input-audit-enabled"]').setValue(true)
    const payload = await submitVideoAccount(audited)
    expect(payload.extra.media_input_audit_enabled).toBe(true)
    expect(payload.extra.video_provider).toBeTruthy()
  })

  it('never sends the upstream billing probe flag for video accounts', async () => {
    const wrapper = await mountVideoModal()

    await wrapper.get('form#create-account-form input[type="text"]').setValue('video account')
    await wrapper.get('form#create-account-form input[type="password"]').setValue('sk-video')
    await wrapper.get('form#create-account-form').trigger('submit.prevent')
    await flushPromises()

    expect(createAccountMock.mock.calls[0]?.[0].upstream_billing_probe_enabled).toBeUndefined()
  })

  it('uses one model selection and saves only the two selected xingguang models', async () => {
    const wrapper = await mountVideoModal()
    await selectXingguang(wrapper)

    expect(wrapper.findComponent(ModelWhitelistSelector).exists()).toBe(false)
    const payload = await submitVideoAccount(wrapper)
    expect(payload.extra.video_provider).toBe('xingguang')
    expect(payload.credentials.model_mapping).toEqual({
      'seedance-2.0': 'seedance-2.0',
      'seedance-2.5': 'seedance-2.5',
    })
  })

  it('enables Flash on a compatible account with a custom upstream ID', async () => {
    const wrapper = await mountVideoModal()
    expect(wrapper.find('[data-testid="video-resolution-seedance-2.5-4K"]').exists()).toBe(false)
    await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
    await wrapper.get('[data-testid="video-model-seedance-2.5-flash"]').trigger('click')
    await wrapper.get('[data-testid="video-upstream-model-seedance-2.5-flash"]').setValue('provider-flash')
    const payload = await submitVideoAccount(wrapper)
    expect(payload.extra.video_provider).toBe('mikuapi')
    expect(payload.credentials.model_mapping['seedance-2.5-flash']).toBe('provider-flash')
    expect(payload.extra.video_model_resolutions['seedance-2.5-flash']).toEqual(['480p', '720p'])
  })

  it('creates a vipprompt account with three custom upstream names', async () => {
    const wrapper = await mountVideoModal()
    await wrapper.get('[data-testid="video-model-dropdown"]').trigger('click')
    for (const model of ['seedance-2.0-fast', 'grok-imagine-video-1.5', 'kling-v3-omni']) {
      await wrapper.get(`[data-testid="video-model-${model}"]`).trigger('click')
    }
    await wrapper.get('[data-testid="video-provider-select"]').setValue('vipprompt')
    await flushPromises()
    const mapping = {
      'seedance-2.0': 'sd-2.0-S2 支持真人933',
      'seedance-2.5': 'SD-2.5-M支持真人满血稳定版',
      'kling-v4': '自定义 Kling v4（官渠）',
    }
    for (const [model, name] of Object.entries(mapping)) {
      await wrapper.get(`[data-testid="video-upstream-model-${model}"]`).setValue(name)
    }
    const payload = await submitVideoAccount(wrapper)
    expect(payload.credentials.model_mapping).toEqual(mapping)
    expect(payload.extra.video_provider).toBe('vipprompt')
    expect(payload.extra.base_url).toBe('https://www.vipprompt.cn')
    expect(payload.extra.api_path).toBe('/v1/videos')
    expect(payload.extra.poll_interval_ms).toBe(10000)
  })

  it('saves upstream names for selected models without losing the capability selection', async () => {
    const wrapper = await mountVideoModal()
    await selectXingguang(wrapper)
    await wrapper.get('[data-testid="video-upstream-model-seedance-2.0"]').setValue(' seedance2.0-933-2 ')
    await wrapper.get('[data-testid="video-upstream-model-seedance-2.5"]').setValue('seedance2.5')

    expect(wrapper.find('[data-testid="video-resolution-seedance-2.0-720p"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="video-duration-seedance-2.5-5"]').exists()).toBe(true)
    // Changing providers must not erase explicit model mappings.
    await wrapper.get('[data-testid="video-provider-select"]').setValue('jingyu')
    await wrapper.get('[data-testid="video-provider-select"]').setValue('xingguang')

    const payload = await submitVideoAccount(wrapper)
    expect(payload.credentials.model_mapping).toEqual({
      'seedance-2.0': 'seedance2.0-933-2',
      'seedance-2.5': 'seedance2.5',
    })
    expect(Object.keys(payload.extra.video_model_resolutions)).toEqual(['seedance-2.0', 'seedance-2.5'])
    expect(Object.keys(payload.extra.video_model_durations)).toEqual(['seedance-2.0', 'seedance-2.5'])
  })

  it('omits mappings for deselected models and resets upstream names when reopened', async () => {
    const wrapper = await mountVideoModal()
    await selectXingguang(wrapper)
    await wrapper.get('[data-testid="video-upstream-model-seedance-2.0"]').setValue('seedance2.0-933-2')
    await wrapper.get('[data-testid="video-model-seedance-2.0"]').trigger('click')

    const payload = await submitVideoAccount(wrapper)
    expect(payload.credentials.model_mapping).toEqual({ 'seedance-2.5': 'seedance-2.5' })

    await wrapper.setProps({ show: false })
    await wrapper.setProps({ show: true })
    await flushPromises()
    expect((wrapper.get('[data-testid="video-upstream-model-seedance-2.0"]').element as HTMLInputElement).value).toBe('')
  })
})

it.each(['default', 'direct', 'local', 's3'])('saves video delivery mode %s', async (mode) => {
  const wrapper = await mountVideoModal()
  expect(wrapper.get('[data-testid="video-result-delivery"]').element).toHaveProperty('value', 'default')
  await wrapper.get('[data-testid="video-result-delivery"]').setValue(mode)
  const payload = await submitVideoAccount(wrapper)
  expect(payload.extra.video_result_delivery).toBe(mode)
  wrapper.unmount()
})
