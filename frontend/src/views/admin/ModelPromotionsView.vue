<template>
  <AppLayout>
    <div class="space-y-6" data-testid="model-promotions-view">
      <!-- 顶部概览与统计 -->
      <div class="card p-6">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div>
            <h3 class="text-base font-semibold text-gray-900 dark:text-white">
              {{ t('modelPromotions.title') }}
            </h3>
            <p class="mt-1 max-w-3xl text-sm text-gray-500 dark:text-gray-400">
              {{ t('modelPromotions.description') }}
            </p>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="loading"
              data-testid="promo-refresh-btn"
              @click="loadAll"
            >
              {{ loading ? t('common.loading') : t('common.refresh') }}
            </button>
            <button
              type="button"
              class="btn btn-primary btn-sm"
              data-testid="promo-create-btn"
              @click="openCreate"
            >
              {{ t('modelPromotions.createButton') }}
            </button>
          </div>
        </div>

        <div class="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-4">
          <div class="rounded-lg border border-gray-200 p-3 dark:border-dark-600">
            <div class="text-xs text-gray-500 dark:text-gray-400">{{ t('modelPromotions.stats.total') }}</div>
            <div class="mt-1 text-lg font-semibold text-gray-900 dark:text-white">{{ stats.total }}</div>
          </div>
          <div class="rounded-lg border border-green-200 bg-green-50/40 p-3 dark:border-green-800/50 dark:bg-green-900/15">
            <div class="text-xs text-green-700 dark:text-green-400">{{ t('modelPromotions.stats.active') }}</div>
            <div class="mt-1 text-lg font-semibold text-green-700 dark:text-green-300">{{ stats.active }}</div>
          </div>
          <div class="rounded-lg border border-blue-200 bg-blue-50/40 p-3 dark:border-blue-800/50 dark:bg-blue-900/15">
            <div class="text-xs text-blue-700 dark:text-blue-400">{{ t('modelPromotions.stats.scheduled') }}</div>
            <div class="mt-1 text-lg font-semibold text-blue-700 dark:text-blue-300">{{ stats.scheduled }}</div>
          </div>
          <div class="rounded-lg border border-gray-200 p-3 dark:border-dark-600">
            <div class="text-xs text-gray-500 dark:text-gray-400">{{ t('modelPromotions.stats.inactive') }}</div>
            <div class="mt-1 text-lg font-semibold text-gray-700 dark:text-gray-300">
              {{ stats.expired + stats.disabled }}
            </div>
          </div>
        </div>

        <p
          v-if="errorMessage"
          class="mt-4 rounded-lg bg-red-50 p-3 text-sm text-red-600 dark:bg-red-900/20 dark:text-red-400"
          role="alert"
        >
          {{ errorMessage }}
        </p>
        <p
          v-if="successMessage"
          class="mt-4 rounded-lg bg-green-50 p-3 text-sm text-green-600 dark:bg-green-900/20 dark:text-green-400"
          role="status"
        >
          {{ successMessage }}
        </p>
      </div>

      <!-- 筛选与列表 -->
      <div class="card p-6">
        <div class="mb-4 flex flex-wrap items-center gap-3">
          <input
            v-model="searchQuery"
            type="text"
            class="input min-w-[240px] flex-1 sm:max-w-sm"
            :placeholder="t('modelPromotions.searchPlaceholder')"
            data-testid="promo-list-search"
            @input="scheduleSearch"
          />
          <select
            v-model="statusFilter"
            class="input w-40"
            data-testid="promo-status-filter"
            @change="loadPromotions(1)"
          >
            <option value="">{{ t('modelPromotions.status.all') }}</option>
            <option value="active">{{ t('modelPromotions.status.active') }}</option>
            <option value="scheduled">{{ t('modelPromotions.status.scheduled') }}</option>
            <option value="expired">{{ t('modelPromotions.status.expired') }}</option>
            <option value="disabled">{{ t('modelPromotions.status.disabled') }}</option>
          </select>
        </div>

        <div v-if="loading && items.length === 0" class="py-12 text-center text-sm text-gray-400">
          {{ t('common.loading') }}
        </div>

        <div
          v-else-if="items.length === 0"
          class="rounded-xl border border-dashed border-gray-200 py-14 text-center dark:border-dark-600"
        >
          <p class="text-sm font-medium text-gray-700 dark:text-gray-200">
            {{ t('modelPromotions.emptyTitle') }}
          </p>
          <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
            {{ t('modelPromotions.emptyHint') }}
          </p>
        </div>

        <div v-else class="overflow-x-auto">
          <table class="min-w-full text-sm">
            <thead>
              <tr class="border-b border-gray-200 text-left text-xs text-gray-500 dark:border-dark-600 dark:text-gray-400">
                <th class="py-2.5 pr-4">{{ t('modelPromotions.columns.name') }}</th>
                <th class="py-2.5 pr-4">{{ t('modelPromotions.columns.status') }}</th>
                <th class="py-2.5 pr-4">{{ t('modelPromotions.columns.enabled') }}</th>
                <th class="py-2.5 pr-4">{{ t('modelPromotions.columns.users') }}</th>
                <th class="py-2.5 pr-4">{{ t('modelPromotions.columns.models') }}</th>
                <th class="py-2.5 pr-4">{{ t('modelPromotions.columns.window') }}</th>
                <th class="py-2.5 text-right">{{ t('modelPromotions.columns.actions') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr
                v-for="item in items"
                :key="item.id"
                class="align-top"
                :data-testid="`promo-row-${item.id}`"
              >
                <td class="py-3 pr-4">
                  <div class="font-medium text-gray-900 dark:text-white">{{ item.name }}</div>
                  <div v-if="item.notes" class="mt-0.5 max-w-xs truncate text-xs text-gray-500 dark:text-gray-400" :title="item.notes">
                    {{ item.notes }}
                  </div>
                </td>
                <td class="py-3 pr-4 whitespace-nowrap">
                  <span :class="statusBadgeClass(item.status)">
                    {{ statusLabel(item.status) }}
                  </span>
                </td>
                <td class="py-3 pr-4">
                  <Toggle
                    :model-value="item.enabled"
                    :data-testid="`promo-row-toggle-${item.id}`"
                    @update:model-value="(val: boolean) => handleToggle(item, val)"
                  />
                </td>
                <td class="py-3 pr-4">
                  <div class="text-xs font-medium text-gray-800 dark:text-gray-200">
                    {{ t('modelPromotions.summary.userCount', { count: item.user_ids.length }) }}
                  </div>
                  <div class="mt-1 flex max-w-[200px] flex-wrap gap-1">
                    <span
                      v-for="u in item.users.slice(0, 2)"
                      :key="u.id"
                      class="max-w-full truncate rounded bg-gray-100 px-1.5 py-0.5 text-[11px] text-gray-600 dark:bg-dark-700 dark:text-gray-300"
                    >
                      {{ u.email || u.username || `#${u.id}` }}
                    </span>
                    <span
                      v-if="item.user_ids.length > 2"
                      class="rounded bg-gray-100 px-1.5 py-0.5 text-[11px] text-gray-500 dark:bg-dark-700 dark:text-gray-400"
                    >
                      {{ t('modelPromotions.summary.noMoreUsers', { count: item.user_ids.length - 2 }) }}
                    </span>
                  </div>
                </td>
                <td class="py-3 pr-4">
                  <div class="text-xs font-medium text-gray-800 dark:text-gray-200">
                    {{ t('modelPromotions.summary.modelCount', { count: item.models.length }) }}
                  </div>
                  <div class="mt-1 flex max-w-xs flex-wrap gap-1">
                    <span
                      v-for="m in item.models.slice(0, 3)"
                      :key="`${m.platform}:${m.model_code}`"
                      class="rounded bg-primary-50 px-1.5 py-0.5 text-[11px] text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
                    >
                      {{ m.model_code }} ({{ modelRuleBadge(m) }})
                    </span>
                    <span
                      v-if="item.models.length > 3"
                      class="rounded bg-gray-100 px-1.5 py-0.5 text-[11px] text-gray-500 dark:bg-dark-700"
                    >
                      +{{ item.models.length - 3 }}
                    </span>
                  </div>
                </td>
                <td class="py-3 pr-4 whitespace-nowrap text-xs text-gray-600 dark:text-gray-300">
                  <div>{{ formatDateTime(item.starts_at) }}</div>
                  <div class="text-gray-400">~ {{ formatDateTime(item.ends_at) }}</div>
                  <div v-if="windowHint(item)" class="mt-0.5 text-[11px] text-primary-600 dark:text-primary-400">
                    {{ windowHint(item) }}
                  </div>
                </td>
                <td class="py-3 text-right whitespace-nowrap">
                  <div class="inline-flex items-center gap-3 text-xs">
                    <button
                      type="button"
                      class="text-primary-600 hover:underline dark:text-primary-400"
                      :data-testid="`promo-edit-${item.id}`"
                      @click="openEdit(item)"
                    >
                      {{ t('modelPromotions.actions.edit') }}
                    </button>
                    <button
                      type="button"
                      class="text-gray-600 hover:underline dark:text-gray-300"
                      :data-testid="`promo-clone-${item.id}`"
                      @click="openClone(item)"
                    >
                      {{ t('modelPromotions.actions.clone') }}
                    </button>
                    <button
                      type="button"
                      class="text-red-500 hover:underline"
                      :data-testid="`promo-delete-${item.id}`"
                      @click="deleteTarget = item"
                    >
                      {{ t('modelPromotions.actions.delete') }}
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div v-if="total > pageSize" class="mt-4 flex items-center justify-between border-t border-gray-100 pt-3 text-xs text-gray-500 dark:border-dark-700">
          <span>{{ page }} / {{ Math.ceil(total / pageSize) }} ({{ total }})</span>
          <div class="flex items-center gap-2">
            <button
              type="button"
              class="btn btn-secondary btn-xs"
              :disabled="page <= 1 || loading"
              @click="loadPromotions(page - 1)"
            >
              {{ t('modelPromotions.actions.prev') }}
            </button>
            <button
              type="button"
              class="btn btn-secondary btn-xs"
              :disabled="page >= Math.ceil(total / pageSize) || loading"
              @click="loadPromotions(page + 1)"
            >
              {{ t('modelPromotions.actions.next') }}
            </button>
          </div>
        </div>
      </div>

      <!-- 四步配置弹窗 -->
      <PromotionEditorModal
        :show="editorOpen"
        v-model:draft="editorDraft"
        :catalog-models="catalogModels"
        :catalog-map="catalogMap"
        :video-channels="videoChannels"
        :saving="saving"
        :server-error="editorError"
        @close="editorOpen = false"
        @save="handleSave"
      />

      <!-- 删除确认 -->
      <ConfirmDialog
        :show="deleteTarget !== null"
        :title="t('modelPromotions.deleteTitle')"
        :message="deleteTarget ? t('modelPromotions.deleteMessage', { name: deleteTarget.name }) : ''"
        :danger="true"
        @confirm="confirmDelete"
        @cancel="deleteTarget = null"
      />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Toggle from '@/components/common/Toggle.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import PromotionEditorModal from '@/components/admin/promotions/PromotionEditorModal.vue'
import {
  createDraftFromPromotion,
  createEmptyDraft,
  formatRatioFold,
  modelKey,
  type PromotionEditorDraft
} from '@/components/admin/promotions/promotionDraft'
import { adminAPI } from '@/api'
import type {
  ModelPromotion,
  ModelPromotionCatalogItem,
  ModelPromotionModelRule,
  ModelPromotionStats,
  PromotionStatus,
  SaveModelPromotionPayload
} from '@/api/admin/modelPromotions'
import type { VideoChannel } from '@/api/admin/videoChannels'

const { t, locale } = useI18n()

const loading = ref(false)
const saving = ref(false)
const errorMessage = ref('')
const successMessage = ref('')
const editorError = ref('')

const searchQuery = ref('')
const statusFilter = ref<PromotionStatus | ''>('')
const page = ref(1)
const pageSize = 20
const total = ref(0)
const items = ref<ModelPromotion[]>([])
const stats = reactive<ModelPromotionStats>({
  total: 0,
  active: 0,
  scheduled: 0,
  expired: 0,
  disabled: 0
})

const catalogModels = ref<ModelPromotionCatalogItem[]>([])
const videoChannels = ref<VideoChannel[]>([])
const catalogMap = computed(() => {
  const map = new Map<string, ModelPromotionCatalogItem>()
  for (const m of catalogModels.value) {
    map.set(modelKey(m.platform, m.model_code), m)
  }
  return map
})

const editorOpen = ref(false)
const editorDraft = ref<PromotionEditorDraft>(createEmptyDraft())
const deleteTarget = ref<ModelPromotion | null>(null)

let searchTimer: ReturnType<typeof setTimeout> | null = null

function scheduleSearch(): void {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    void loadPromotions(1)
  }, 250)
}

