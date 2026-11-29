<template>
  <div v-if="error" class="card flex flex-wrap items-center justify-between gap-3 px-5 py-4">
    <p class="text-sm text-gray-600 dark:text-dark-300" role="alert">{{ t('campaigns.userLoadFailed') }}</p>
    <button type="button" class="btn btn-secondary btn-sm" @click="loadCampaigns">{{ t('campaigns.retry') }}</button>
  </div>

  <div v-else-if="campaigns" class="space-y-4">
    <section v-if="campaigns.campaign" class="card overflow-hidden">
      <div class="grid sm:grid-cols-[10rem_minmax(0,1fr)]">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1 border-b border-gray-200 bg-gray-50 px-5 py-4 dark:border-dark-700 dark:bg-dark-800 sm:flex-col sm:items-start sm:justify-center sm:border-b-0 sm:border-r sm:px-6 sm:py-5">
          <span class="text-3xl font-semibold leading-tight tracking-tight text-gray-900 tabular-nums dark:text-white">{{ t(`campaigns.rules.${campaigns.campaign.type}.amount`) }}</span>
          <span class="text-xs text-gray-600 dark:text-dark-300">{{ t(`campaigns.rules.${campaigns.campaign.type}.amountCaption`) }}</span>
        </div>
        <div class="min-w-0 px-5 py-5 sm:px-6">
          <h3 class="break-words text-base font-semibold text-gray-900 dark:text-white">{{ campaigns.campaign.name }}</h3>
          <p class="mt-1.5 text-sm leading-relaxed text-gray-700 dark:text-dark-200">{{ t(`campaigns.rules.${campaigns.campaign.type}.summary`) }}</p>
          <p class="mt-1.5 text-xs leading-relaxed text-gray-500 dark:text-dark-400">{{ t(`campaigns.rules.${campaigns.campaign.type}.details`) }}</p>
          <p class="mt-3 inline-flex flex-wrap items-center gap-1.5 text-xs text-gray-500 dark:text-dark-400">
            <Icon name="calendar" size="xs" aria-hidden="true" />
            <span>{{ t('campaigns.schedule', { start: formatCampaignTime(campaigns.campaign.starts_at), end: formatCampaignTime(campaigns.campaign.ends_at) }) }}</span>
            <span>{{ t('campaigns.timeZone') }}</span>
          </p>
        </div>
      </div>
    </section>

    <section v-if="campaigns.eligible_campaign && campaigns.eligible_until" class="card px-5 py-4">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="min-w-0">
          <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('campaigns.personal') }}</h3>
          <p class="mt-0.5 break-words text-xs text-gray-600 dark:text-dark-300">{{ campaigns.eligible_campaign.name }}</p>
        </div>
        <div class="flex items-start gap-1.5 text-sm text-gray-700 dark:text-dark-200">
          <Icon name="clock" size="sm" class="mt-0.5 shrink-0" aria-hidden="true" />
          <p>{{ t('campaigns.personalDeadline', { time: formatCampaignTime(campaigns.eligible_until) }) }}</p>
        </div>
      </div>
      <p v-if="campaigns.eligible_campaign.id !== campaigns.campaign?.id" class="mt-3 text-sm text-gray-600 dark:text-dark-300">
        {{ t(`campaigns.rules.${campaigns.eligible_campaign.type}.personalSummary`) }}
      </p>
    </section>

    <section v-if="campaigns.rewards?.length" class="card px-5 py-5 sm:px-6">
      <div class="flex flex-wrap items-baseline justify-between gap-2">
        <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('campaigns.ownRewards') }}</h3>
        <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('campaigns.timeZone') }}</p>
      </div>
      <ul class="mt-3 divide-y divide-gray-100 dark:divide-dark-700">
        <li v-for="reward in campaigns.rewards" :key="reward.id" class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 py-3 last:pb-0">
          <div class="min-w-0">
            <p class="break-words text-sm font-medium text-gray-900 dark:text-white">{{ reward.campaign_name }}</p>
            <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">{{ t(`campaigns.role.${reward.role}`) }} · <time :datetime="reward.credited_at">{{ formatCampaignTime(reward.credited_at) }}</time></p>
          </div>
          <div class="ml-auto flex flex-wrap items-center justify-end gap-x-3 gap-y-1 text-sm tabular-nums">
            <span class="font-medium text-gray-900 dark:text-white">+{{ formatCurrency(reward.amount_usd) }}</span>
            <span v-if="reward.recovered_usd > 0" class="text-gray-500 dark:text-dark-400">−{{ formatCurrency(reward.recovered_usd) }}</span>
            <span class="text-xs text-gray-500 dark:text-dark-400">{{ t(`campaigns.rewardStatuses.${reward.status}`) }}</span>
          </div>
        </li>
      </ul>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { campaignsAPI, type UserCampaigns } from '@/api/campaigns'
import Icon from '@/components/icons/Icon.vue'
import { formatCampaignTime } from '@/utils/campaignTime'
import { formatCurrency } from '@/utils/format'

const { t } = useI18n()
const overview = ref<UserCampaigns>()
const error = ref(false)
const campaigns = computed(() => {
  const data = overview.value
  return data && (data.campaign || data.eligible_campaign || data.rewards?.length) ? data : undefined
})

async function loadCampaigns(): Promise<void> {
  error.value = false
  try {
    overview.value = await campaignsAPI.user()
  } catch {
    error.value = true
  }
}

onMounted(() => void loadCampaigns())
</script>
