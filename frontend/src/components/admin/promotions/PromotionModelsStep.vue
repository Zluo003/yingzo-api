<template>
  <div class="space-y-4" data-testid="promotion-step-models">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h4 class="text-sm font-semibold text-gray-900 dark:text-white">
          {{ t('modelPromotions.modelsStep.title') }}
        </h4>
        <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
          {{ t('modelPromotions.modelsStep.hint') }}
        </p>
      </div>
      <span
        class="rounded-full bg-primary-50 px-3 py-1 text-xs font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
        data-testid="promo-selected-models-badge"
      >
        {{ t('modelPromotions.modelsStep.selectedBadge', { count: selectedKeys.size }) }}
      </span>
    </div>

    <!-- 媒体分类 Tabs -->
    <div class="flex flex-wrap items-center gap-2 border-b border-gray-200 dark:border-dark-600">
      <button
        v-for="tab in mediaTabs"
        :key="tab.key"
        type="button"
        class="px-3 py-2 text-xs font-medium transition-colors"
        :class="
          activeMedia === tab.key
            ? 'border-b-2 border-primary-500 text-primary-600 dark:text-primary-400'
            : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'
        "
        :data-testid="`promo-model-tab-${tab.key}`"
        @click="activeMedia = tab.key"
      >
        {{ tab.label }} ({{ tab.count }})
      </button>
    </div>

    <!-- 搜索与批量选择 -->
    <div class="flex flex-wrap items-center gap-2">
      <input
        v-model="searchQuery"
        type="text"
        class="input min-w-[200px] flex-1"
        :placeholder="t('modelPromotions.modelsStep.searchPlaceholder')"
        data-testid="promo-model-search-input"
      />
      <select v-model="platformFilter" class="input w-36">
        <option value="">{{ t('modelPromotions.modelsStep.allPlatforms') }}</option>
        <option v-for="pf in platforms" :key="pf" :value="pf">{{ pf }}</option>
      </select>
      <button
        type="button"
        class="btn btn-secondary btn-sm"
        :disabled="filteredModels.length === 0"
        data-testid="promo-model-select-visible"
        @click="selectVisible"
      >
        {{ t('modelPromotions.modelsStep.selectVisible') }}
      </button>
      <button
        type="button"
        class="btn btn-secondary btn-sm"
        :disabled="filteredModels.length === 0"
        @click="clearVisible"
      >
        {{ t('modelPromotions.modelsStep.clearVisible') }}
      </button>
    </div>

    <div
      v-if="filteredModels.length === 0"
      class="rounded-xl border border-dashed border-gray-200 py-10 text-center text-xs text-gray-400 dark:border-dark-600"
    >
      {{ t('modelPromotions.modelsStep.empty') }}
    </div>

    <div v-else class="grid max-h-[380px] grid-cols-1 gap-2.5 overflow-y-auto pr-1 sm:grid-cols-2 lg:grid-cols-3">
      <label
        v-for="item in filteredModels"
        :key="modelKey(item.platform, item.model_code)"
        class="flex cursor-pointer items-start gap-2.5 rounded-xl border p-3 transition-colors"
        :class="
          selectedKeys.has(modelKey(item.platform, item.model_code))
            ? 'border-primary-500 bg-primary-50/50 dark:border-primary-500 dark:bg-primary-900/20'
            : 'border-gray-200 hover:border-gray-300 dark:border-dark-600 dark:hover:border-dark-500'
        "
        :data-testid="`promo-model-card-${item.platform}-${item.model_code}`"
      >
        <input
          type="checkbox"
          class="mt-0.5"
          :checked="selectedKeys.has(modelKey(item.platform, item.model_code))"
          @change="toggleModel(item)"
        />
        <div class="min-w-0 flex-1">
          <div class="truncate text-sm font-medium text-gray-900 dark:text-white">
            {{ item.model_code }}
          </div>
          <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px] text-gray-500 dark:text-gray-400">
            <span class="rounded bg-gray-100 px-1.5 py-0.5 dark:bg-dark-700">{{ item.platform }}</span>
            <span class="rounded bg-gray-100 px-1.5 py-0.5 dark:bg-dark-700">{{ mediaLabel(item.media_type) }}</span>
            <span
              v-if="!item.enabled"
              class="rounded bg-amber-50 px-1.5 py-0.5 text-amber-700 dark:bg-amber-900/20 dark:text-amber-300"
            >
              {{ t('modelPromotions.modelsStep.disabledTag') }}
            </span>
            <span
              v-if="!item.available"
              class="rounded bg-gray-100 px-1.5 py-0.5 text-gray-400 dark:bg-dark-700"
            >
              {{ t('modelPromotions.modelsStep.unavailableTag') }}
            </span>
          </div>
          <div class="mt-1.5 text-[11px] text-gray-600 dark:text-gray-300">
            {{ priceBrief(item) }}
          </div>
        </div>
      </label>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AgentMediaType } from '@/api/admin/agentModels'
