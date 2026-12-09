<template>
  <div class="card p-6" data-testid="aliyun-oss-config-card">
    <div class="mb-4 flex flex-wrap items-start justify-between gap-3">
      <div>
        <div class="flex items-center gap-2">
          <h3 class="text-base font-semibold text-gray-900 dark:text-white">
            阿里云 OSS 统一配置
          </h3>
          <span
            class="rounded px-2 py-0.5 text-xs font-medium"
            :class="
              configured
                ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300'
                : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-400'
            "
          >
            {{ configured ? '已配置' : '未配置' }}
          </span>
        </div>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
          参考素材、上游生成产物缓存与桌面客户端软件安装包共用此阿里云 OSS 配置与同一个私有读写 Bucket，通过各模块的目录前缀与独立传输加速开关分别控制。
        </p>
      </div>
      <button
        type="button"
        class="btn btn-secondary btn-sm"
        :disabled="loading"
        @click="load"
      >
        {{ loading ? '加载中…' : '刷新' }}
      </button>
    </div>

    <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
      <div>
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">
          Region（地域 ID）
        </label>
        <input
          v-model="form.region"
          type="text"
          class="input w-full"
          placeholder="例如 cn-hongkong、cn-hangzhou、ap-southeast-1"
          data-testid="aliyun-oss-region"
        />
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          填写不含 oss- 前缀的地域 ID（带 oss- 前缀会自动归一化）。
        </p>
      </div>

      <div>
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">
          Bucket 名称（全局共用，建议私有读写）
        </label>
        <input
          v-model="form.bucket"
          type="text"
          class="input w-full"
          placeholder="例如 yingzo-storage"
          data-testid="aliyun-oss-bucket"
        />
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          所有读写与分发均通过阿里云 OSS V4 预签名 URL 完成，无需开启公共读。
        </p>
      </div>

      <div>
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">
          AccessKey ID
        </label>
        <input
          v-model="form.access_key_id"
          type="text"
          class="input w-full"
          autocomplete="off"
          data-testid="aliyun-oss-ak"
        />
      </div>

      <div>
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">
          AccessKey Secret
        </label>
        <input
          v-model="form.access_key_secret"
          type="password"
          class="input w-full"
          autocomplete="new-password"
          :placeholder="secretConfigured ? '已保存，留空表示不修改' : '请输入 AccessKey Secret'"
          data-testid="aliyun-oss-sk"
        />
      </div>

      <div>
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">
          标准公网 Endpoint（可选）
        </label>
        <input
          v-model="form.endpoint"
          type="text"
          class="input w-full"
          :placeholder="effectiveEndpointPlaceholder"
          data-testid="aliyun-oss-endpoint"
        />
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          留空自动按 Region 生成（当前生效：{{ effectiveEndpoint || effectiveEndpointPlaceholder }}）。
        </p>
      </div>

      <div>
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">
          传输加速 Endpoint
        </label>
        <select
          v-model="acceleratePreset"
          class="input w-full"
          data-testid="aliyun-oss-accelerate-preset"
          @change="onPresetChange"
        >
          <option value="https://oss-accelerate.aliyuncs.com">
            全球传输加速（https://oss-accelerate.aliyuncs.com）
          </option>
          <option value="https://oss-accelerate-overseas.aliyuncs.com">
            非中国内地传输加速（https://oss-accelerate-overseas.aliyuncs.com）
          </option>
          <option value="custom">自定义加速 Endpoint</option>
        </select>
        <input
          v-if="acceleratePreset === 'custom'"
          v-model="form.accelerate_endpoint"
          type="text"
          class="input mt-2 w-full"
          placeholder="https://oss-accelerate.aliyuncs.com"
          data-testid="aliyun-oss-accelerate-custom"
        />
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          开启任意加速开关前，需先在阿里云 OSS 控制台为该 Bucket 启用「传输加速」。
        </p>
      </div>

      <div>
        <label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">
          默认预签名有效期（分钟）
        </label>
        <input
          v-model.number="form.presign_expiry_minutes"
          type="number"
          min="5"
          max="1440"
          class="input w-full"
          data-testid="aliyun-oss-presign-expiry"
        />
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          范围 5–1440 分钟（默认 60 分钟）；参考素材发给上游拉取时自动保证不少于 120 分钟。
        </p>
      </div>

      <div class="flex items-center">
        <label class="inline-flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
          <input v-model="requireAccelerateOnTest" type="checkbox" data-testid="aliyun-oss-test-acc" />
          <span>测试连通性时要求传输加速链路也必须通过</span>
        </label>
      </div>
    </div>

    <!-- 连通性测试结果明细 -->
    <div
      v-if="testResult"
      class="mt-4 rounded-lg border p-4 text-sm"
      :class="
        testResult.ok
          ? 'border-emerald-200 bg-emerald-50/60 dark:border-emerald-800 dark:bg-emerald-950/30'
          : 'border-rose-200 bg-rose-50/60 dark:border-rose-800 dark:bg-rose-950/30'
      "
      data-testid="aliyun-oss-test-result"
    >
      <div class="font-medium text-gray-900 dark:text-white">
        {{ testResult.ok ? '连通性测试通过' : '连通性测试未通过' }}：{{ testResult.message }}
      </div>
      <div class="mt-3 grid grid-cols-1 gap-3 md:grid-cols-2">
        <div class="rounded border border-gray-200 bg-white/80 p-3 dark:border-dark-600 dark:bg-dark-800/80">
          <div class="flex items-center justify-between text-xs">
            <span class="font-medium text-gray-700 dark:text-gray-300">标准公网链路</span>
            <span
              :class="
                testResult.standard.ok
                  ? 'text-emerald-600 dark:text-emerald-400'
                  : 'text-rose-600 dark:text-rose-400'
              "
            >
              {{ testResult.standard.ok ? `正常 (${testResult.standard.latency_ms} ms)` : '失败' }}
            </span>
          </div>
          <div class="mt-1 truncate text-xs text-gray-500">{{ testResult.standard.endpoint }}</div>
          <div class="mt-1 text-xs text-gray-600 dark:text-gray-400">{{ testResult.standard.message }}</div>
        </div>

        <div
          v-if="testResult.accelerate"
          class="rounded border border-gray-200 bg-white/80 p-3 dark:border-dark-600 dark:bg-dark-800/80"
        >
          <div class="flex items-center justify-between text-xs">
            <span class="font-medium text-gray-700 dark:text-gray-300">传输加速链路</span>
            <span
              :class="
                testResult.accelerate.ok
                  ? 'text-emerald-600 dark:text-emerald-400'
                  : 'text-amber-600 dark:text-amber-400'
              "
            >
              {{ testResult.accelerate.ok ? `正常 (${testResult.accelerate.latency_ms} ms)` : '不可用' }}
            </span>
          </div>
          <div class="mt-1 truncate text-xs text-gray-500">{{ testResult.accelerate.endpoint }}</div>
          <div class="mt-1 text-xs text-gray-600 dark:text-gray-400">{{ testResult.accelerate.message }}</div>
        </div>
      </div>
    </div>

    <div class="mt-4 flex flex-wrap items-center gap-2">
      <button
        type="button"
        class="btn btn-secondary btn-sm"
        :disabled="testing || saving"
        data-testid="aliyun-oss-test-btn"
        @click="testConnectivity"
      >
        {{ testing ? '测试中…' : '测试连通性' }}
      </button>
      <button
        type="button"
        class="btn btn-primary btn-sm"
        :disabled="saving || testing"
        data-testid="aliyun-oss-save-btn"
        @click="save"
      >
        {{ saving ? '保存中…' : '保存阿里云 OSS 配置' }}
      </button>
    </div>
    <TotpStepUpDialog :controller="ossStepUp" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api'
