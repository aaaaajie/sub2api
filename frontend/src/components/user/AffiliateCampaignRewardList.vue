<template>
  <ul :class="compact ? 'reward-list-compact' : 'mt-3 divide-y divide-gray-100 dark:divide-dark-700'">
    <li
      v-for="reward in rewards"
      :key="reward.id"
      class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 last:pb-0"
      :class="compact ? 'py-2.5' : 'py-3'"
    >
      <div class="min-w-0">
        <p v-if="!compact" class="break-words text-sm font-medium text-gray-900 dark:text-white">{{ reward.campaign_name }}</p>
        <p class="text-xs" :class="compact ? 'reward-description' : 'mt-0.5 text-gray-500 dark:text-dark-400'">
          {{ t(`campaigns.role.${reward.role}`) }} · <time :datetime="reward.credited_at">{{ formatCampaignTime(reward.credited_at) }}</time>
        </p>
      </div>
      <div class="ml-auto flex flex-wrap items-center justify-end gap-x-3 gap-y-1 text-sm tabular-nums">
        <span class="font-medium" :class="compact ? 'reward-credit' : 'text-gray-900 dark:text-white'">+{{ formatCurrency(reward.amount_usd) }}</span>
        <span v-if="reward.recovered_usd > 0" class="reward-description text-gray-500 dark:text-dark-400">−{{ formatCurrency(reward.recovered_usd) }}</span>
        <span class="reward-description text-xs text-gray-500 dark:text-dark-400">{{ t(`campaigns.rewardStatuses.${reward.status}`) }}</span>
      </div>
    </li>
  </ul>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { CampaignReward } from '@/api/campaigns'
import { formatCampaignTime } from '@/utils/campaignTime'
import { formatCurrency } from '@/utils/format'

defineProps<{ rewards: CampaignReward[]; compact?: boolean }>()
const { t } = useI18n()
</script>

<style scoped>
.reward-list-compact > li + li {
  border-top: 1px solid var(--campaign-line);
}

.reward-list-compact .reward-description {
  color: var(--campaign-muted);
}

.reward-credit {
  color: var(--campaign-credit);
}
</style>
