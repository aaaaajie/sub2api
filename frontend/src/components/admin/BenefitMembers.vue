<template>
  <BaseDialog :show="true" :title="benefit.name + ' · ' + t('benefits.members')" width="wide" @close="!saving && emit('close')">
    <div class="flex flex-wrap gap-2">
      <button v-for="value in [false, true]" :key="String(value)" class="btn btn-sm"
        :class="assigned === value ? 'btn-primary' : 'btn-secondary'" :disabled="saving" @click="switchTab(value)">
        {{ t(value ? 'benefits.assigned' : 'benefits.assign') }}
      </button>
      <input v-model.trim="query" class="input min-w-40 flex-1" type="search" :placeholder="t('benefits.search')" :disabled="saving" />
    </div>
    <div class="mt-4 flex items-center justify-between text-xs">
      <label class="flex items-center gap-2">
        <input type="checkbox" :checked="allChecked" :disabled="saving || busy || !selectable.length" @change="togglePage" />
        {{ t('benefits.selectPage') }}
      </label>
      <span>{{ t('benefits.selected', { n: selected.length }) }}</span>
    </div>
    <div class="mt-2 min-h-32 divide-y divide-gray-100 dark:divide-dark-700">
      <p v-if="failed" class="py-6 text-sm" role="alert">{{ t('benefits.failed') }} <button class="underline" @click="refresh">{{ t('common.tryAgain') }}</button></p>
      <div v-else-if="busy" class="flex justify-center py-10"><LoadingSpinner /></div>
      <div v-else-if="!rows.length" class="py-8 text-center text-sm text-gray-500">{{ t('benefits.noUsers') }}</div>
      <template v-else>
        <label v-for="u in rows" :key="u.id" class="flex cursor-pointer items-center gap-3 py-2.5 text-sm">
          <input v-model="selected" type="checkbox" :value="u.id" :disabled="saving || u.disabled" class="accent-emerald-600" />
          <span class="min-w-0 flex-1 truncate">{{ u.email }}</span>
          <span class="text-xs text-gray-500 dark:text-dark-300">#{{ u.id }}</span>
          <span v-if="u.disabled" class="text-xs text-emerald-600">{{ t('benefits.assigned') }}</span>
          <span v-else-if="assigned" class="text-xs tabular-nums">{{ t('benefits.used') }} {{ creditAmount(u.used) }}</span>
        </label>
      </template>
    </div>
    <div v-if="pages > 1" class="mt-2 flex items-center justify-center gap-3 text-xs">
      <button :disabled="busy || page <= 1" class="btn btn-secondary btn-sm" @click="page--">{{ t('benefits.prev') }}</button>
      {{ page }} / {{ pages }}
      <button :disabled="busy || page >= pages" class="btn btn-secondary btn-sm" @click="page++">{{ t('benefits.next') }}</button>
    </div>
    <p v-if="selected.length > 1000" class="mt-3 text-sm text-red-500">{{ t('benefits.limit') }}</p>
    <template #footer>
      <button class="btn btn-secondary" :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button :disabled="busy || failed || saving || !selected.length || selected.length > 1000" class="btn btn-primary"
        @click="assigned ? confirming = true : apply()">{{ t(assigned ? 'benefits.remove' : 'benefits.assign') }} ({{ selected.length }})</button>
    </template>
  </BaseDialog>
  <ConfirmDialog :show="confirming" :title="t('benefits.remove')" :message="t('benefits.confirmRevoke', { n: selected.length, name: benefit.name })"
    danger @cancel="confirming = false" @confirm="apply" />
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { benefitsAPI, creditAmount, type Benefit, type BenefitMember } from '@/api/benefits'
import { list } from '@/api/admin/users'
import { useAppStore } from '@/stores/app'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'

const props = defineProps<{ benefit: Benefit }>()
const emit = defineEmits<{ close: [], changed: [] }>()
const { t } = useI18n()
const app = useAppStore()
const assigned = ref(false)
const members = ref<BenefitMember[]>([])
const selected = ref<number[]>([])
const query = ref('')
const page = ref(1)
const pageSize = 10
const pages = ref(1)
const busy = ref(false)
const failed = ref(false)
const saving = ref(false)
const confirming = ref(false)
const rows = ref<{id: number, email: string, used: number, disabled: boolean}[]>([])
const selectable = computed(() => rows.value.filter(u => !u.disabled).map(u => u.id))
const allChecked = computed(() => !!selectable.value.length && selectable.value.every(id => selected.value.includes(id)))

function togglePage() {
  selected.value = allChecked.value ? selected.value.filter(id => !selectable.value.includes(id))
    : [...new Set([...selected.value, ...selectable.value])]
}

function switchTab(value: boolean) {
  if (assigned.value === value) return
  assigned.value = value
  query.value = ''
  selected.value = []
  page.value = 1
}

const revision = ref(0)
let loadedRevision = -1
function refresh() {
  revision.value++
}
watch(query, () => { page.value = 1 })
watch([revision, assigned, query, page], ([version, showMembers, search, currentPage], _, onCleanup) => {
  busy.value = true
  failed.value = false
  rows.value = []
  const controller = new AbortController()
  const timeout = setTimeout(async () => {
    try {
      if (version !== loadedRevision) {
        const data = await benefitsAPI.members(props.benefit.id)
        if (controller.signal.aborted) return
        members.value = data
        loadedRevision = version
      }
      if (showMembers) {
        const matches = members.value.filter(m => m.email.toLowerCase().includes(search.toLowerCase()) || String(m.user_id) === search)
        pages.value = Math.max(1, Math.ceil(matches.length / pageSize))
        if (currentPage > pages.value) { page.value = pages.value; return }
        rows.value = matches.slice((currentPage - 1) * pageSize, currentPage * pageSize)
          .map(m => ({ id: m.user_id, email: m.email, used: m.used, disabled: false }))
      } else {
        const users = await list(currentPage, pageSize, { search, include_subscriptions: false }, { signal: controller.signal })
        if (controller.signal.aborted) return
        const existing = new Set(members.value.map(m => m.user_id))
        pages.value = users.pages
        rows.value = users.items.map(u => ({ id: u.id, email: u.email, used: 0, disabled: existing.has(u.id) }))
      }
    } catch {
      if (!controller.signal.aborted) failed.value = true
    } finally {
      if (!controller.signal.aborted) busy.value = false
    }
  }, search ? 200 : 0)
  onCleanup(() => { clearTimeout(timeout); controller.abort() })
}, { immediate: true })

async function apply() {
  if (saving.value || !selected.value.length) return
  confirming.value = false
  saving.value = true
  try {
    await benefitsAPI.assign(props.benefit.id, selected.value, !assigned.value)
    selected.value = []
    app.showSuccess(t('benefits.updated'))
    refresh()
    emit('changed')
  } catch {
    app.showError(t('benefits.saveFailed'))
  } finally {
    saving.value = false
  }
}
</script>
