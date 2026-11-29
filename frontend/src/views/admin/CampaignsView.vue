<template>
  <AppLayout>
    <div class="mx-auto max-w-[90rem] space-y-5">
      <div class="flex flex-wrap justify-end gap-2">
        <button type="button" class="btn btn-secondary" :disabled="loading" @click="loadCampaigns">
          <Icon name="refresh" size="sm" :class="{ 'motion-safe:animate-spin': loading }" />
          {{ t('common.refresh') }}
        </button>
        <button type="button" class="btn btn-primary" :disabled="loading" @click="openEditor()">
          <Icon name="plus" size="sm" />
          {{ t('campaigns.create') }}
        </button>
      </div>

      <div v-if="loading && !campaigns.length" class="flex justify-center py-16">
        <LoadingSpinner />
      </div>
      <div v-else-if="listError" class="card p-6 text-sm text-red-700 dark:text-red-300" role="alert">
        {{ listError }}
      </div>
      <div v-else-if="!campaigns.length" class="card flex flex-col items-center gap-2 px-5 py-14 text-center">
        <Icon name="gift" size="lg" class="mb-1 text-gray-400 dark:text-dark-400" />
        <h2 class="font-semibold">{{ t('campaigns.empty') }}</h2>
        <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('campaigns.emptyDescription') }}</p>
      </div>

      <div v-else class="grid items-start gap-5 xl:grid-cols-[20rem_minmax(0,1fr)]">
        <section class="card overflow-hidden">
          <article
            v-for="campaign in campaigns"
            :key="campaign.id"
            :class="[
              'border-b border-gray-100 px-4 py-4 last:border-0 dark:border-dark-700',
              selectedId === campaign.id ? 'bg-gray-50 dark:bg-dark-700/50' : '',
            ]"
          >
            <button
              type="button"
              class="group flex w-full items-start justify-between gap-3 rounded-md text-left focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary-500"
              :aria-pressed="selectedId === campaign.id"
              @click="selectCampaign(campaign.id)"
            >
              <span class="min-w-0">
                <span class="block break-words text-sm font-semibold text-gray-900 dark:text-white">{{ campaign.name }}</span>
                <span class="mt-1 block text-xs text-gray-500 dark:text-dark-400">{{ t(`campaigns.types.${campaign.type}`) }}</span>
              </span>
              <span class="badge shrink-0" :class="campaignBadge[campaign.status]">{{ t(`campaigns.statuses.${campaign.status}`) }}</span>
            </button>
            <div class="mt-3 space-y-1 text-xs text-gray-500 dark:text-dark-400">
              <div class="flex justify-between gap-2">
                <span>{{ t('campaigns.startsAt') }}</span>
                <time :datetime="campaign.starts_at" class="tabular-nums">{{ formatCampaignTime(campaign.starts_at) }}</time>
              </div>
              <div class="flex justify-between gap-2">
                <span>{{ t('campaigns.endsAt') }}</span>
                <time :datetime="displayEnd(campaign)" class="tabular-nums">{{ formatCampaignTime(displayEnd(campaign)) }}</time>
              </div>
            </div>
            <div v-if="campaign.status === 'draft' || campaign.status === 'active' || campaign.status === 'scheduled'" class="mt-3 flex flex-wrap items-center gap-2">
              <template v-if="campaign.status === 'draft'">
                <button type="button" class="btn btn-secondary btn-sm" @click="openEditor(campaign)">{{ t('campaigns.edit') }}</button>
                <button type="button" class="btn btn-primary btn-sm" @click="confirmAction = { campaign, kind: 'publish' }">{{ t('campaigns.publish') }}</button>
              </template>
              <button v-else type="button" class="btn btn-secondary btn-sm" @click="confirmAction = { campaign, kind: 'end' }">
                {{ t(campaign.status === 'scheduled' ? 'campaigns.cancelScheduled' : 'campaigns.end') }}
              </button>
            </div>
          </article>
        </section>

        <section v-if="selectedCampaign" class="card min-w-0 overflow-hidden">
          <div class="flex flex-wrap items-end justify-between gap-3 border-b border-gray-100 px-4 py-4 dark:border-dark-700 sm:px-5">
            <div class="min-w-0">
              <h2 class="break-words text-base font-semibold text-gray-900 dark:text-white">{{ selectedCampaign.name }} · {{ t('campaigns.rewards') }}</h2>
              <p class="mt-0.5 text-xs text-gray-500 dark:text-dark-400">{{ t('campaigns.timeZone') }}</p>
            </div>
            <form class="flex min-w-0 items-center gap-2" @submit.prevent="filterRewards">
              <label class="sr-only" for="campaign-order-filter">{{ t('campaigns.orderId') }}</label>
              <input
                id="campaign-order-filter"
                v-model.trim="orderInput"
                class="input min-w-0 max-w-44"
                type="text"
                inputmode="numeric"
                :placeholder="t('campaigns.orderSearch')"
              />
              <button type="submit" class="btn btn-secondary shrink-0" :aria-label="t('common.search')" :disabled="rewardsLoading">
                <Icon name="search" size="sm" />
              </button>
            </form>
          </div>

          <div v-if="rewardsLoading" class="flex justify-center py-14" aria-live="polite">
            <LoadingSpinner />
          </div>
          <div v-else-if="rewardsError" class="p-5 text-sm text-red-700 dark:text-red-300" role="alert">
            {{ rewardsError }}
          </div>
          <p v-else-if="!rewards.length" class="px-5 py-14 text-center text-sm text-gray-500 dark:text-dark-400">{{ t('campaigns.rewardEmpty') }}</p>
          <div v-else class="overflow-x-auto">
            <table class="w-full min-w-[50rem] text-left text-sm">
              <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-700/40 dark:text-dark-400">
                <tr>
                  <th scope="col" class="px-4 py-3 font-medium">{{ t('campaigns.orderId') }}</th>
                  <th scope="col" class="px-4 py-3 font-medium">{{ t('campaigns.userId') }}</th>
                  <th scope="col" class="px-4 py-3 text-right font-medium">{{ t('campaigns.issued') }}</th>
                  <th scope="col" class="px-4 py-3 text-right font-medium">{{ t('campaigns.recovered') }}</th>
                  <th scope="col" class="px-4 py-3 text-right font-medium">{{ t('campaigns.shortfall') }}</th>
                  <th scope="col" class="px-4 py-3 font-medium">{{ t('campaigns.status') }}</th>
                  <th scope="col" class="px-4 py-3 font-medium">{{ t('campaigns.creditedAt') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="reward in rewards" :key="reward.id" class="border-t border-gray-100 dark:border-dark-700">
                  <td class="px-4 py-3 tabular-nums">{{ reward.order_id ? `#${reward.order_id}` : '—' }}</td>
                  <td class="whitespace-nowrap px-4 py-3"><span class="tabular-nums">#{{ reward.user_id }}</span> <span class="text-xs text-gray-500 dark:text-dark-400">{{ t(`campaigns.role.${reward.role}`) }}</span></td>
                  <td class="px-4 py-3 text-right font-medium tabular-nums">{{ formatCurrency(reward.amount_usd) }}</td>
                  <td class="px-4 py-3 text-right tabular-nums">{{ moneyOrDash(reward.recovered_usd) }}</td>
                  <td class="px-4 py-3 text-right tabular-nums" :class="{ 'text-amber-700 dark:text-amber-300': reward.unrecovered_usd > 0 }">{{ moneyOrDash(reward.unrecovered_usd) }}</td>
                  <td class="px-4 py-3">
                    <span class="badge whitespace-nowrap" :class="rewardBadge[reward.status]" :title="reward.recovered_at ? formatCampaignTime(reward.recovered_at) : undefined">{{ t(`campaigns.rewardStatuses.${reward.status}`) }}</span>
                  </td>
                  <td class="whitespace-nowrap px-4 py-3 text-xs tabular-nums text-gray-500 dark:text-dark-400"><time :datetime="reward.credited_at">{{ formatCampaignTime(reward.credited_at) }}</time></td>
                </tr>
              </tbody>
            </table>
          </div>
          <Pagination
            v-if="total > 0 && !rewardsLoading && !rewardsError"
            :page="page"
            :page-size="pageSize"
            :total="total"
            @update:page="jumpToPage"
            @update:page-size="changePageSize"
          />
        </section>
      </div>
    </div>

    <BaseDialog :show="editing" :title="t(draftId === undefined ? 'campaigns.create' : 'campaigns.edit')" @close="closeEditor">
      <form id="campaign-draft-form" class="space-y-4" @submit.prevent="saveDraft">
        <div>
          <label for="campaign-type" class="input-label">{{ t('campaigns.type') }}</label>
          <select id="campaign-type" v-model="draft.type" class="input" :disabled="saving">
            <option value="first_invite_recharge">{{ t('campaigns.types.first_invite_recharge') }}</option>
          </select>
        </div>
        <div>
          <label for="campaign-name" class="input-label">{{ t('campaigns.name') }}</label>
          <input id="campaign-name" v-model.trim="draft.name" type="text" class="input" maxlength="120" required :disabled="saving" />
        </div>
        <fieldset class="min-w-0">
          <legend class="mb-2 text-xs text-gray-500 dark:text-dark-400">{{ t('campaigns.timeZone') }}</legend>
          <div class="grid gap-3 sm:grid-cols-2">
            <div class="min-w-0">
              <label for="campaign-start" class="input-label">{{ t('campaigns.startsAt') }}</label>
              <input id="campaign-start" v-model="draft.starts_at" type="datetime-local" class="input" required :disabled="saving" />
            </div>
            <div class="min-w-0">
              <label for="campaign-end" class="input-label">{{ t('campaigns.endsAt') }}</label>
              <input id="campaign-end" v-model="draft.ends_at" type="datetime-local" class="input" required :disabled="saving" />
            </div>
          </div>
        </fieldset>
        <div class="rounded-xl bg-gray-50 p-3 text-xs leading-relaxed text-gray-600 dark:bg-dark-700/50 dark:text-dark-300">
          {{ t(`campaigns.rules.${draft.type}.summary`) }} {{ t(`campaigns.rules.${draft.type}.details`) }}
        </div>
        <p v-if="formError" class="text-sm text-red-700 dark:text-red-300" role="alert">{{ formError }}</p>
      </form>
      <template #footer>
        <div class="flex justify-end gap-2">
          <button type="button" class="btn btn-secondary" :disabled="saving" @click="closeEditor">{{ t('common.cancel') }}</button>
          <button type="submit" form="campaign-draft-form" class="btn btn-primary" :disabled="saving">{{ t('common.save') }}</button>
        </div>
      </template>
    </BaseDialog>

    <ConfirmDialog
      :show="Boolean(confirmAction)"
      :title="confirmationTitle"
      :message="confirmationMessage"
      :confirm-text="confirmationTitle"
      :danger="confirmAction?.kind === 'end'"
      @cancel="cancelConfirmation"
      @confirm="updateCampaign"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import { campaignsAPI, type Campaign, type CampaignDraft, type CampaignReward, type CampaignRewardStatus, type CampaignStatus } from '@/api/campaigns'
import { useAppStore } from '@/stores/app'
import { campaignTimeInput, formatCampaignTime, parseCampaignTimeInput } from '@/utils/campaignTime'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatCurrency } from '@/utils/format'

const { t } = useI18n()
const appStore = useAppStore()
const campaigns = ref<Campaign[]>([])
const selectedId = ref<number>()
const selectedCampaign = computed(() => campaigns.value.find(campaign => campaign.id === selectedId.value))
const loading = ref(false)
const listError = ref('')
const rewardsLoading = ref(false)
const rewardsError = ref('')
const rewards = ref<CampaignReward[]>([])
const orderInput = ref('')
const orderId = ref<number>()
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
let rewardRequest = 0

const draftDefaults: CampaignDraft = { type: 'first_invite_recharge', name: '', starts_at: '', ends_at: '' }
const draft = reactive<CampaignDraft>({ ...draftDefaults })
const draftId = ref<number>()
const editing = ref(false)
const saving = ref(false)
const formError = ref('')
const actionBusy = ref(false)
const confirmAction = ref<{ kind: 'publish' | 'end'; campaign: Campaign }>()

const campaignBadge: Record<CampaignStatus, string> = {
  draft: 'badge-gray',
  scheduled: 'badge-primary',
  active: 'badge-success',
  settling: 'badge-warning',
  ended: 'badge-gray',
}
const rewardBadge: Record<CampaignRewardStatus, string> = {
  issued: 'badge-success',
  recovery_pending: 'badge-warning',
  recovered: 'badge-gray',
  recovery_shortfall: 'badge-warning',
}

const confirmationTitle = computed(() => {
  if (confirmAction.value?.kind === 'publish') return t('campaigns.publish')
  return t(confirmAction.value?.campaign.status === 'scheduled' ? 'campaigns.cancelScheduled' : 'campaigns.end')
})

const confirmationMessage = computed(() => {
  const action = confirmAction.value
  if (!action) return ''
  const key = action.kind === 'publish'
    ? 'campaigns.publishConfirm'
    : action.campaign.status === 'scheduled' ? 'campaigns.cancelScheduledConfirm' : 'campaigns.endConfirm'
  return t(key, { name: action.campaign.name })
})

function displayEnd(campaign: Campaign): string {
  // A scheduled campaign can be stopped before its enrollment begins.
  return campaign.stopped_at && Date.parse(campaign.stopped_at) >= Date.parse(campaign.starts_at)
    ? campaign.stopped_at
    : campaign.ends_at
}

function moneyOrDash(amount: number): string {
  return amount > 0 ? formatCurrency(amount) : '—'
}

function showApiError(error: unknown, fallback: string): string {
  return extractI18nErrorMessage(error, t, 'campaigns.errors', t(fallback))
}

async function loadCampaigns(): Promise<void> {
  loading.value = true
  listError.value = ''
  try {
    campaigns.value = await campaignsAPI.list() ?? []
    if (!selectedCampaign.value && campaigns.value[0]) {
      selectCampaign(campaigns.value[0].id)
    } else if (selectedCampaign.value) {
      void loadRewards()
    }
  } catch (error) {
    listError.value = showApiError(error, 'campaigns.listFailed')
  } finally {
    loading.value = false
  }
}

function selectCampaign(id: number): void {
  if (selectedId.value === id) return
  selectedId.value = id
  orderId.value = undefined
  orderInput.value = ''
  page.value = 1
  total.value = 0
  rewards.value = []
  void loadRewards()
}

async function loadRewards(): Promise<void> {
  const id = selectedId.value
  if (id === undefined) return
  const request = ++rewardRequest
  rewardsLoading.value = true
  rewardsError.value = ''
  try {
    const response = await campaignsAPI.rewards(id, { page: page.value, page_size: pageSize.value, order_id: orderId.value })
    if (request !== rewardRequest) return
    rewards.value = response.items ?? []
    total.value = response.total
    page.value = response.page
  } catch (error) {
    if (request === rewardRequest) rewardsError.value = showApiError(error, 'campaigns.rewardsFailed')
  } finally {
    if (request === rewardRequest) rewardsLoading.value = false
  }
}

function filterRewards(): void {
  const value = orderInput.value
  const parsed = Number(value)
  if (value && (!/^\d+$/.test(value) || !Number.isSafeInteger(parsed) || parsed <= 0)) {
    appStore.showError(t('campaigns.invalidOrderId'))
    return
  }
  orderId.value = value ? parsed : undefined
  page.value = 1
  void loadRewards()
}

function jumpToPage(value: number): void {
  page.value = value
  void loadRewards()
}

function changePageSize(value: number): void {
  pageSize.value = value
  jumpToPage(1)
}

function openEditor(campaign?: Campaign): void {
  draftId.value = campaign?.id
  formError.value = ''
  Object.assign(draft, draftDefaults)
  if (campaign) {
    draft.type = campaign.type
    draft.name = campaign.name
    draft.starts_at = campaignTimeInput(campaign.starts_at)
    draft.ends_at = campaignTimeInput(campaign.ends_at)
  }
  editing.value = true
}

function closeEditor(): void {
  if (!saving.value) editing.value = false
}

function upsertCampaign(campaign: Campaign): void {
  const index = campaigns.value.findIndex(item => item.id === campaign.id)
  if (index < 0) {
    campaigns.value.unshift(campaign)
  } else {
    campaigns.value[index] = campaign
  }
  selectCampaign(campaign.id)
}

async function saveDraft(): Promise<void> {
  if (saving.value) return
  formError.value = ''
  let input: CampaignDraft
  try {
    input = { ...draft, starts_at: parseCampaignTimeInput(draft.starts_at), ends_at: parseCampaignTimeInput(draft.ends_at) }
    if (!input.name || input.starts_at >= input.ends_at) throw new RangeError('Invalid campaign draft')
  } catch {
    formError.value = t('campaigns.invalidForm')
    return
  }
  saving.value = true
  try {
    upsertCampaign(await campaignsAPI.saveDraft(input, draftId.value))
    editing.value = false
    appStore.showSuccess(t('campaigns.saved'))
  } catch (error) {
    formError.value = showApiError(error, 'campaigns.saveFailed')
  } finally {
    saving.value = false
  }
}

function cancelConfirmation(): void {
  if (!actionBusy.value) confirmAction.value = undefined
}

async function updateCampaign(): Promise<void> {
  const action = confirmAction.value
  if (!action || actionBusy.value) return
  actionBusy.value = true
  const isPublish = action.kind === 'publish'
  try {
    upsertCampaign(await (isPublish ? campaignsAPI.publish(action.campaign.id) : campaignsAPI.end(action.campaign.id)))
    appStore.showSuccess(t(isPublish ? 'campaigns.published' : 'campaigns.stopped'))
    confirmAction.value = undefined
  } catch (error) {
    appStore.showError(showApiError(error, 'campaigns.updateFailed'))
  } finally {
    actionBusy.value = false
  }
}

onMounted(() => void loadCampaigns())
</script>
