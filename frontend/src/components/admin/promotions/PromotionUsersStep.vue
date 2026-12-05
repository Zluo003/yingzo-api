<template>
  <div class="space-y-4" data-testid="promotion-step-users">
    <div>
      <h4 class="text-sm font-semibold text-gray-900 dark:text-white">
        {{ t('modelPromotions.usersStep.title') }}
      </h4>
      <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
        {{ t('modelPromotions.usersStep.hint') }}
      </p>
    </div>

    <div class="grid grid-cols-1 gap-4 lg:grid-cols-12">
      <!-- 左侧：搜索选择 + 批量粘贴 -->
      <div class="space-y-4 lg:col-span-7">
        <div class="rounded-xl border border-gray-200 p-4 dark:border-dark-600">
          <div class="flex flex-wrap items-center gap-2">
            <input
              v-model="searchQuery"
              type="text"
              class="input flex-1 min-w-[180px]"
              :placeholder="t('modelPromotions.usersStep.searchPlaceholder')"
              data-testid="promo-user-search-input"
              @keyup.enter="searchUsers(1)"
            />
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :disabled="loadingUsers"
              data-testid="promo-user-search-btn"
              @click="searchUsers(1)"
            >
              {{ loadingUsers ? t('common.loading') : t('modelPromotions.usersStep.searchButton') }}
            </button>
            <button
              v-if="searchResults.length > 0"
              type="button"
              class="btn btn-secondary btn-sm"
              data-testid="promo-user-select-page"
              @click="selectAllOnPage"
            >
              {{ t('modelPromotions.usersStep.selectPage') }}
            </button>
          </div>

          <div
            v-if="searchResults.length === 0 && !loadingUsers"
            class="mt-3 rounded-lg border border-dashed border-gray-200 py-6 text-center text-xs text-gray-400 dark:border-dark-600"
          >
            {{ t('modelPromotions.usersStep.noResults') }}
          </div>

          <div
            v-else
            class="mt-3 max-h-60 divide-y divide-gray-100 overflow-y-auto rounded-lg border border-gray-200 dark:divide-dark-700 dark:border-dark-600"
          >
            <label
              v-for="user in searchResults"
              :key="user.id"
              class="flex cursor-pointer items-center justify-between gap-3 px-3 py-2 text-sm hover:bg-gray-50 dark:hover:bg-dark-700/50"
              :data-testid="`promo-user-option-${user.id}`"
            >
              <div class="flex min-w-0 items-center gap-2.5">
                <input
                  type="checkbox"
                  :checked="selectedIds.has(user.id)"
                  @change="toggleUser(user)"
                />
                <div class="min-w-0">
                  <div class="truncate font-medium text-gray-900 dark:text-white">
                    {{ user.email || user.username || `#${user.id}` }}
                  </div>
                  <div class="truncate text-xs text-gray-500 dark:text-gray-400">
                    ID: {{ user.id }}<template v-if="user.username"> · {{ user.username }}</template>
                  </div>
                </div>
              </div>
              <span
                class="flex-shrink-0 rounded px-1.5 py-0.5 text-[11px]"
                :class="
                  user.status === 'active'
                    ? 'bg-green-50 text-green-700 dark:bg-green-900/20 dark:text-green-400'
                    : 'bg-gray-100 text-gray-500 dark:bg-dark-700 dark:text-gray-400'
                "
              >
                {{ user.status }}
              </span>
            </label>
          </div>

          <div v-if="totalPages > 1" class="mt-2 flex items-center justify-between text-xs text-gray-500">
            <span>{{ page }} / {{ totalPages }} ({{ totalUsers }})</span>
            <div class="flex items-center gap-2">
              <button
                type="button"
                class="btn btn-secondary btn-xs"
                :disabled="page <= 1 || loadingUsers"
                @click="searchUsers(page - 1)"
              >
                {{ t('modelPromotions.actions.prev') }}
              </button>
              <button
                type="button"
                class="btn btn-secondary btn-xs"
                :disabled="page >= totalPages || loadingUsers"
                @click="searchUsers(page + 1)"
              >
                {{ t('modelPromotions.actions.next') }}
              </button>
            </div>
          </div>
        </div>

        <!-- 批量粘贴导入 -->
        <div class="rounded-xl border border-gray-200 p-4 dark:border-dark-600">
          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs font-semibold text-gray-700 dark:text-gray-200">
              {{ t('modelPromotions.usersStep.batchTitle') }}
            </span>
            <button
              type="button"
              class="btn btn-secondary btn-xs"
              :disabled="resolvingBatch"
              data-testid="promo-user-batch-btn"
              @click="resolveBatch"
            >
              {{
                resolvingBatch
                  ? t('modelPromotions.usersStep.batchResolving')
                  : t('modelPromotions.usersStep.batchButton')
              }}
            </button>
          </div>
          <textarea
            v-model="batchText"
            rows="3"
            class="input w-full text-xs"
            :placeholder="t('modelPromotions.usersStep.batchPlaceholder')"
            data-testid="promo-user-batch-input"
          />
          <p v-if="batchNotice" class="mt-2 text-xs text-green-600 dark:text-green-400">
            {{ batchNotice }}
          </p>
          <p v-if="batchWarning" class="mt-1 text-xs text-amber-600 dark:text-amber-400">
            {{ batchWarning }}
          </p>
        </div>
      </div>

      <!-- 右侧：已选用户列表 -->
      <div class="flex flex-col rounded-xl border border-gray-200 p-4 dark:border-dark-600 lg:col-span-5">
        <div class="mb-3 flex items-center justify-between">
          <span class="text-xs font-semibold text-gray-900 dark:text-white" data-testid="promo-selected-users-count">
            {{ t('modelPromotions.usersStep.selectedTitle', { count: modelValue.length }) }}
          </span>
          <button
            v-if="modelValue.length > 0"
            type="button"
            class="text-xs text-red-500 hover:underline"
            data-testid="promo-users-clear"
            @click="emit('update:modelValue', [])"
          >
            {{ t('modelPromotions.usersStep.clearAll') }}
          </button>
        </div>

        <div
          v-if="modelValue.length === 0"
          class="flex flex-1 items-center justify-center rounded-lg border border-dashed border-gray-200 p-6 text-center text-xs text-gray-400 dark:border-dark-600"
        >
          {{ t('modelPromotions.usersStep.selectedEmpty') }}
        </div>

        <div
          v-else
          class="max-h-96 space-y-1.5 overflow-y-auto pr-1"
        >
          <div
            v-for="user in modelValue"
            :key="user.id"
            class="flex items-center justify-between gap-2 rounded-lg border border-gray-100 bg-gray-50 px-3 py-2 text-xs dark:border-dark-700 dark:bg-dark-700/50"
            :data-testid="`promo-selected-user-${user.id}`"
          >
            <div class="min-w-0">
              <div class="truncate font-medium text-gray-900 dark:text-white">
                {{ user.email || user.username || `#${user.id}` }}
              </div>
              <div class="truncate text-[11px] text-gray-500 dark:text-gray-400">
                ID: {{ user.id }}<template v-if="user.username"> · {{ user.username }}</template>
              </div>
            </div>
            <button
              type="button"
              class="flex-shrink-0 text-xs text-red-500 hover:underline"
              @click="removeUser(user.id)"
            >
              {{ t('modelPromotions.usersStep.remove') }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api'
import type { ModelPromotionUserSummary } from '@/api/admin/modelPromotions'

const props = defineProps<{
  modelValue: ModelPromotionUserSummary[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: ModelPromotionUserSummary[]): void
}>()

const { t } = useI18n()

const searchQuery = ref('')
const loadingUsers = ref(false)
const searchResults = ref<ModelPromotionUserSummary[]>([])
const page = ref(1)
const pageSize = 15
const totalUsers = ref(0)

const batchText = ref('')
const resolvingBatch = ref(false)
const batchNotice = ref('')
const batchWarning = ref('')

const selectedIds = computed(() => new Set(props.modelValue.map((u) => u.id)))
const totalPages = computed(() => Math.max(1, Math.ceil(totalUsers.value / pageSize)))

async function searchUsers(targetPage = 1): Promise<void> {
  loadingUsers.value = true
  try {
    const res = await adminAPI.users.list(targetPage, pageSize, {
      search: searchQuery.value.trim() || undefined
    })
    page.value = targetPage
    totalUsers.value = res.total ?? 0
    searchResults.value = (res.items ?? []).map((u) => ({
      id: u.id,
      email: u.email,
      username: u.username ?? '',
      status: u.status
    }))
  } catch {
    searchResults.value = []
  } finally {
    loadingUsers.value = false
  }
}

function toggleUser(user: ModelPromotionUserSummary): void {
  if (selectedIds.value.has(user.id)) {
    removeUser(user.id)
    return
  }
  emit('update:modelValue', [...props.modelValue, user].sort((a, b) => a.id - b.id))
}

function removeUser(id: number): void {
  emit(
    'update:modelValue',
    props.modelValue.filter((u) => u.id !== id)
  )
}

function selectAllOnPage(): void {
  const map = new Map<number, ModelPromotionUserSummary>()
  for (const u of props.modelValue) map.set(u.id, u)
  for (const u of searchResults.value) map.set(u.id, u)
  emit('update:modelValue', [...map.values()].sort((a, b) => a.id - b.id))
}

async function resolveBatch(): Promise<void> {
  batchNotice.value = ''
  batchWarning.value = ''
  const tokens = batchText.value
    .split(/[\s,;，；]+/)
    .map((s) => s.trim())
    .filter(Boolean)
  if (tokens.length === 0) {
    batchWarning.value = t('modelPromotions.usersStep.batchEmpty')
    return
  }
  resolvingBatch.value = true
  try {
    const res = await adminAPI.modelPromotions.resolveUsers(tokens)
    const map = new Map<number, ModelPromotionUserSummary>()
    for (const u of props.modelValue) map.set(u.id, u)
    let added = 0
    for (const u of res.matched ?? []) {
      if (!map.has(u.id)) {
        map.set(u.id, u)
        added++
      }
    }
    emit('update:modelValue', [...map.values()].sort((a, b) => a.id - b.id))
    batchNotice.value = t('modelPromotions.usersStep.batchAdded', {
      added,
      matched: res.matched?.length ?? 0
    })
    if (res.unmatched?.length) {
      batchWarning.value = t('modelPromotions.usersStep.batchUnmatched', {
        items: res.unmatched.join(', ')
      })
    } else {
      batchText.value = ''
    }
  } catch (err: unknown) {
    batchWarning.value = err instanceof Error ? err.message : t('modelPromotions.loadFailed')
  } finally {
    resolvingBatch.value = false
  }
}

onMounted(() => {
  void searchUsers(1)
})
</script>