async function loadCatalog(): Promise<void> {
  try {
    const res = await adminAPI.modelPromotions.getCatalog()
    catalogModels.value = res.models ?? []
    videoChannels.value = res.video_channels ?? []
  } catch (err: unknown) {
    errorMessage.value = err instanceof Error ? err.message : t('modelPromotions.catalogLoadFailed')
  }
}

async function loadPromotions(targetPage = page.value): Promise<void> {
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await adminAPI.modelPromotions.list({
      page: targetPage,
      page_size: pageSize,
      search: searchQuery.value.trim() || undefined,
      status: statusFilter.value || undefined
    })
    items.value = res.items ?? []
    total.value = res.total ?? 0
    page.value = res.page ?? targetPage
    stats.total = res.stats?.total ?? 0
    stats.active = res.stats?.active ?? 0
    stats.scheduled = res.stats?.scheduled ?? 0
    stats.expired = res.stats?.expired ?? 0
    stats.disabled = res.stats?.disabled ?? 0
  } catch (err: unknown) {
    errorMessage.value = err instanceof Error ? err.message : t('modelPromotions.loadFailed')
  } finally {
    loading.value = false
  }
}

async function loadAll(): Promise<void> {
  await Promise.all([loadCatalog(), loadPromotions(1)])
}

async function ensureCatalogLoaded(): Promise<void> {
  if (catalogModels.value.length === 0) {
    await loadCatalog()
  }
}

