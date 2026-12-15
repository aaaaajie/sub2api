<template>
  <button class="btn btn-secondary" :disabled="busy" :title="t('admin.accounts.syncAllHint')" @click="check(true)">
    <Icon name="refresh" size="sm" :class="{ 'animate-spin': busy }" />
    <span aria-live="polite">{{ label }}</span>
  </button>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { ModelSyncStatus } from '@/api/admin/accounts'
import { useAppStore } from '@/stores/app'
import Icon from '@/components/icons/Icon.vue'

const emit = defineEmits<{ complete: [] }>()
const { t } = useI18n()
const app = useAppStore()
const progress = ref<ModelSyncStatus>()
const busy = ref(true)
const label = computed(() => {
  const s = progress.value
  return s?.running && s.total
    ? t('admin.accounts.syncAllProgress', { done: s.success + s.partial.length + s.failed.length, total: s.total })
    : t('admin.accounts.syncAllModels')
})
let timer: ReturnType<typeof setTimeout>
let disposed = false

async function check(start = false) {
  busy.value = true
  try {
    const result = await adminAPI.accounts.syncAllModels(start)
    if (disposed) return
    const notify = start || progress.value?.running
    progress.value = result
    if (result.running) {
      timer = setTimeout(() => check(), 2000)
      return
    }
    busy.value = false
    if (!notify) return
    if (result.list_failed) {
      app.showError(t('admin.accounts.syncAllError'))
      return
    }
    const { success, total, partial, failed } = result
    const message = t('admin.accounts.syncAllResult', { success, total, partial: partial.length, failed: failed.length })
    const details = [message]
    if (partial.length) details.push(t('admin.accounts.syncPartialIds') + ' ' + partial.join(', '))
    if (failed.length) details.push(t('admin.accounts.syncFailedIds') + ' ' + failed.join(', '))
    if (details.length > 1) app.showWarning(details.join(' · '))
    else app.showSuccess(message)
    emit('complete')
  } catch {
    busy.value = false
    if (!disposed) app.showError(t('admin.accounts.syncAllError'))
  }
}

onMounted(() => check())
onUnmounted(() => {
  disposed = true
  clearTimeout(timer)
})
</script>
