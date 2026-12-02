<template>
  <div v-if="error" class="card flex flex-wrap items-center justify-between gap-3 px-5 py-4">
    <p class="text-sm text-gray-600 dark:text-dark-300" role="alert">{{ t('campaigns.userLoadFailed') }}</p>
    <button type="button" class="btn btn-secondary btn-sm" @click="loadCampaigns">{{ t('campaigns.retry') }}</button>
  </div>

  <div v-else-if="campaigns" class="space-y-4">
    <AffiliateCampaignHero
      v-if="campaigns.campaign"
      :campaign="campaigns.campaign"
      :personal-deadline="currentDeadline"
      :rewards="currentRewards"
      @copy-invite-link="emit('copyInviteLink')"
    />

    <section v-if="campaigns.eligible_campaign && campaigns.eligible_until && !currentDeadline" class="card px-5 py-4">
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
      <p class="mt-3 text-sm text-gray-600 dark:text-dark-300">
        {{ t(`campaigns.rules.${campaigns.eligible_campaign.type}.personalSummary`) }}
      </p>
    </section>

    <section v-if="otherRewards.length" class="card px-5 py-5 sm:px-6">
      <div class="flex flex-wrap items-baseline justify-between gap-2">
        <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('campaigns.pastRewards') }}</h3>
        <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('campaigns.timeZone') }}</p>
      </div>
      <AffiliateCampaignRewardList :rewards="otherRewards" />
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { campaignsAPI, type UserCampaigns } from '@/api/campaigns'
import AffiliateCampaignHero from './AffiliateCampaignHero.vue'
import AffiliateCampaignRewardList from './AffiliateCampaignRewardList.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatCampaignTime } from '@/utils/campaignTime'

const { t } = useI18n()
const emit = defineEmits<{ copyInviteLink: [] }>()
const overview = ref<UserCampaigns>()
const error = ref(false)
const campaigns = computed(() => {
  const data = overview.value
  return data && (data.campaign || data.eligible_campaign || data.rewards?.length) ? data : undefined
})
const currentCampaignId = computed(() => campaigns.value?.campaign?.id)
const currentDeadline = computed(() => {
  const data = campaigns.value
  return data?.eligible_campaign && data.eligible_campaign.id === currentCampaignId.value
    ? data.eligible_until ?? undefined
    : undefined
})
const rewards = computed(() => campaigns.value?.rewards ?? [])
const currentRewards = computed(() => {
  const id = currentCampaignId.value
  return id === undefined ? [] : rewards.value.filter(reward => reward.campaign_id === id)
})
const otherRewards = computed(() => {
  const id = currentCampaignId.value
  return id === undefined ? rewards.value : rewards.value.filter(reward => reward.campaign_id !== id)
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
