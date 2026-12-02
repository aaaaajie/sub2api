<template>
  <div v-if="activeCampaign" class="mx-auto mt-4 max-w-[1340px] px-4 sm:mt-5 md:px-8">
    <RouterLink
      to="/affiliate#referral-campaign"
      class="group flex min-h-12 items-center gap-2.5 rounded-xl border border-gray-200/85 bg-white/80 px-3 py-2 text-xs transition-colors hover:border-slate-300 hover:bg-slate-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sky-600/50 motion-reduce:transition-none dark:border-white/10 dark:bg-white/[0.035] dark:hover:border-slate-500/50 dark:hover:bg-white/[0.07] dark:focus-visible:ring-sky-400/60 sm:gap-3 sm:px-4"
    >
      <span class="grid h-7 w-7 shrink-0 place-items-center rounded-lg bg-sky-700/[0.08] text-sky-800 dark:bg-sky-300/10 dark:text-sky-200">
        <Icon name="gift" size="sm" aria-hidden="true" />
      </span>
      <span class="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-2.5 gap-y-0.5 leading-relaxed">
        <span class="break-words font-semibold text-gray-900 dark:text-gray-100">{{ activeCampaign.name }}</span>
        <span class="text-gray-600 dark:text-gray-300">{{ t('campaigns.dashboard.reward') }}</span>
      </span>
      <span class="flex shrink-0 items-center gap-1 whitespace-nowrap font-medium text-sky-800 dark:text-sky-200">
        {{ t('campaigns.dashboard.action') }}
        <Icon name="chevronRight" size="xs" aria-hidden="true" />
      </span>
    </RouterLink>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useNow } from '@vueuse/core'
import { campaignsAPI, type Campaign } from '@/api/campaigns'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const campaign = ref<Campaign | null>(null)
const now = useNow({ interval: 30_000 })
const affiliateUserId = computed(() =>
  !authStore.isSimpleMode && resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.affiliate)
    ? authStore.user?.id
    : undefined
)
const activeCampaign = computed(() => {
  const current = campaign.value
  if (current?.type !== 'first_invite_recharge' || current.status !== 'active') return null
  const endsAt = Math.min(Date.parse(current.ends_at), current.stopped_at ? Date.parse(current.stopped_at) : Infinity)
  return now.value.getTime() < endsAt ? current : null
})

watch(affiliateUserId, async (userId, _, onCleanup) => {
  campaign.value = null
  if (!userId) return
  let current = true
  onCleanup(() => { current = false })
  try {
    const result = await campaignsAPI.user()
    if (current) campaign.value = result.campaign
  } catch {
    // The optional campaign link can be omitted if its information is unavailable.
  }
}, { immediate: true })
</script>
