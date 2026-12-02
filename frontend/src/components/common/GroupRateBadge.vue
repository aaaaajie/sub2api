<template>
  <span
    v-if="rateMultiplier !== undefined"
    class="inline-flex shrink-0 items-center whitespace-nowrap rounded-full font-semibold"
    :class="[ratePillClass, compact ? 'px-2.5 py-0.5 text-[11px] leading-4' : 'px-3 py-1 text-xs']"
  >
    <span v-if="hasCustomRate" class="mr-1 line-through opacity-50">{{ rateMultiplier }}x</span>
    <span :class="{ 'font-bold': hasCustomRate }">{{ effectiveRate }}x {{ t('admin.groups.rateLabel') }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { GroupPlatform } from '@/types'

const props = defineProps<{
  compact?: boolean
  platform?: GroupPlatform
  rateMultiplier?: number
  userRateMultiplier?: number | null
}>()

const { t } = useI18n()
const effectiveRate = computed(() => props.userRateMultiplier ?? props.rateMultiplier)
const hasCustomRate = computed(() => effectiveRate.value !== props.rateMultiplier)

const ratePillClass = computed(() => {
  switch (props.platform) {
    case 'anthropic':
      return 'bg-amber-50 text-amber-700 dark:bg-amber-900/20 dark:text-amber-400'
    case 'openai':
      return 'bg-green-50 text-green-700 dark:bg-green-900/20 dark:text-green-400'
    case 'gemini':
      return 'bg-sky-50 text-sky-700 dark:bg-sky-900/20 dark:text-sky-400'
    case 'deepseek':
      return 'bg-deepseek-50 text-deepseek-700 dark:bg-deepseek-900/30 dark:text-deepseek-300'
    default:
      return 'bg-violet-50 text-violet-700 dark:bg-violet-900/20 dark:text-violet-400'
  }
})
</script>
