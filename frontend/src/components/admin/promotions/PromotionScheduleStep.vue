<template>
  <div class="space-y-5" data-testid="promotion-step-schedule">
    <div>
      <h4 class="text-sm font-semibold text-gray-900 dark:text-white">
        {{ t('modelPromotions.scheduleStep.title') }}
      </h4>
      <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
        {{ t('modelPromotions.scheduleStep.hint') }}
      </p>
    </div>

    <div class="grid grid-cols-1 gap-4 rounded-xl border border-gray-200 p-4 dark:border-dark-600 sm:grid-cols-2">
      <label class="block space-y-1.5">
        <span class="text-xs font-medium text-gray-700 dark:text-gray-200">
          {{ t('modelPromotions.scheduleStep.startsAt') }}
        </span>
        <input
          :value="draft.starts_at_local"
          type="datetime-local"
          class="input w-full"
          data-testid="promo-starts-at"
          @input="patchDraft({ starts_at_local: ($event.target as HTMLInputElement).value })"
        />
      </label>
      <label class="block space-y-1.5">
        <span class="text-xs font-medium text-gray-700 dark:text-gray-200">
          {{ t('modelPromotions.scheduleStep.endsAt') }}
        </span>
        <input
          :value="draft.ends_at_local"
          type="datetime-local"
          class="input w-full"
          data-testid="promo-ends-at"
          @input="patchDraft({ ends_at_local: ($event.target as HTMLInputElement).value })"
        />
      </label>

      <div class="flex flex-wrap items-center gap-2 sm:col-span-2">
        <button type="button" class="btn btn-secondary btn-xs" @click="startNow">
          {{ t('modelPromotions.scheduleStep.quickStartNow') }}
        </button>
        <button type="button" class="btn btn-secondary btn-xs" @click="setDurationDays(1)">
          {{ t('modelPromotions.scheduleStep.quickDuration1d') }}
        </button>
        <button type="button" class="btn btn-secondary btn-xs" @click="setDurationDays(3)">
          {{ t('modelPromotions.scheduleStep.quickDuration3d') }}
        </button>
        <button type="button" class="btn btn-secondary btn-xs" @click="setDurationDays(7)">
          {{ t('modelPromotions.scheduleStep.quickDuration7d') }}
        </button>
        <button type="button" class="btn btn-secondary btn-xs" @click="setDurationDays(30)">
          {{ t('modelPromotions.scheduleStep.quickDuration30d') }}
        </button>
        <span class="ml-auto text-[11px] text-gray-400">
          {{ t('modelPromotions.scheduleStep.timezoneNote', { tz: browserTimezone }) }}
        </span>
      </div>

      <div class="flex items-center justify-between gap-3 border-t border-gray-100 pt-3 dark:border-dark-700 sm:col-span-2">
        <div>
          <div class="text-xs font-medium text-gray-900 dark:text-white">
            {{ t('modelPromotions.scheduleStep.enableLabel') }}
          </div>
          <div class="text-[11px] text-gray-500 dark:text-gray-400">
            {{ t('modelPromotions.scheduleStep.enableHint') }}
          </div>
        </div>
        <Toggle
          :model-value="draft.enabled"
          data-testid="promo-enabled-toggle"
          @update:model-value="patchDraft({ enabled: $event })"
        />
      </div>
    </div>

    <!-- 活动配置总览 -->
    <div class="rounded-xl border border-gray-200 bg-gray-50/70 p-4 text-xs dark:border-dark-600 dark:bg-dark-700/30">
      <h5 class="mb-3 font-semibold text-gray-900 dark:text-white">
        {{ t('modelPromotions.scheduleStep.reviewTitle') }}
      </h5>
      <dl class="space-y-2">
        <div class="flex flex-wrap justify-between gap-2">
          <dt class="text-gray-500 dark:text-gray-400">{{ t('modelPromotions.scheduleStep.reviewName') }}</dt>
          <dd class="font-medium text-gray-900 dark:text-white">{{ draft.name.trim() || '—' }}</dd>
        </div>
        <div class="flex flex-wrap justify-between gap-2">
          <dt class="text-gray-500 dark:text-gray-400">{{ t('modelPromotions.scheduleStep.reviewUsers') }}</dt>
          <dd class="font-medium text-gray-900 dark:text-white">
            {{ t('modelPromotions.summary.userCount', { count: draft.users.length }) }}
          </dd>
        </div>
        <div class="flex flex-wrap justify-between gap-2">
          <dt class="text-gray-500 dark:text-gray-400">{{ t('modelPromotions.scheduleStep.reviewModels') }}</dt>
          <dd class="flex max-w-xl flex-wrap justify-end gap-1.5">
            <span
              v-for="m in draft.models"
              :key="m.key"
              class="rounded bg-white px-2 py-0.5 text-[11px] text-gray-700 shadow-sm ring-1 ring-gray-200 dark:bg-dark-800 dark:text-gray-200 dark:ring-dark-600"
            >
              {{ m.model_code }} · {{ summarizeRule(m) }}
            </span>
          </dd>
        </div>
        <div class="flex flex-wrap justify-between gap-2">
          <dt class="text-gray-500 dark:text-gray-400">{{ t('modelPromotions.scheduleStep.reviewWindow') }}</dt>
          <dd class="font-mono text-[11px] text-gray-900 dark:text-white">
            {{ formatLocal(draft.starts_at_local) }} ~ {{ formatLocal(draft.ends_at_local) }}
          </dd>
        </div>
      </dl>
      <p class="mt-3 border-t border-gray-200 pt-2 text-[11px] text-gray-500 dark:border-dark-600 dark:text-gray-400">
        {{ t('modelPromotions.scheduleStep.reviewConflictRule') }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import {
  formatRatioFold,
  isTokenPricedModel,
  parseFiniteNumber,
  toDatetimeLocalValue,
  type ModelRuleDraft,
  type PromotionEditorDraft
} from './promotionDraft'

const props = defineProps<{
  draft: PromotionEditorDraft
}>()

const emit = defineEmits<{
  (e: 'update:draft', value: PromotionEditorDraft): void
}>()

function patchDraft(patch: Partial<PromotionEditorDraft>): void {
  emit('update:draft', { ...props.draft, ...patch })
}

const { t, locale } = useI18n()
const browserTimezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'Local'

function startNow(): void {
  const now = new Date()
  now.setSeconds(0, 0)
  const prevStart = new Date(props.draft.starts_at_local)
  const prevEnd = new Date(props.draft.ends_at_local)
  const duration =
    !Number.isNaN(prevStart.getTime()) && !Number.isNaN(prevEnd.getTime()) && prevEnd > prevStart
      ? prevEnd.getTime() - prevStart.getTime()
      : 7 * 24 * 60 * 60 * 1000
  patchDraft({
    starts_at_local: toDatetimeLocalValue(now),
    ends_at_local: toDatetimeLocalValue(new Date(now.getTime() + duration))
  })
}

function setDurationDays(days: number): void {
  const start = new Date(props.draft.starts_at_local)
  const base = Number.isNaN(start.getTime()) ? new Date() : start
  base.setSeconds(0, 0)
  patchDraft({
    starts_at_local: toDatetimeLocalValue(base),
    ends_at_local: toDatetimeLocalValue(new Date(base.getTime() + days * 24 * 60 * 60 * 1000))
  })
}

function formatLocal(raw: string): string {
  if (!raw) return '—'
  const d = new Date(raw)
  return Number.isNaN(d.getTime()) ? raw : d.toLocaleString()
}

function summarizeRule(m: ModelRuleDraft): string {
  if (isTokenPricedModel(m.media_type, m.model_code) || m.granularity === 'uniform') {
    const r = parseFiniteNumber(m.default_discount_ratio)
    if (r === null) return '—'
    if (r === 0) return t('modelPromotions.summary.free')
    return t('modelPromotions.summary.ratioOff', { fold: formatRatioFold(r, locale.value) })
  }
  const activeCount = m.tiers.filter((x) => x.enabled).length
  if (activeCount > 0) {
    return t('modelPromotions.summary.tierCount', { count: activeCount })
  }
  const r = parseFiniteNumber(m.default_discount_ratio)
  if (r !== null) {
    return r === 0
      ? t('modelPromotions.summary.free')
      : t('modelPromotions.summary.ratioOff', { fold: formatRatioFold(r, locale.value) })
  }
  return t('modelPromotions.summary.mixed')
}
</script>
