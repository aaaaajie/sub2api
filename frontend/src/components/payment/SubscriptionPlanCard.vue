<template>
  <article class="flex h-full min-w-0 flex-col rounded-2xl border border-gray-200/90 bg-white p-5 dark:border-white/10 dark:bg-dark-900 sm:p-6">
    <header class="min-w-0">
      <div class="inline-flex max-w-full items-center gap-1.5 rounded-full border border-gray-200 px-2.5 py-1 text-xs font-medium text-gray-600 dark:border-white/10 dark:text-gray-300">
        <PlatformIcon :platform="plan.group_platform as GroupPlatform | undefined" :class="platformIconClass(platform)" size="xs" aria-hidden="true" />
        <span class="min-w-0 break-words [overflow-wrap:anywhere]">{{ platformLabel(platform) }}</span>
      </div>
      <h3
        :title="plan.name"
        class="mt-3 line-clamp-2 min-w-0 break-words text-lg font-semibold leading-7 tracking-tight text-gray-950 [overflow-wrap:anywhere] dark:text-gray-50"
      >
        {{ plan.name }}
      </h3>
      <p
        v-if="plan.description"
        :title="plan.description"
        class="mt-1 line-clamp-2 break-words text-sm leading-relaxed text-gray-500 [overflow-wrap:anywhere] dark:text-gray-400"
      >
        {{ plan.description }}
      </p>
    </header>

    <div class="mt-5 border-b border-gray-100 pb-4 dark:border-white/[0.08]">
      <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1.5">
        <div class="inline-flex min-w-0 max-w-full flex-wrap items-baseline gap-x-1.5 text-gray-950 dark:text-gray-50">
          <span class="min-w-0 break-words text-3xl font-semibold leading-none tracking-tight tabular-nums [overflow-wrap:anywhere] sm:text-4xl">{{ formatPlanPrice(plan.price) }}</span>
          <span v-if="plan.currency" class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ plan.currency }}</span>
        </div>
        <span class="whitespace-nowrap text-xs text-gray-500 dark:text-gray-400">/ {{ validitySuffix }}</span>
      </div>
      <div v-if="plan.original_price" class="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
        <del class="text-gray-500 tabular-nums dark:text-gray-400">{{ formatPlanPrice(plan.original_price) }}<template v-if="plan.currency"> {{ plan.currency }}</template></del>
        <span v-if="discountText" class="rounded-md bg-gray-100 px-1.5 py-0.5 font-medium tabular-nums text-gray-700 dark:bg-white/[0.07] dark:text-gray-200">{{ discountText }}</span>
      </div>
    </div>

    <dl class="mt-4 grid gap-x-3 gap-y-3 rounded-xl bg-gray-50 p-3.5 text-sm dark:bg-white/[0.035]" :class="allowanceItems.length === 3 ? 'grid-cols-3' : 'grid-cols-2'">
      <div v-for="item in allowanceItems" :key="item.label" class="min-w-0">
        <dt class="break-words text-xs leading-relaxed text-gray-500 [overflow-wrap:anywhere] dark:text-gray-400">{{ item.label }}</dt>
        <dd class="mt-0.5 break-words font-semibold leading-snug text-gray-900 tabular-nums [overflow-wrap:anywhere] dark:text-gray-100">{{ item.value }}</dd>
      </div>
      <div v-if="hasPeakRate" class="col-span-full flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 border-t border-gray-200/80 pt-2.5 text-xs dark:border-white/[0.08]">
        <dt class="text-gray-500 dark:text-gray-400">{{ t('payment.planCard.peakRate') }}</dt>
        <dd class="min-w-0 break-words font-medium tabular-nums text-gray-700 [overflow-wrap:anywhere] dark:text-gray-200">{{ peakRateDisplay }}</dd>
      </div>
      <div v-if="modelScopeLabels.length" class="col-span-full flex flex-wrap items-center justify-between gap-x-3 gap-y-1 border-t border-gray-200/80 pt-2.5 text-xs dark:border-white/[0.08]">
        <dt class="text-gray-500 dark:text-gray-400">{{ t('payment.planCard.models') }}</dt>
        <dd class="flex min-w-0 flex-wrap gap-1">
          <span v-for="scope in modelScopeLabels" :key="scope" class="min-w-0 break-words rounded-md bg-white px-1.5 py-0.5 font-medium text-gray-700 [overflow-wrap:anywhere] dark:bg-white/[0.07] dark:text-gray-200">
            {{ scope }}
          </span>
        </dd>
      </div>
    </dl>

    <ul v-if="plan.features.length" class="mt-4 space-y-1.5">
      <li v-for="feature in plan.features" :key="feature" class="flex items-start gap-2 text-xs leading-relaxed text-gray-600 dark:text-gray-300">
        <Icon name="check" size="xs" class="mt-0.5 shrink-0 text-gray-500 dark:text-gray-400" aria-hidden="true" />
        <span class="min-w-0 break-words [overflow-wrap:anywhere]">{{ feature }}</span>
      </li>
    </ul>

    <div class="mt-auto pt-5">
      <button
        type="button"
        :aria-label="`${actionLabel} ${plan.name}`"
        class="flex min-h-11 w-full items-center justify-between gap-2 rounded-xl border border-gray-200 bg-gray-50 px-3.5 py-2.5 text-left text-sm font-semibold text-gray-900 transition-colors hover:border-gray-400 hover:bg-gray-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 focus-visible:ring-offset-2 dark:border-white/10 dark:bg-white/[0.05] dark:text-gray-100 dark:hover:border-white/25 dark:hover:bg-white/[0.09] dark:focus-visible:ring-offset-dark-900"
        @click="emit('select', plan)"
      >
        <span class="min-w-0 break-words [overflow-wrap:anywhere]">{{ actionLabel }}</span>
        <Icon name="arrowRight" size="sm" class="shrink-0" aria-hidden="true" />
      </button>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { SubscriptionPlan } from '@/types/payment'