async function openCreate(): Promise<void> {
  editorError.value = ''
  await ensureCatalogLoaded()
  editorDraft.value = createEmptyDraft()
  editorOpen.value = true
}

async function openEdit(item: ModelPromotion): Promise<void> {
  editorError.value = ''
  await ensureCatalogLoaded()
  editorDraft.value = createDraftFromPromotion(item, catalogMap.value, videoChannels.value, false)
  editorOpen.value = true
}

async function openClone(item: ModelPromotion): Promise<void> {
  editorError.value = ''
  await ensureCatalogLoaded()
  editorDraft.value = createDraftFromPromotion(
    item,
    catalogMap.value,
    videoChannels.value,
    true,
    t('modelPromotions.cloneSuffix')
  )
  editorOpen.value = true
}

async function handleSave(payload: SaveModelPromotionPayload): Promise<void> {
  saving.value = true
  editorError.value = ''
  successMessage.value = ''
  try {
    if (editorDraft.value.id !== null) {
      await adminAPI.modelPromotions.update(editorDraft.value.id, payload)
      successMessage.value = t('modelPromotions.saveSuccess')
    } else {
      await adminAPI.modelPromotions.create(payload)
      successMessage.value = t('modelPromotions.createSuccess')
    }
    editorOpen.value = false
    await loadPromotions(1)
  } catch (err: unknown) {
    editorError.value = err instanceof Error ? err.message : t('modelPromotions.saveFailed')
  } finally {
    saving.value = false
  }
}