import type { AliyunOSSSettingsView, AliyunOSSTestResult } from '@/api/admin/aliyunOSS'
import { useAppStore } from '@/stores'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { useStepUp, isStepUpCancelled, isStepUpBlocked, stepUpBlockReason } from '@/composables/useStepUp'

const emit = defineEmits<{
  (e: 'updated', view: AliyunOSSSettingsView): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const ossStepUp = useStepUp()

const GLOBAL_ACC = 'https://oss-accelerate.aliyuncs.com'
const OVERSEAS_ACC = 'https://oss-accelerate-overseas.aliyuncs.com'

const loading = ref(false)
const saving = ref(false)
const testing = ref(false)
const configured = ref(false)
const secretConfigured = ref(false)
const effectiveEndpoint = ref('')
const requireAccelerateOnTest = ref(false)
const testResult = ref<AliyunOSSTestResult | null>(null)
const acceleratePreset = ref<string>(GLOBAL_ACC)

const form = reactive({
  region: '',
  bucket: '',
  access_key_id: '',
  access_key_secret: '',
  endpoint: '',
  accelerate_endpoint: GLOBAL_ACC,
  presign_expiry_minutes: 60,
})

const effectiveEndpointPlaceholder = computed(() => {
  const region = form.region.trim().replace(/^oss-/, '')
  return region ? `https://oss-${region}.aliyuncs.com` : 'https://oss-cn-hongkong.aliyuncs.com'
})

function onPresetChange() {
  if (acceleratePreset.value !== 'custom') {
    form.accelerate_endpoint = acceleratePreset.value
  }
}

function applyView(view: AliyunOSSSettingsView) {
  configured.value = view.configured
  secretConfigured.value = view.access_key_secret_configured
  effectiveEndpoint.value = view.effective_endpoint || ''
  form.region = view.region || ''
  form.bucket = view.bucket || ''
  form.access_key_id = view.access_key_id || ''
  form.access_key_secret = ''
  form.endpoint = view.endpoint || ''
  form.accelerate_endpoint = view.accelerate_endpoint || GLOBAL_ACC
  form.presign_expiry_minutes = view.presign_expiry_minutes || 60
  if (form.accelerate_endpoint === GLOBAL_ACC || form.accelerate_endpoint === OVERSEAS_ACC) {
    acceleratePreset.value = form.accelerate_endpoint
  } else {
    acceleratePreset.value = 'custom'
  }
}

function buildPayload() {
  return {
    schema_version: 1,
    region: form.region.trim(),
    bucket: form.bucket.trim(),
    access_key_id: form.access_key_id.trim(),
    access_key_secret: form.access_key_secret.trim(),
    endpoint: form.endpoint.trim(),
    accelerate_endpoint: form.accelerate_endpoint.trim() || GLOBAL_ACC,
    presign_expiry_minutes: Number(form.presign_expiry_minutes) || 60,
  }
}

async function load() {
  if (!adminAPI.aliyunOSS?.getSettings) return
  loading.value = true
  try {
    const view = await adminAPI.aliyunOSS.getSettings()
    applyView(view)
    emit('updated', view)
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || '加载阿里云 OSS 配置失败')
  } finally {
    loading.value = false
  }
}

