<template>
  <div class="space-y-4" data-testid="promotion-step-discounts">
    <div>
      <h4 class="text-sm font-semibold text-gray-900 dark:text-white">
        {{ t('modelPromotions.discountsStep.title') }}
      </h4>
      <p class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
        {{ t('modelPromotions.discountsStep.hint') }}
      </p>
    </div>

    <!-- 全局批量填充栏 -->
    <div
      v-if="modelValue.length > 0"
      class="flex flex-wrap items-center gap-2 rounded-xl border border-primary-200 bg-primary-50/50 p-3 dark:border-primary-800/60 dark:bg-primary-900/15"
    >
      <span class="text-xs font-medium text-gray-700 dark:text-gray-200">
        {{ t('modelPromotions.discountsStep.batchBarTitle') }}:
      </span>
      <button
        v-for="preset in ratioPresets"
        :key="preset.value"
        type="button"
        class="rounded-md border border-gray-200 bg-white px-2 py-1 text-xs text-gray-700 hover:border-primary-400 hover:text-primary-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200"
        @click="applyGlobalRatio(preset.value)"
      >
        {{ preset.label }}
      </button>
      <input
        v-model="globalBatchRatio"
        type="number"
        min="0"
        max="1"
        step="0.01"
        class="input w-24 text-xs"
        :placeholder="t('modelPromotions.discountsStep.batchPlaceholder')"
        data-testid="promo-global-batch-ratio"
      />
      <button
        type="button"
        class="btn btn-primary btn-xs"
        data-testid="promo-global-batch-apply"
        @click="applyGlobalRatio(globalBatchRatio)"
      >
        {{ t('modelPromotions.discountsStep.batchApplyAll') }}
      </button>
    </div>

    <div
      v-if="modelValue.length === 0"
      class="rounded-xl border border-dashed border-gray-200 py-10 text-center text-xs text-gray-400 dark:border-dark-600"
    >
      {{ t('modelPromotions.discountsStep.empty') }}
    </div>

    <div v-else class="max-h-[460px] space-y-4 overflow-y-auto pr-1">
      <div
        v-for="rule in modelValue"
        :key="rule.key"
        class="rounded-xl border border-gray-200 p-4 dark:border-dark-600"
        :data-testid="`promo-discount-card-${rule.platform}-${rule.model_code}`"
      >
        <!-- 模型头部 -->
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-100 pb-3 dark:border-dark-700">
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-sm font-semibold text-gray-900 dark:text-white">{{ rule.model_code }}</span>
            <span class="rounded bg-gray-100 px-1.5 py-0.5 text-[11px] text-gray-600 dark:bg-dark-700 dark:text-gray-300">
              {{ rule.platform }}
            </span>
            <span class="rounded bg-primary-50 px-1.5 py-0.5 text-[11px] text-primary-700 dark:bg-primary-900/30 dark:text-primary-300">
              {{ mediaLabel(rule.media_type) }}
            </span>
          </div>
          <div class="flex items-center gap-3">
            <!-- 图片/音乐：整模型统一 vs 按档位精细切换 -->
            <div
              v-if="!isTokenPricedModel(rule.media_type, rule.model_code) && rule.media_type !== 'video'"
              class="inline-flex rounded-lg border border-gray-200 p-0.5 text-xs dark:border-dark-600"
            >
              <button
                type="button"
                class="rounded-md px-2 py-1 transition-colors"
                :class="
                  rule.granularity === 'uniform'
                    ? 'bg-primary-600 text-white'
                    : 'text-gray-600 dark:text-gray-300'
                "
                @click="rule.granularity = 'uniform'"
              >
                {{ t('modelPromotions.discountsStep.uniformMode') }}
              </button>
              <button
                type="button"
                class="rounded-md px-2 py-1 transition-colors"
                :class="
                  rule.granularity === 'per_tier'
                    ? 'bg-primary-600 text-white'
                    : 'text-gray-600 dark:text-gray-300'
                "
                :data-testid="`promo-mode-pertier-${rule.model_code}`"
                @click="rule.granularity = 'per_tier'"
              >
                {{ t('modelPromotions.discountsStep.perTierMode') }}
              </button>
            </div>
            <button
              type="button"
              class="text-xs text-red-500 hover:underline"
              @click="removeModel(rule.key)"
            >
              {{ t('modelPromotions.discountsStep.removeModel') }}
            </button>
          </div>
        </div>

        <!-- 1. 文本 / MiMo 语音（按比例打折） -->
        <div v-if="isTokenPricedModel(rule.media_type, rule.model_code)" class="mt-3 space-y-3">
          <div class="flex flex-wrap items-center gap-3">
            <label class="text-xs text-gray-600 dark:text-gray-300">
              {{ t('modelPromotions.discountsStep.ratioLabel') }}
            </label>
            <input
              v-model="rule.default_discount_ratio"
              type="number"
              min="0"
              max="1"
              step="0.01"
              class="input w-28 text-sm"
              :data-testid="`promo-ratio-input-${rule.model_code}`"
            />
            <div class="flex flex-wrap gap-1">
              <button
                v-for="preset in ratioPresets"
                :key="preset.value"
                type="button"
                class="rounded border border-gray-200 px-2 py-0.5 text-[11px] hover:border-primary-400 dark:border-dark-600"
                @click="rule.default_discount_ratio = preset.value"
              >
                {{ preset.label }}
              </button>
            </div>
            <span class="text-xs font-medium text-primary-600 dark:text-primary-400">
              {{ ratioBadge(rule.default_discount_ratio) }}
            </span>
          </div>

          <div class="grid grid-cols-1 gap-2 rounded-lg bg-gray-50 p-3 text-xs dark:bg-dark-700/40 sm:grid-cols-3">
            <div>
              <span class="text-gray-500 dark:text-gray-400">{{ t('modelPromotions.discountsStep.publicRate') }}:</span>
              <strong class="ml-1 text-gray-900 dark:text-white">
                {{ catalogRateText(rule) }}
              </strong>
            </div>
            <div>
              <span class="text-gray-500 dark:text-gray-400">{{ t('modelPromotions.discountsStep.effectiveRate') }}:</span>
              <strong class="ml-1 text-primary-600 dark:text-primary-400">
                {{ effectiveRateText(rule) }}
              </strong>
            </div>
            <div v-if="tokenPricePreview(rule)">
              <span class="text-gray-500 dark:text-gray-400">{{ t('modelPromotions.discountsStep.publicTokenPrice') }}:</span>
              <div class="mt-0.5 font-mono text-[11px] text-gray-700 dark:text-gray-200">
                {{ tokenPricePreview(rule) }}
              </div>
            </div>
          </div>
        </div>

        <!-- 2. 图片 / 音乐 整模型统一比例模式 -->
        <div v-else-if="rule.granularity === 'uniform'" class="mt-3 space-y-3">
          <div class="flex flex-wrap items-center gap-3">
            <label class="text-xs text-gray-600 dark:text-gray-300">
              {{ t('modelPromotions.discountsStep.ratioLabel') }}
            </label>
            <input
              v-model="rule.default_discount_ratio"
              type="number"
              min="0"
              max="1"
              step="0.01"
              class="input w-28 text-sm"
              :data-testid="`promo-ratio-input-${rule.model_code}`"
            />
            <div class="flex flex-wrap gap-1">
              <button
                v-for="preset in ratioPresets"
                :key="preset.value"
                type="button"
                class="rounded border border-gray-200 px-2 py-0.5 text-[11px] hover:border-primary-400 dark:border-dark-600"
                @click="rule.default_discount_ratio = preset.value"
              >
                {{ preset.label }}
              </button>
            </div>
            <span class="text-xs font-medium text-primary-600 dark:text-primary-400">
              {{ ratioBadge(rule.default_discount_ratio) }}
            </span>
          </div>

          <div v-if="rule.tiers.length > 0" class="flex flex-wrap gap-2">
            <div
              v-for="tier in rule.tiers.filter((x) => x.public_price !== null)"
              :key="tier.stored_resolution"
              class="rounded-lg bg-gray-50 px-2.5 py-1.5 text-xs dark:bg-dark-700/40"
            >
              <span class="font-medium text-gray-700 dark:text-gray-200">{{ tier.resolution }}</span>:
              <span class="ml-1 text-gray-400 line-through">{{ formatYuan(tier.public_price) }}</span>
              <span class="ml-1 font-semibold text-primary-600 dark:text-primary-400">
                {{ formatYuan(computeEffectivePrice(tier.public_price, 'ratio', rule.default_discount_ratio).effective) }}
              </span>
              <span class="text-[11px] text-gray-400">/{{ unitLabel(tier.billing_unit) }}</span>
            </div>
          </div>

          <p v-if="rule.model_code === 'suno-v6'" class="text-[11px] text-gray-500 dark:text-gray-400">
            {{ t('modelPromotions.discountsStep.sunoMaxHint') }}
          </p>
        </div>

        <!-- 3. 视频模型（按通道 × 分辨率）与 图片/音乐按档位精细模式 -->
        <div v-else class="mt-3 space-y-3">
          <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
            <div class="flex flex-wrap items-center gap-2">
              <input
                v-model="modelBatchRatios[rule.key]"
                type="number"
                min="0"
                max="1"
                step="0.01"
                class="input w-24 text-xs"
                :placeholder="t('modelPromotions.discountsStep.batchPlaceholder')"
              />
              <button
                type="button"
                class="btn btn-secondary btn-xs"
                @click="fillModelTiers(rule, modelBatchRatios[rule.key] || '0.8')"
              >
                {{ t('modelPromotions.discountsStep.modelBatchApply') }}
              </button>
              <button
                type="button"
                class="text-xs text-gray-500 hover:text-red-500"
                @click="clearModelTiers(rule)"
              >
                {{ t('modelPromotions.discountsStep.clearModelTiers') }}
              </button>
            </div>
            <div v-if="rule.media_type === 'video'" class="flex items-center gap-2">
              <label class="text-[11px] text-gray-500 dark:text-gray-400">
                {{ t('modelPromotions.discountsStep.videoFallbackLabel') }}:
              </label>
              <input
                v-model="rule.default_discount_ratio"
                type="number"
                min="0"
                max="1"
                step="0.01"
                class="input w-20 text-xs"
                placeholder="—"
              />
            </div>
          </div>

          <div
            v-if="rule.tiers.length === 0"
            class="rounded-lg border border-dashed border-gray-200 p-4 text-center text-xs text-gray-400 dark:border-dark-600"
          >
            {{ t('modelPromotions.discountsStep.noChannelsOrTiers') }}
          </div>

          <!-- Seedance：按通道分组渲染分辨率矩阵 -->
          <template v-else-if="isSeedanceVideoModel(rule.media_type, rule.model_code)">
            <div
              v-for="group in channelGroups(rule)"
              :key="group.id"
              class="rounded-lg border border-gray-200 p-3 dark:border-dark-600"
              :data-testid="`promo-video-channel-${rule.model_code}-${group.id || 'default'}`"
            >
              <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
                <div class="flex items-center gap-2">
                  <strong class="text-xs text-gray-900 dark:text-white">{{ group.name }}</strong>
                  <span class="rounded bg-gray-100 px-1.5 py-0.5 text-[11px] text-gray-500 dark:bg-dark-700 dark:text-gray-300">
                    {{
                      group.billing_unit === 'request'
                        ? t('modelPromotions.discountsStep.billingRequest')
                        : t('modelPromotions.discountsStep.billingSecond')
                    }}
                  </span>
                </div>
                <div class="flex items-center gap-1.5">
                  <input
                    v-model="channelBatchRatios[`${rule.key}:${group.id}`]"
                    type="number"
                    min="0"
                    max="1"
                    step="0.01"
                    class="input w-20 text-xs"
                    :placeholder="t('modelPromotions.discountsStep.batchPlaceholder')"
                  />
                  <button
                    type="button"
                    class="btn btn-secondary btn-xs"
                    @click="fillChannelTiers(group.tiers, channelBatchRatios[`${rule.key}:${group.id}`] || '0.8')"
                  >
                    {{ t('modelPromotions.discountsStep.channelBatchApply') }}
                  </button>
                </div>
              </div>

              <div class="overflow-x-auto">
                <table class="min-w-full text-xs">
                  <thead>
                    <tr class="border-b border-gray-100 text-left text-[11px] text-gray-500 dark:border-dark-700 dark:text-gray-400">
                      <th class="py-1.5 pr-2 w-12">{{ t('modelPromotions.discountsStep.tierEnable') }}</th>
                      <th class="py-1.5 pr-3">{{ t('modelPromotions.discountsStep.tierResolution') }}</th>
                      <th class="py-1.5 pr-3">{{ t('modelPromotions.discountsStep.tierPublicPrice') }}</th>
                      <th class="py-1.5 pr-3">{{ t('modelPromotions.discountsStep.tierDiscountMode') }}</th>
                      <th class="py-1.5 pr-3">{{ t('modelPromotions.discountsStep.tierDiscountValue') }}</th>
                      <th class="py-1.5">{{ t('modelPromotions.discountsStep.tierPreview') }}</th>
                    </tr>
                  </thead>
                  <tbody class="divide-y divide-gray-100 dark:divide-dark-700/60">
                    <tr v-for="tier in group.tiers" :key="`${tier.video_channel_id}:${tier.stored_resolution}`">
                      <td class="py-1.5 pr-2">
                        <input
                          v-model="tier.enabled"
                          type="checkbox"
                          :data-testid="`promo-tier-enable-${rule.model_code}-${tier.video_channel_id || 'default'}-${tier.stored_resolution}`"
                        />
                      </td>
                      <td class="py-1.5 pr-3 font-medium text-gray-900 dark:text-white">{{ tier.resolution }}</td>
                      <td class="py-1.5 pr-3 text-gray-600 dark:text-gray-300">
                        <template v-if="tier.public_price !== null">
                          {{ formatYuan(tier.public_price) }}/{{ unitLabel(tier.billing_unit) }}
                        </template>
                        <span v-else class="text-gray-400">{{ t('modelPromotions.discountsStep.tierUnpriced') }}</span>
                      </td>
                      <td class="py-1.5 pr-3">
                        <select
                          v-model="tier.discount_mode"
                          class="input w-24 py-1 text-xs"
                          :disabled="!tier.enabled"
                          :data-testid="`promo-tier-mode-${rule.model_code}-${tier.video_channel_id || 'default'}-${tier.stored_resolution}`"
                        >
                          <option value="ratio">{{ t('modelPromotions.discountsStep.modeRatio') }}</option>
                          <option value="fixed_price">{{ t('modelPromotions.discountsStep.modeFixed') }}</option>
                        </select>
                      </td>
                      <td class="py-1.5 pr-3">
                        <input
                          v-model="tier.discount_value"
                          type="number"
                          min="0"
                          :max="tier.discount_mode === 'ratio' ? 1 : undefined"
                          :step="tier.discount_mode === 'ratio' ? '0.01' : '0.001'"
                          class="input w-24 py-1 text-xs"
                          :disabled="!tier.enabled"
                          :data-testid="`promo-tier-value-${rule.model_code}-${tier.video_channel_id || 'default'}-${tier.stored_resolution}`"
                        />
                      </td>
                      <td class="py-1.5">
                        <template v-if="tier.enabled">
                          <span class="font-semibold text-primary-600 dark:text-primary-400">
                            {{ tierPreviewText(tier) }}
                          </span>
                          <div
                            v-if="computeEffectivePrice(tier.public_price, tier.discount_mode, tier.discount_value).exceedsPublic"
                            class="text-[11px] text-amber-600 dark:text-amber-400"
                          >
                            {{ t('modelPromotions.discountsStep.abovePublicWarning') }}
                          </div>
                        </template>
                        <span v-else class="text-gray-400">
                          {{ t('modelPromotions.discountsStep.tierNotDiscounted') }}
                        </span>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </template>

          <!-- 非 Seedance 视频 / 图片 / Suno 音乐 档位表 -->
          <div v-else class="overflow-x-auto rounded-lg border border-gray-200 dark:border-dark-600">
            <table class="min-w-full text-xs">
              <thead>
                <tr class="border-b border-gray-100 bg-gray-50/70 text-left text-[11px] text-gray-500 dark:border-dark-700 dark:bg-dark-700/40 dark:text-gray-400">
                  <th class="px-3 py-1.5 w-12">{{ t('modelPromotions.discountsStep.tierEnable') }}</th>
                  <th class="px-3 py-1.5">{{ t('modelPromotions.discountsStep.tierResolution') }}</th>
                  <th class="px-3 py-1.5">{{ t('modelPromotions.discountsStep.tierPublicPrice') }}</th>
                  <th class="px-3 py-1.5">{{ t('modelPromotions.discountsStep.tierDiscountMode') }}</th>
                  <th class="px-3 py-1.5">{{ t('modelPromotions.discountsStep.tierDiscountValue') }}</th>
                  <th class="px-3 py-1.5">{{ t('modelPromotions.discountsStep.tierPreview') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-gray-100 dark:divide-dark-700/60">
                <tr v-for="tier in rule.tiers" :key="tier.stored_resolution">
                  <td class="px-3 py-1.5">
                    <input
                      v-model="tier.enabled"
                      type="checkbox"
                      :data-testid="`promo-tier-enable-${rule.model_code}-default-${tier.stored_resolution}`"
                    />
                  </td>
                  <td class="px-3 py-1.5 font-medium text-gray-900 dark:text-white">{{ tier.resolution }}</td>
                  <td class="px-3 py-1.5 text-gray-600 dark:text-gray-300">
                    <template v-if="tier.public_price !== null">
                      {{ formatYuan(tier.public_price) }}/{{ unitLabel(tier.billing_unit) }}
                    </template>
                    <span v-else class="text-gray-400">{{ t('modelPromotions.discountsStep.tierUnpriced') }}</span>
                  </td>
                  <td class="px-3 py-1.5">
                    <select
                      v-model="tier.discount_mode"
                      class="input w-24 py-1 text-xs"
                      :disabled="!tier.enabled"
                    >
                      <option value="ratio">{{ t('modelPromotions.discountsStep.modeRatio') }}</option>
                      <option value="fixed_price">{{ t('modelPromotions.discountsStep.modeFixed') }}</option>
                    </select>
                  </td>
                  <td class="px-3 py-1.5">
                    <input
                      v-model="tier.discount_value"
                      type="number"
                      min="0"
                      :max="tier.discount_mode === 'ratio' ? 1 : undefined"
                      :step="tier.discount_mode === 'ratio' ? '0.01' : '0.001'"
                      class="input w-24 py-1 text-xs"
                      :disabled="!tier.enabled"
                    />
                  </td>
                  <td class="px-3 py-1.5">
                    <template v-if="tier.enabled">
                      <span class="font-semibold text-primary-600 dark:text-primary-400">
                        {{ tierPreviewText(tier) }}
                      </span>
                      <div
                        v-if="computeEffectivePrice(tier.public_price, tier.discount_mode, tier.discount_value).exceedsPublic"
                        class="text-[11px] text-amber-600 dark:text-amber-400"
                      >
                        {{ t('modelPromotions.discountsStep.abovePublicWarning') }}
                      </div>
                    </template>
                    <span v-else class="text-gray-400">
                      {{ t('modelPromotions.discountsStep.tierNotDiscounted') }}
                    </span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-if="rule.model_code === 'suno-v6'" class="text-[11px] text-gray-500 dark:text-gray-400">
            {{ t('modelPromotions.discountsStep.sunoMaxHint') }}
          </p>
        </div>

        <!-- 参考图超额附加费折扣（Seedream & MiniMax H3） -->
        <div
          v-if="supportsReferenceImagePricing(rule.media_type, rule.model_code)"
          class="mt-3 rounded-lg border border-dashed border-gray-200 bg-gray-50/70 p-3 text-xs dark:border-dark-600 dark:bg-dark-700/30"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="font-medium text-gray-700 dark:text-gray-200">
              {{ t('modelPromotions.discountsStep.inputImageTitle') }}
            </span>
            <span class="text-[11px] text-gray-500 dark:text-gray-400">
              <template v-if="catalogInputImagePrice(rule) !== null">
                {{
                  t('modelPromotions.discountsStep.inputImagePublic', {
                    price: catalogInputImagePrice(rule),
                    free: catalogFreeImages(rule)
                  })
                }}
              </template>
              <template v-else>
                {{ t('modelPromotions.discountsStep.inputImageFallbackHint') }}
              </template>
            </span>
          </div>
          <div class="mt-2 flex flex-wrap items-center gap-2">
            <select v-model="rule.input_image_choice" class="input w-44 py-1 text-xs">
              <option value="none">{{ t('modelPromotions.discountsStep.inputImageNone') }}</option>
              <option v-if="rule.default_discount_ratio.trim() !== ''" value="follow">
                {{ t('modelPromotions.discountsStep.inputImageFollowDefault') }}
              </option>
              <option value="custom">{{ t('modelPromotions.discountsStep.inputImageCustom') }}</option>
            </select>
            <template v-if="rule.input_image_choice === 'custom'">
              <select v-model="rule.input_image_mode" class="input w-24 py-1 text-xs">
                <option value="ratio">{{ t('modelPromotions.discountsStep.modeRatio') }}</option>
                <option value="fixed_price">{{ t('modelPromotions.discountsStep.modeFixed') }}</option>
              </select>
              <input
                v-model="rule.input_image_value"
                type="number"
                min="0"
                :max="rule.input_image_mode === 'ratio' ? 1 : undefined"
                :step="rule.input_image_mode === 'ratio' ? '0.01' : '0.001'"
                class="input w-24 py-1 text-xs"
              />
            </template>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AgentMediaType } from '@/api/admin/agentModels'
import type { ModelPromotionCatalogItem } from '@/api/admin/modelPromotions'
import type { VideoChannel } from '@/api/admin/videoChannels'
import {
  computeEffectivePrice,
  defaultFreeReferenceImages,
  formatRatioFold,
  formatYuan,
  isSeedanceVideoModel,
  isTokenPricedModel,
  parseFiniteNumber,
  roundPrice,
  supportsReferenceImagePricing,
  type ChannelGroupDraft,
  type ModelRuleDraft,
  type TierDraft
} from './promotionDraft'

const props = defineProps<{
  catalogMap: Map<string, ModelPromotionCatalogItem>
  videoChannels: VideoChannel[]
  modelValue: ModelRuleDraft[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: ModelRuleDraft[]): void
}>()

const { t, locale } = useI18n()
const globalBatchRatio = ref('0.8')
const modelBatchRatios = reactive<Record<string, string>>({})
const channelBatchRatios = reactive<Record<string, string>>({})

const ratioPresets = computed(() => [
  { value: '0.9', label: t('modelPromotions.discountsStep.preset90') },
  { value: '0.8', label: t('modelPromotions.discountsStep.preset80') },
  { value: '0.7', label: t('modelPromotions.discountsStep.preset70') },
  { value: '0.5', label: t('modelPromotions.discountsStep.preset50') },
  { value: '0', label: t('modelPromotions.discountsStep.presetFree') }
])

const channelNameMap = computed(() => {
  const map = new Map<string, string>()
  for (const ch of props.videoChannels) {
    map.set(ch.id || '', ch.name)
  }
  return map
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

function unitLabel(unit: 'second' | 'request' | 'image'): string {
  if (unit === 'second') return t('modelPromotions.discountsStep.unitSecond')
  if (unit === 'request') return t('modelPromotions.discountsStep.unitRequest')
  return t('modelPromotions.discountsStep.unitImage')
}

function ratioBadge(raw: string): string {
  const num = parseFiniteNumber(raw)
  if (num === null || num < 0 || num > 1) return ''
  if (num === 0) return t('modelPromotions.summary.free')
  return t('modelPromotions.summary.ratioOff', { fold: formatRatioFold(num, locale.value) })
}

function catalogRateText(rule: ModelRuleDraft): string {
  const item = props.catalogMap.get(rule.key)
  if (!item || item.rate_multiplier == null) return '—'
  return `${item.rate_multiplier}x`
}

function effectiveRateText(rule: ModelRuleDraft): string {
  const item = props.catalogMap.get(rule.key)
  const ratio = parseFiniteNumber(rule.default_discount_ratio)
  if (!item || item.rate_multiplier == null || ratio === null || ratio < 0 || ratio > 1) return '—'
  return `${roundPrice(item.rate_multiplier * ratio)}x`
}

function tokenPricePreview(rule: ModelRuleDraft): string {
  const item = props.catalogMap.get(rule.key)
  const tp = item?.public_prices.find((p) => p.unit === 'million_tokens')
  if (!tp || tp.input_price == null || tp.output_price == null) return ''
  const ratio = parseFiniteNumber(rule.default_discount_ratio)
  const effIn = ratio !== null && ratio >= 0 && ratio <= 1 ? roundPrice(tp.input_price * ratio) : null
  const effOut = ratio !== null && ratio >= 0 && ratio <= 1 ? roundPrice(tp.output_price * ratio) : null
  const inLabel = t('modelPromotions.discountsStep.inputShort')
  const outLabel = t('modelPromotions.discountsStep.outputShort')
  return `${inLabel} ${formatYuan(tp.input_price)} → ${formatYuan(effIn)} | ${outLabel} ${formatYuan(tp.output_price)} → ${formatYuan(effOut)}`
}

function channelGroups(rule: ModelRuleDraft): ChannelGroupDraft[] {
  const catalogItem = props.catalogMap.get(rule.key)
  const itemChannelNames = new Map<string, { name: string; available: boolean }>()
  for (const ch of catalogItem?.video_channels ?? []) {
    itemChannelNames.set(ch.id || '', { name: ch.name, available: ch.available !== false })
  }
  const map = new Map<string, ChannelGroupDraft>()
  for (const tier of rule.tiers) {
    const id = tier.video_channel_id || ''
    if (!map.has(id)) {
      const info = itemChannelNames.get(id)
      const fallbackName = channelNameMap.value.get(id) || (id === '' ? t('modelPromotions.discountsStep.channelDefault') : id)
      map.set(id, {
        id,
        name: info?.name || fallbackName,
        billing_unit: tier.billing_unit === 'request' ? 'request' : 'second',
        available: info?.available ?? true,
        tiers: []
      })
    }
    map.get(id)!.tiers.push(tier)
  }
  return [...map.values()].sort((a, b) => (a.id === '' ? -1 : b.id === '' ? 1 : a.name.localeCompare(b.name)))
}

function tierPreviewText(tier: TierDraft): string {
  const { effective } = computeEffectivePrice(tier.public_price, tier.discount_mode, tier.discount_value)
  if (effective !== null) {
    return `${formatYuan(effective)}/${unitLabel(tier.billing_unit)}`
  }
  if (tier.discount_mode === 'ratio') {
    const badge = ratioBadge(tier.discount_value)
    return badge || '—'
  }
  const fixed = parseFiniteNumber(tier.discount_value)
  return fixed !== null && fixed >= 0 ? `${formatYuan(fixed)}/${unitLabel(tier.billing_unit)}` : '—'
}

function catalogInputImagePrice(rule: ModelRuleDraft): number | null {
  const item = props.catalogMap.get(rule.key)
  return item?.input_image_unit_price ?? null
}

function catalogFreeImages(rule: ModelRuleDraft): number {
  const item = props.catalogMap.get(rule.key)
  return item?.free_input_images ?? defaultFreeReferenceImages(rule.model_code)
}

function fillChannelTiers(tiers: TierDraft[], raw: string): void {
  const ratio = parseFiniteNumber(raw)
  if (ratio === null || ratio < 0 || ratio > 1) return
  for (const tier of tiers) {
    if (tier.public_price === null) continue
    tier.enabled = true
    tier.discount_mode = 'ratio'
    tier.discount_value = String(ratio)
  }
  // If no tier had a configured public price, enable all tiers for explicit setup.
  if (tiers.every((t) => !t.enabled)) {
    for (const tier of tiers) {
      tier.enabled = true
      tier.discount_mode = 'ratio'
      tier.discount_value = String(ratio)
    }
  }
}

function fillModelTiers(rule: ModelRuleDraft, raw: string): void {
  const ratio = parseFiniteNumber(raw)
  if (ratio === null || ratio < 0 || ratio > 1) return
  fillChannelTiers(rule.tiers, String(ratio))
  if (supportsReferenceImagePricing(rule.media_type, rule.model_code)) {
    rule.input_image_choice = 'custom'
    rule.input_image_mode = 'ratio'
    rule.input_image_value = String(ratio)
  }
}

function clearModelTiers(rule: ModelRuleDraft): void {
  for (const tier of rule.tiers) {
    tier.enabled = false
  }
}

function applyGlobalRatio(raw: string): void {
  const ratio = parseFiniteNumber(raw)
  if (ratio === null || ratio < 0 || ratio > 1) return
  globalBatchRatio.value = String(ratio)
  for (const rule of props.modelValue) {
    if (isTokenPricedModel(rule.media_type, rule.model_code) || rule.granularity === 'uniform') {
      rule.default_discount_ratio = String(ratio)
      if (supportsReferenceImagePricing(rule.media_type, rule.model_code)) {
        rule.input_image_choice = 'follow'
      }
    } else {
      fillModelTiers(rule, String(ratio))
    }
  }
}

function removeModel(key: string): void {
  emit(
    'update:modelValue',
    props.modelValue.filter((m) => m.key !== key)
  )
}
</script>
