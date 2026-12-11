<template>
  <div class="mt-5 space-y-4" data-testid="generated-storage-settings">
    <label class="inline-flex items-center gap-2 text-sm text-gray-900 dark:text-white">
      <input v-model="config.async_images_enabled" type="checkbox" data-testid="async-images-enabled" />
      {{ t('admin.backup.imageStorage.enabled') }}
    </label>
    <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('admin.assetStorage.generated.asyncHint') }}</p>
    <label class="flex items-center gap-2 text-sm"><input v-model="config.async_music_enabled" type="checkbox" data-testid="async-music-enabled" />{{ t('suno.enabled') }}</label>
    <p class="text-sm text-gray-500">{{ t('suno.asyncHint') }}</p>
    <p v-if="migrationPending" class="rounded-lg bg-amber-50 p-3 text-sm text-amber-900 dark:bg-amber-950 dark:text-amber-200">{{ t('admin.assetStorage.generated.migrationHint') }}</p>
    <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
      <label class="space-y-1 text-sm text-gray-600 dark:text-gray-400">
        <span>{{ t('admin.assetStorage.backend.label') }}</span>
        <select v-model="config.backend" class="input w-full" data-testid="generated-storage-backend">
          <option value="local">{{ t('admin.assetStorage.backend.local') }}</option>
          <option value="s3">S3 / R2</option>
          <option value="oss">{{ t('admin.assetStorage.backend.oss') }}</option>
        </select>
      </label>
      <label class="space-y-1 text-sm text-gray-600 dark:text-gray-400">
        <span>{{ t('admin.assetStorage.backend.localDirLabel') }}</span>
        <input v-model="config.local_dir" class="input w-full" :placeholder="t('admin.assetStorage.backend.localDirPlaceholder')" />
      </label>
      <template v-if="config.backend === 'oss'">
        <label class="space-y-1 text-sm text-gray-600 dark:text-gray-400">
          <span>生成产物 OSS 对象前缀</span>
          <input v-model="ossPrefix" class="input w-full" placeholder="generated/" data-testid="generated-oss-prefix" />
        </label>
        <label class="space-y-1 text-sm text-gray-600 dark:text-gray-400">
          <span>{{ t('admin.backup.imageStorage.presignExpiryHours') }}</span>
          <input v-model.number="config.presign_expiry_hours" class="input w-full" type="number" min="1" max="168" />
        </label>
        <div class="space-y-2 md:col-span-2 rounded-lg border border-blue-200 bg-blue-50/40 p-3 dark:border-blue-900/60 dark:bg-blue-950/20">
          <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
            <input v-model="ossIngestAccelerate" type="checkbox" data-testid="generated-oss-ingest-accelerate" />
            <span>yingzo-api 从上游捞回产物写入 OSS 开启传输加速</span>
          </label>
          <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
            <input v-model="ossDeliveryAccelerate" type="checkbox" data-testid="generated-oss-delivery-accelerate" />
            <span>yingzo-api 将存储的上游产物发给下游开启传输加速（私有预签名直连 OSS 下载）</span>
          </label>
          <p class="text-xs text-blue-800 dark:text-blue-200">
            复用顶部「阿里云 OSS 统一配置」的私有 Bucket；产物缓存严格遵循下方「保存时长（小时）」与「最大容量」，到期由后台每 10 分钟定时任务自动物理删除 OSS 对象。
          </p>
        </div>
      </template>
      <template v-if="config.backend === 's3'">
        <label v-for="field in s3Fields" :key="field.key" class="space-y-1 text-sm text-gray-600 dark:text-gray-400">
          <span>{{ t(field.label) }}</span>
          <input v-model="config.s3[field.key]" class="input w-full" :type="field.key === 'secret_access_key' ? 'password' : 'text'" :autocomplete="field.key === 'secret_access_key' ? 'new-password' : 'off'" :placeholder="field.key === 'secret_access_key' && config.secret_access_key_configured ? t('admin.backup.s3.secretConfigured') : ''" />
        </label>
        <label class="space-y-1 text-sm text-gray-600 dark:text-gray-400">
          <span>{{ t('admin.backup.imageStorage.presignExpiryHours') }}</span>
          <input v-model.number="config.presign_expiry_hours" class="input w-full" type="number" min="1" max="168" />
        </label>
        <label class="flex items-center gap-2 text-sm text-gray-600 dark:text-gray-400">
          <input v-model="config.s3.force_path_style" type="checkbox" />{{ t('admin.backup.s3.forcePathStyle') }}
        </label>
        <p class="text-sm text-gray-500 md:col-span-2">{{ t('admin.assetStorage.generated.directDownloadHint') }}</p>
      </template>
    </div>
  </div>
</template>
<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { GeneratedOSSConfig, GeneratedStorageConfig } from '@/api/admin/fileStorage'
defineProps<{ migrationPending?: boolean }>()
const config = defineModel<GeneratedStorageConfig>('config', { required: true })
const { t } = useI18n()
const defaultOSSConfig = (): GeneratedOSSConfig => ({
  prefix: 'generated/',
  ingest_accelerate: false,
  delivery_accelerate: false,
})
watch(
  () => config.value,
  (current) => {
    if (!current.oss) {
      current.oss = defaultOSSConfig()
    }
  },
  { immediate: true },
)
const ossPrefix = computed({
  get: () => config.value.oss?.prefix ?? 'generated/',
  set: (value: string) => {
    config.value.oss = { ...(config.value.oss ?? defaultOSSConfig()), prefix: value }
  },
})
const ossIngestAccelerate = computed({
  get: () => Boolean(config.value.oss?.ingest_accelerate),
  set: (value: boolean) => {
    config.value.oss = { ...(config.value.oss ?? defaultOSSConfig()), ingest_accelerate: value }
  },
})
const ossDeliveryAccelerate = computed({
  get: () => Boolean(config.value.oss?.delivery_accelerate),
  set: (value: boolean) => {
    config.value.oss = { ...(config.value.oss ?? defaultOSSConfig()), delivery_accelerate: value }
  },
})
const s3Fields = [
  { key: 'bucket', label: 'admin.backup.imageStorage.bucket' },
  { key: 'prefix', label: 'admin.backup.imageStorage.prefix' },
  { key: 'endpoint', label: 'admin.backup.s3.endpoint' },
  { key: 'region', label: 'admin.backup.s3.region' },
  { key: 'access_key_id', label: 'admin.backup.s3.accessKeyId' },
  { key: 'secret_access_key', label: 'admin.backup.s3.secretAccessKey' },
  { key: 'custom_domain', label: 'admin.backup.imageStorage.publicBaseUrl' },
] as const
</script>
