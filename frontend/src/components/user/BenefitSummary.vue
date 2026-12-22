<template>
  <section v-if="error || overview?.grants.length" class="card mb-6 space-y-4 p-4 sm:p-5" aria-live="polite">
    <div class="flex items-center justify-between gap-2">
      <h2 class="flex items-center gap-2 text-sm font-semibold"><Icon name="gift" size="md" />{{ t('benefits.today') }}</h2>
      <button class="inline-flex items-center gap-2 text-xs text-gray-500 dark:text-dark-300" :disabled="busy"
        :aria-label="t('common.refresh')" @click="load">
        {{ t('benefits.refresh') }}<Icon name="refresh" size="sm" :class="{ 'motion-safe:animate-spin': busy }" />
      </button>
    </div>
    <p v-if="error" class="text-sm" role="alert">{{ t('benefits.failed') }} <button class="underline" @click="load">{{ t('common.tryAgain') }}</button></p>
    <template v-else-if="overview">
      <div class="flex flex-wrap gap-x-6 gap-y-2 text-xs text-gray-500 dark:text-dark-300 sm:gap-x-10">
        <div v-for="metric in metrics" :key="metric.label" class="space-y-1">
          <p class="flex items-center gap-1">
            {{ t('benefits.' + metric.label) }}
            <button v-if="metric.label === 'balance'" :aria-label="balanceHidden ? t('common.showBalance') : t('common.hideBalance')"
              class="inline-flex p-0.5" @click="toggleBalanceVisibility">
              <Icon :name="balanceHidden ? 'eyeOff' : 'eye'" size="xs" />
            </button>
          </p>
          <p class="text-lg font-semibold tabular-nums text-gray-900 dark:text-white sm:text-xl">{{ metric.amount }}</p>
        </div>
      </div>
      <p v-if="overview.paused_reason === 'debt'" class="rounded-xl bg-amber-500/10 p-3 text-sm text-amber-700 dark:text-amber-300">
        {{ t('benefits.debt', { amount: displayBalance(-overview.balance) }) }}
      </p>
      <article v-for="grant in overview.grants" :key="grant.id" class="space-y-2 border-t border-gray-200 pt-3 dark:border-dark-700">
        <div class="flex flex-wrap items-baseline justify-between gap-2">
          <strong class="break-words text-sm">{{ grant.name }}</strong>
          <span class="text-xs tabular-nums">{{ t('benefits.used') }} {{ creditAmount(grant.used) }} / {{ creditAmount(grant.daily_usd) }}</span>
        </div>
        <div class="h-1 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700">
          <div class="h-full rounded-full bg-emerald-500" :style="{width: Math.min(100, grant.used / grant.daily_usd * 100) + '%'}" />
        </div>
        <div class="flex flex-wrap items-center gap-1.5 text-xs text-gray-500 dark:text-dark-300">
          <GroupBadge v-for="id in grant.group_ids" :key="id" :name="groups.get(id)?.name ?? '#' + id"
            :platform="groups.get(id)?.display_platform || groups.get(id)?.platform" />
          <span class="break-all">{{ grant.models.join(' · ') || t('benefits.all') }}</span>
          <span v-if="grant.expires_at" class="ml-auto">{{ t('benefits.until', {date: formatCampaignTime(grant.expires_at)}) }} (UTC+8)</span>
        </div>
      </article>
      <p class="text-xs text-gray-500 dark:text-dark-300">{{ t('benefits.notice') }}</p>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { benefitsAPI, creditAmount, type BenefitOverview } from '@/api/benefits'
import { useBalanceVisibility } from '@/composables/useBalanceVisibility'
import { getAvailable } from '@/api/groups'
import GroupBadge from '@/components/common/GroupBadge.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatCampaignTime } from '@/utils/campaignTime'
import type { Group } from '@/types'

const { t } = useI18n()
const overview = ref<BenefitOverview>()
const groups = ref(new Map<number, Group>())
const busy = ref(false)
const error = ref(false)
const { balanceHidden, toggleBalanceVisibility } = useBalanceVisibility()
const displayBalance = (value: number) => balanceHidden.value ? '$••••' : creditAmount(value)
const metrics = computed(() => overview.value ? [
  { label: 'remaining', amount: creditAmount(overview.value.remaining) },
  { label: 'used', amount: creditAmount(overview.value.grants.reduce((sum, g) => sum + g.used, 0)) },
  { label: 'balance', amount: displayBalance(overview.value.balance) },
] : [])
let timer: ReturnType<typeof setTimeout> | undefined
let disposed = false
async function load() {
  if (busy.value) return
  busy.value = true
  error.value = false
  clearTimeout(timer)
  try {
    const data = await benefitsAPI.mine()
    overview.value = data
    if (!data.grants.length || disposed) return
    const times = [Date.parse(data.reset_at), ...data.grants.flatMap(g => g.expires_at ? [Date.parse(g.expires_at)] : [])]
    groups.value = new Map((await getAvailable()).map(g => [g.id, g]))
    const delay = Math.min(...times) - Date.now() + 500
    if (!disposed) timer = setTimeout(load, delay > 0 ? delay : 30_000)
  } catch {
    error.value = true
  } finally {
    busy.value = false
  }
}
onMounted(load)
onUnmounted(() => { disposed = true; clearTimeout(timer) })
</script>
