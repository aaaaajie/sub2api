<template>
  <div class="space-y-2 leading-relaxed">
    <p class="font-semibold text-gray-900 dark:text-white">{{ t(`${rules}.headline`) }}</p>
    <p>{{ t(`${rules}.summary`) }}<strong class="font-semibold">{{ t(`${rules}.reward`) }}</strong>{{ t(`${rules}.summaryEnd`) }}</p>
    <p><strong class="font-semibold">{{ t('campaigns.entryLabel') }}</strong>&#12288;{{ t(`${rules}.entry`) }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { CampaignType } from '@/api/campaigns'

const props = defineProps<{ type: CampaignType }>()
const { t } = useI18n()
const rules = computed(() => `campaigns.rules.${props.type}`)
</script>