async function testConnectivity() {
  testing.value = true
  testResult.value = null
  try {
    const res = await adminAPI.aliyunOSS.testSettings({
      ...buildPayload(),
      test_accelerate: requireAccelerateOnTest.value,
    })
    testResult.value = res
    if (res.ok) {
      appStore.showSuccess(res.message || '阿里云 OSS 连通性测试通过')
    } else {
      appStore.showError(res.message || '阿里云 OSS 连通性测试失败')
    }
  } catch (error) {
    appStore.showError((error as { message?: string })?.message || '测试阿里云 OSS 连通性失败')
  } finally {
    testing.value = false
  }
}

async function save() {
  saving.value = true
  try {
    const view = await ossStepUp.run(() => adminAPI.aliyunOSS.updateSettings(buildPayload()))
    applyView(view)
    emit('updated', view)
    appStore.showSuccess('阿里云 OSS 统一配置已保存')
  } catch (error) {
    if (isStepUpCancelled(error)) return
    if (isStepUpBlocked(error)) {
      appStore.showError(
        t(
          stepUpBlockReason(error) === 'STEP_UP_ADMIN_API_KEY_FORBIDDEN'
            ? 'stepUp.adminApiKeyForbidden'
            : 'stepUp.notEnabled',
        ),
      )
      return
    }
    appStore.showError((error as { message?: string })?.message || '保存阿里云 OSS 配置失败')
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