async function handleToggle(item: ModelPromotion, enabled: boolean): Promise<void> {
  errorMessage.value = ''
  successMessage.value = ''
  try {
    await adminAPI.modelPromotions.setEnabled(item.id, enabled)
    successMessage.value = t('modelPromotions.toggleSuccess')
    await loadPromotions(page.value)
  } catch (err: unknown) {
    errorMessage.value = err instanceof Error ? err.message : t('modelPromotions.toggleFailed')
  }
}

async function confirmDelete(): Promise<void> {
  const target = deleteTarget.value
  if (!target) return
  deleteTarget.value = null
  errorMessage.value = ''
  successMessage.value = ''
  try {
    await adminAPI.modelPromotions.remove(target.id)
    successMessage.value = t('modelPromotions.deleteSuccess')
    await loadPromotions(1)
  } catch (err: unknown) {
    errorMessage.value = err instanceof Error ? err.message : t('modelPromotions.deleteFailed')
  }
}

function statusLabel(status: PromotionStatus): string {
  switch (status) {
    case 'active':
      return t('modelPromotions.status.active')
    case 'scheduled':
      return t('modelPromotions.status.scheduled')
    case 'expired':
      return t('modelPromotions.status.expired')
    case 'disabled':
      return t('modelPromotions.status.disabled')
  }
}

