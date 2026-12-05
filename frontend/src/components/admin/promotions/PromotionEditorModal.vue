<template>
  <BaseDialog
    :show="show"
    :title="draft.id ? t('modelPromotions.editTitle') : t('modelPromotions.createTitle')"
    width="full"
    :close-on-click-outside="false"
    @close="emit('close')"
  >
    <div class="space-y-5" data-testid="promotion-editor-modal">
      <!-- 活动基础信息 -->
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label class="block space-y-1">
          <span class="text-xs font-medium text-gray-700 dark:text-gray-200">
            {{ t('modelPromotions.fields.name') }} <span class="text-red-500">*</span>
          </span>
          <input
            :value="draft.name"
            type="text"
            maxlength="120"
            class="input w-full"
            :placeholder="t('modelPromotions.fields.namePlaceholder')"
            data-testid="promo-name-input"
            @input="patchDraft({ name: ($event.target as HTMLInputElement).value })"
          />
        </label>
        <label class="block space-y-1">
          <span class="text-xs font-medium text-gray-700 dark:text-gray-200">
            {{ t('modelPromotions.fields.notes') }}
          </span>
          <input
            :value="draft.notes"
            type="text"
            maxlength="2000"
            class="input w-full"
            :placeholder="t('modelPromotions.fields.notesPlaceholder')"
            data-testid="promo-notes-input"
            @input="patchDraft({ notes: ($event.target as HTMLInputElement).value })"
          />
        </label>
      </div>

      <!-- 四步导航条（支持自由切换） -->
      <nav
        class="grid grid-cols-2 gap-2 sm:grid-cols-4"
        aria-label="Promotion configuration steps"
      >
        <button
          v-for="item in steps"
          :key="item.key"
          type="button"
          class="flex items-center justify-between rounded-xl border px-3 py-2 text-left text-xs font-medium transition-colors"
          :class="
            activeStep === item.key
              ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-900/30 dark:text-primary-200'
              : 'border-gray-200 text-gray-600 hover:border-gray-300 dark:border-dark-600 dark:text-gray-300 dark:hover:border-dark-500'
          "
          :data-testid="`promo-step-tab-${item.key}`"
          @click="goToStep(item.key)"
        >
          <span class="truncate">{{ item.label }}</span>
          <span
            v-if="item.badge !== undefined"
            class="ml-1.5 rounded-full bg-white/80 px-1.5 py-0.5 text-[10px] font-semibold text-gray-700 dark:bg-dark-800 dark:text-gray-200"
          >
            {{ item.badge }}
          </span>
        </button>
      </nav>

      <!-- 错误提示 -->
      <div
        v-if="errorMessage"
        role="alert"
        class="rounded-lg bg-red-50 px-3 py-2 text-xs text-red-600 dark:bg-red-900/20 dark:text-red-400"
        data-testid="promo-editor-error"
      >
        {{ errorMessage }}
      </div>

      <!-- 步骤内容 -->
      <PromotionUsersStep
        v-if="activeStep === 'users'"
        :model-value="draft.users"
        @update:model-value="patchDraft({ users: $event })"
      />
      <PromotionModelsStep
        v-else-if="activeStep === 'models'"
        :model-value="draft.models"
        :catalog-models="catalogModels"
        :video-channels="videoChannels"
        @update:model-value="patchDraft({ models: $event })"
      />
      <PromotionDiscountsStep
        v-else-if="activeStep === 'discounts'"
        :model-value="draft.models"
        :catalog-map="catalogMap"
        :video-channels="videoChannels"
        @update:model-value="patchDraft({ models: $event })"
      />
      <PromotionScheduleStep
        v-else
        :draft="draft"
        @update:draft="emit('update:draft', $event)"
      />
    </div>

    <template #footer>
      <div class="flex flex-wrap items-center justify-between gap-2">
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          :disabled="saving"
          @click="emit('close')"
        >
          {{ t('modelPromotions.actions.cancel') }}
        </button>
        <div class="flex items-center gap-2">
          <button
            v-if="currentStepIndex > 0"
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="saving"
            data-testid="promo-step-prev"
            @click="prevStep"
          >
            {{ t('modelPromotions.actions.prev') }}
          </button>
          <button
            v-if="currentStepIndex < stepOrder.length - 1"
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="saving"
            data-testid="promo-step-next"
            @click="nextStep"
          >
            {{ t('modelPromotions.actions.next') }}
          </button>
          <button
            v-if="currentStepIndex === stepOrder.length - 1 || draft.id !== null"
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="saving"
            data-testid="promo-save-btn"
            @click="handleSave"
          >
            {{ saving ? t('modelPromotions.actions.saving') : t('modelPromotions.actions.save') }}
          </button>
        </div>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import type {
  ModelPromotionCatalogItem,
  SaveModelPromotionPayload
} from '@/api/admin/modelPromotions'
import type { VideoChannel } from '@/api/admin/videoChannels'
import PromotionUsersStep from './PromotionUsersStep.vue'
import PromotionModelsStep from './PromotionModelsStep.vue'
import PromotionDiscountsStep from './PromotionDiscountsStep.vue'
import PromotionScheduleStep from './PromotionScheduleStep.vue'
import {
  buildSavePayload,
  type PromotionEditorDraft,
  type PromotionStepKey
} from './promotionDraft'

