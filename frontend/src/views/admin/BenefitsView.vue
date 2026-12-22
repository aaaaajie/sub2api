<template>
  <AppLayout>
    <div class="mx-auto max-w-6xl space-y-5">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="text-sm text-gray-500 dark:text-dark-300">{{ t('benefits.intro') }}</p>
        <button class="btn btn-primary" :disabled="loading || !!error" @click="edit()">
          <Icon name="plus" size="sm" />{{ t('benefits.create') }}
        </button>
      </div>
      <div v-if="error" class="card p-6 text-sm" role="alert">
        {{ error }} <button class="underline" @click="load">{{ t('common.tryAgain') }}</button>
      </div>
      <LoadingSpinner v-else-if="loading && !items.length" />
      <div v-else-if="!items.length" class="card flex flex-col items-center gap-3 py-16">
        <Icon name="gift" size="lg" />{{ t('benefits.empty') }}
      </div>
      <div v-else class="grid gap-4 lg:grid-cols-2">
        <article v-for="item in items" :key="item.id" class="card flex flex-col gap-5 p-5">
          <header class="flex items-start justify-between gap-2">
            <div class="min-w-0">
              <h2 class="break-words text-base font-semibold">{{ item.name }}</h2>
              <p class="mt-1 text-xs text-gray-500 dark:text-dark-300">{{ item.expires_at ? t('benefits.until', {date: formatCampaignTime(item.expires_at)}) : t('benefits.forever') }}</p>
            </div>
            <span class="shrink-0 rounded-full px-2.5 py-1 text-xs font-medium"
              :class="status(item) === 'enabled' ? 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300' : 'bg-gray-500/10 text-gray-500 dark:text-dark-300'">
              {{ t('benefits.' + status(item)) }}
            </span>
          </header>
          <div class="flex flex-wrap items-baseline gap-2">
            <strong class="text-3xl font-semibold tracking-tight tabular-nums">{{ creditAmount(item.daily_usd) }}</strong>
            <span class="text-xs text-gray-500 dark:text-dark-300">/ {{ t('benefits.perDay') }}</span>
            <span class="ml-auto flex items-center gap-1 text-sm"><Icon name="users" size="sm" />{{ t('benefits.count', { n: item.members || 0 }) }}</span>
          </div>
          <div class="flex flex-wrap gap-1.5">
            <GroupBadge v-for="id in item.group_ids" :key="id" :name="groupMap.get(id)?.name ?? '#' + id"
              :platform="groupMap.get(id)?.display_platform || groupMap.get(id)?.platform" />
          </div>
          <p class="break-all text-xs text-gray-500 dark:text-dark-300">{{ item.models.join(' · ') || t('benefits.all') }}</p>
          <footer class="mt-auto flex flex-wrap items-center gap-2 border-t border-gray-200 pt-4 dark:border-dark-700">
            <button class="btn btn-primary btn-sm" @click="membersFor = item">{{ t('benefits.members') }}</button>
            <button class="btn btn-secondary btn-sm" @click="edit(item)">{{ t('common.edit') }}</button>
            <button v-if="status(item) !== 'expired'" class="ml-auto text-xs font-medium hover:underline" :disabled="saving"
              @click="item.enabled ? pausing = item : save({...item, enabled:true})">{{ t(item.enabled ? 'benefits.pause' : 'benefits.enable') }}</button>
          </footer>
        </article>
      </div>
    </div>
    <BenefitEditor v-if="draft" :benefit="draft" :groups="groups" :saving="saving" @close="draft = null" @save="save" />
    <BenefitMembers v-if="membersFor" :benefit="membersFor" @close="membersFor = null" @changed="load" />
    <ConfirmDialog :show="!!pausing" :title="t('benefits.pause') + ' · ' + (pausing?.name || '')" :message="t('benefits.closed')"
      :confirm-text="t('benefits.pause')" @cancel="pausing = null" @confirm="pausing && save({...pausing, enabled:false})" />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { benefitsAPI, creditAmount, type Benefit } from '@/api/benefits'
import { getAllIncludingInactive } from '@/api/admin/groups'
import type { AdminGroup } from '@/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import BenefitEditor from '@/components/admin/BenefitEditor.vue'
import BenefitMembers from '@/components/admin/BenefitMembers.vue'
import { formatCampaignTime } from '@/utils/campaignTime'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
const app = useAppStore()
const items = ref<Benefit[]>([])
const groups = ref<AdminGroup[]>([])
const groupMap = computed(() => new Map(groups.value.map(g => [g.id, g])))
const draft = ref<Benefit | null>(null)
const membersFor = ref<Benefit | null>(null)
const pausing = ref<Benefit | null>(null)
const saving = ref(false)
const loading = ref(false)
const error = ref('')
const status = (b: Benefit) => b.expires_at && Date.parse(b.expires_at) <= Date.now() ? 'expired' : b.enabled ? 'enabled' : 'paused'

async function load() {
  loading.value = true
  error.value = ''
  try {
    const [config, plans] = await Promise.all([getAllIncludingInactive(), benefitsAPI.list()])
    groups.value = config.filter(g => g.subscription_type === 'standard')
    items.value = plans
  } catch {
    error.value = t('benefits.failed')
  } finally {
    loading.value = false
  }
}

function edit(item?: Benefit) {
  draft.value = item ?? { id: 0, name: '', daily_usd: 1, group_ids: [], models: [], enabled: true, expires_at: null }
}

async function save(item: Benefit) {
  if (saving.value) return
  saving.value = true
  try {
    await benefitsAPI.save(item)
    draft.value = null
    app.showSuccess(t('benefits.saved'))
    await load()
  } catch {
    app.showError(t('benefits.saveFailed'))
  } finally {
    saving.value = false
    pausing.value = null
  }
}

onMounted(load)
</script>