function statusBadgeClass(status: PromotionStatus): string {
  const base = 'inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium'
  switch (status) {
    case 'active':
      return `${base} bg-green-50 text-green-700 dark:bg-green-900/30 dark:text-green-300`
    case 'scheduled':
      return `${base} bg-blue-50 text-blue-700 dark:bg-blue-900/30 dark:text-blue-300`
    case 'expired':
      return `${base} bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400`
    case 'disabled':
      return `${base} bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300`
  }
}

function modelRuleBadge(m: ModelPromotionModelRule): string {
  if ((m.tiers?.length ?? 0) > 0) {
    return t('modelPromotions.summary.tierCount', { count: m.tiers.length })
  }
  if (m.default_discount_ratio != null) {
    if (m.default_discount_ratio === 0) return t('modelPromotions.summary.free')
    return t('modelPromotions.summary.ratioOff', { fold: formatRatioFold(m.default_discount_ratio, locale.value) })
  }
  return t('modelPromotions.summary.mixed')
}

function formatDateTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString(locale.value === 'zh' ? 'zh-CN' : 'en-US', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  })
}

function windowHint(item: ModelPromotion): string {
  const now = Date.now()
  if (item.status === 'active') {
    const diffMin = Math.max(1, Math.ceil((new Date(item.ends_at).getTime() - now) / 60000))
    if (diffMin >= 1440) return t('modelPromotions.summary.remainingDays', { count: Math.ceil(diffMin / 1440) })
    if (diffMin >= 60) return t('modelPromotions.summary.remainingHours', { count: Math.ceil(diffMin / 60) })
    return t('modelPromotions.summary.remainingMinutes', { count: diffMin })
  }
  if (item.status === 'scheduled') {
    const diffMin = Math.max(1, Math.ceil((new Date(item.starts_at).getTime() - now) / 60000))
    if (diffMin >= 1440) return t('modelPromotions.summary.startsInDays', { count: Math.ceil(diffMin / 1440) })
    if (diffMin >= 60) return t('modelPromotions.summary.startsInHours', { count: Math.ceil(diffMin / 60) })
    return t('modelPromotions.summary.startsInMinutes', { count: diffMin })
  }
  return ''
}

onMounted(() => {
  void loadAll()
})

onBeforeUnmount(() => {
  if (searchTimer) clearTimeout(searchTimer)
})
</script>