const props = defineProps<{
  show: boolean
  draft: PromotionEditorDraft
  catalogModels: ModelPromotionCatalogItem[]
  catalogMap: Map<string, ModelPromotionCatalogItem>
  videoChannels: VideoChannel[]
  saving: boolean
  serverError: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'save', payload: SaveModelPromotionPayload): void
  (e: 'update:draft', value: PromotionEditorDraft): void
}>()

function patchDraft(patch: Partial<PromotionEditorDraft>): void {
  emit('update:draft', { ...props.draft, ...patch })
}

const { t } = useI18n()

const stepOrder: PromotionStepKey[] = ['users', 'models', 'discounts', 'schedule']
const activeStep = ref<PromotionStepKey>('users')
const localError = ref('')

const errorMessage = computed(() => localError.value || props.serverError)
const currentStepIndex = computed(() => stepOrder.indexOf(activeStep.value))

const steps = computed(() => [
  { key: 'users' as const, label: t('modelPromotions.steps.users'), badge: props.draft.users.length },
  { key: 'models' as const, label: t('modelPromotions.steps.models'), badge: props.draft.models.length },
  { key: 'discounts' as const, label: t('modelPromotions.steps.discounts') },
  { key: 'schedule' as const, label: t('modelPromotions.steps.schedule') }
])

watch(
  () => props.show,
  (visible) => {
    if (visible) {
      activeStep.value = 'users'
      localError.value = ''
    }
  }
)

function goToStep(step: PromotionStepKey): void {
  localError.value = ''
  activeStep.value = step
}

function prevStep(): void {
  if (currentStepIndex.value > 0) {
    goToStep(stepOrder[currentStepIndex.value - 1])
  }
}

function nextStep(): void {
  localError.value = ''
  if (activeStep.value === 'users' && props.draft.users.length === 0) {
    localError.value = t('modelPromotions.validation.usersRequired')
    return
  }
  if (activeStep.value === 'models' && props.draft.models.length === 0) {
    localError.value = t('modelPromotions.validation.modelsRequired')
    return
  }
  if (currentStepIndex.value < stepOrder.length - 1) {
    activeStep.value = stepOrder[currentStepIndex.value + 1]
  }
}

function handleSave(): void {
  localError.value = ''
  const result = buildSavePayload(props.draft)
  if (result.error) {
    activeStep.value = result.error.step
    localError.value = t(result.error.key, result.error.params ?? {})
    return
  }
  if (result.payload) {
    emit('save', result.payload)
  }
}
</script>