import type { GroupPlatform, UserSubscription } from '@/types'
import { useAppStore } from '@/stores/app'
import { hasPeakRate as groupHasPeakRate, formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'
import { platformIconClass, platformLabel } from '@/utils/platformColors'
import { formatPaymentAmount } from '@/components/payment/currency'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import { planValiditySuffix } from './validity'

const props = defineProps<{ plan: SubscriptionPlan; activeSubscriptions?: UserSubscription[] }>()
const emit = defineEmits<{ select: [plan: SubscriptionPlan] }>()
const { t, locale } = useI18n()
const appStore = useAppStore()

const platform = computed(() => props.plan.group_platform || '')
const isRenewal = computed(() =>
  props.activeSubscriptions?.some(s => s.group_id === props.plan.group_id && s.status === 'active') ?? false
)
const actionLabel = computed(() => t(isRenewal.value ? 'payment.renewNow' : 'payment.subscribeNow'))
const validitySuffix = computed(() => planValiditySuffix(props.plan, t))

function formatPlanPrice(amount: number): string {
  return formatPaymentAmount(amount, props.plan.currency || 'USD', locale.value)
}

const discountText = computed(() => {
  const originalPrice = props.plan.original_price
  if (!originalPrice || originalPrice <= 0) return ''
  const pct = Math.round((1 - props.plan.price / originalPrice) * 100)
  return pct > 0 ? `-${pct}%` : ''
})

const allowanceItems = computed(() => {
  const { daily_limit_usd, weekly_limit_usd, monthly_limit_usd, subscription_concurrency, rate_multiplier } = props.plan
  const items = [
    { label: t('payment.planCard.dailyLimit'), amount: daily_limit_usd },
    { label: t('payment.planCard.weeklyLimit'), amount: weekly_limit_usd },
    { label: t('payment.planCard.monthlyLimit'), amount: monthly_limit_usd },
  ].flatMap(({ label, amount }) => amount == null ? [] : [{ label, value: `$${amount}` }])

  if (items.length === 0) {
    items.push({ label: t('payment.planCard.quota'), value: t('payment.planCard.unlimited') })
  }
  if (subscription_concurrency) {
    items.push({ label: t('payment.planCard.concurrency'), value: String(subscription_concurrency) })
  }
  items.push({ label: t('payment.planCard.rate'), value: `×${Number((rate_multiplier ?? 1).toPrecision(10))}` })
  return items
})

const hasPeakRate = computed(() => groupHasPeakRate(props.plan))
const peakRateDisplay = computed(() =>
  formatPeakRateWindow(props.plan, serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset))
)

const MODEL_SCOPE_LABELS: Record<string, string> = {
  claude: 'Claude',
  gemini_text: 'Gemini',
  gemini_image: 'Imagen',
}
const modelScopeLabels = computed(() =>
  platform.value === 'antigravity' ? (props.plan.supported_model_scopes ?? []).map(scope => MODEL_SCOPE_LABELS[scope] || scope) : []
)
</script>