import type { ModelPromotionCatalogItem } from '@/api/admin/modelPromotions'
import type { VideoChannel } from '@/api/admin/videoChannels'
import {
  createModelRuleDraft,
  formatYuan,
  isTokenPricedModel,
  modelKey,
  type ModelRuleDraft
} from './promotionDraft'

const props = defineProps<{
  catalogModels: ModelPromotionCatalogItem[]
  videoChannels: VideoChannel[]
  modelValue: ModelRuleDraft[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: ModelRuleDraft[]): void
}>()

const { t } = useI18n()

const activeMedia = ref<'all' | AgentMediaType>('all')
const searchQuery = ref('')
const platformFilter = ref('')

const selectedKeys = computed(() => new Set(props.modelValue.map((m) => m.key)))

const platforms = computed(() => {
  const set = new Set<string>()
  for (const m of props.catalogModels) set.add(m.platform)
  return [...set].sort()
})

const mediaTabs = computed(() => {
  const countOf = (mt: AgentMediaType) => props.catalogModels.filter((m) => m.media_type === mt).length
  return [
    { key: 'all' as const, label: t('modelPromotions.modelsStep.tabs.all'), count: props.catalogModels.length },
    { key: 'video' as const, label: t('modelPromotions.modelsStep.tabs.video'), count: countOf('video') },
    { key: 'image' as const, label: t('modelPromotions.modelsStep.tabs.image'), count: countOf('image') },
    { key: 'text' as const, label: t('modelPromotions.modelsStep.tabs.text'), count: countOf('text') },
    { key: 'audio' as const, label: t('modelPromotions.modelsStep.tabs.audio'), count: countOf('audio') }
  ]
})

const filteredModels = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return props.catalogModels.filter((m) => {
    if (activeMedia.value !== 'all' && m.media_type !== activeMedia.value) return false
    if (platformFilter.value && m.platform !== platformFilter.value) return false
    if (q && !`${m.model_code} ${m.platform}`.toLowerCase().includes(q)) return false
    return true
  })
})

function mediaLabel(mediaType: AgentMediaType): string {
  switch (mediaType) {
    case 'text':
      return t('modelPromotions.modelsStep.tabs.text')
    case 'image':
      return t('modelPromotions.modelsStep.tabs.image')
    case 'video':
      return t('modelPromotions.modelsStep.tabs.video')
    case 'audio':
      return t('modelPromotions.modelsStep.tabs.audio')
  }
}

function priceBrief(item: ModelPromotionCatalogItem): string {
  if (isTokenPricedModel(item.media_type, item.model_code)) {
    if (item.rate_multiplier == null) return t('modelPromotions.modelsStep.noPrice')
    const base = t('modelPromotions.modelsStep.rateLabel', { rate: item.rate_multiplier })
    const tp = item.public_prices.find((p) => p.unit === 'million_tokens')
    if (tp && tp.input_price != null && tp.output_price != null) {
      return `${base} · ${formatYuan(tp.input_price)} / ${formatYuan(tp.output_price)}`
    }
    return base
  }
  const enabledPrices = (item.prices ?? []).filter((p) => p.enabled !== false && Number.isFinite(p.unit_price))
  if (enabledPrices.length === 0) return t('modelPromotions.modelsStep.noPrice')
  const vals = enabledPrices.map((p) => p.unit_price)
  const min = Math.min(...vals)
  const max = Math.max(...vals)
  const range = min === max ? formatYuan(min) : `${formatYuan(min)} – ${formatYuan(max)}`
  return `${t('modelPromotions.modelsStep.tierSummary', { count: enabledPrices.length })} · ${range}`
}

function toggleModel(item: ModelPromotionCatalogItem): void {
  const key = modelKey(item.platform, item.model_code)
  if (selectedKeys.value.has(key)) {
    emit(
      'update:modelValue',
      props.modelValue.filter((m) => m.key !== key)
    )
    return
  }
  emit('update:modelValue', [...props.modelValue, createModelRuleDraft(item, props.videoChannels)])
}

function selectVisible(): void {
  const next = [...props.modelValue]
  const keys = new Set(next.map((m) => m.key))
  for (const item of filteredModels.value) {
    const k = modelKey(item.platform, item.model_code)
    if (!keys.has(k)) {
      keys.add(k)
      next.push(createModelRuleDraft(item, props.videoChannels))
    }
  }
  emit('update:modelValue', next)
}

function clearVisible(): void {
  const drop = new Set(filteredModels.value.map((m) => modelKey(m.platform, m.model_code)))
  emit(
    'update:modelValue',
    props.modelValue.filter((m) => !drop.has(m.key))
  )
}
</script>
