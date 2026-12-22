<template>
  <BaseDialog :show="true" :title="t(benefit.id ? 'benefits.edit' : 'benefits.create')" @close="!saving && emit('close')">
    <form id="benefit-form" class="space-y-5" @submit.prevent="submit">
      <div class="grid gap-3 sm:grid-cols-[1fr_10rem]">
        <label><span class="input-label">{{ t('benefits.name') }}</span>
          <input v-model.trim="form.name" class="input" required maxlength="80" />
        </label>
        <label><span class="input-label">{{ t('benefits.amount') }}</span>
          <input v-model.number="form.daily_usd" type="number" class="input" required step="0.00000001" min="0.00000001" />
        </label>
      </div>
      <fieldset>
        <legend class="input-label">{{ t('benefits.groups') }}</legend>
        <div class="flex max-h-36 flex-wrap gap-2 overflow-y-auto">
          <label v-for="g in groups" :key="g.id" class="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-gray-200 px-2 py-1.5 dark:border-dark-600">
            <input v-model="form.group_ids" type="checkbox" :value="g.id" class="accent-emerald-600" />
            <GroupBadge :name="g.name" :platform="g.display_platform || g.platform" />
          </label>
          <span v-if="!groups.length" class="text-xs">{{ t('benefits.noGroups') }}</span>
        </div>
      </fieldset>
      <fieldset class="space-y-2">
        <legend class="input-label">{{ t('benefits.models') }}</legend>
        <div class="flex flex-wrap gap-4 text-sm">
          <label v-for="value in [false,true]" :key="String(value)" class="flex items-center gap-2">
            <input v-model="restricted" type="radio" name="model-range" :value="value" class="accent-emerald-600" />
            {{ t(value ? 'benefits.specific' : 'benefits.all') }}
          </label>
        </div>
        <template v-if="restricted">
          <div class="flex flex-wrap gap-1">
            <button v-for="m in form.models" :key="m" type="button" class="btn btn-primary btn-sm break-all"
              @click="form.models = form.models.filter(id => id !== m)">{{ m }} ×</button>
          </div>
          <div class="flex gap-2">
            <input v-model.trim="model" class="input" maxlength="256" :placeholder="t('benefits.hint')" @keydown.enter.prevent="addModel(model)" />
            <button type="button" class="btn btn-secondary shrink-0" @click="addModel(model)">{{ t('benefits.add') }}</button>
          </div>
          <p v-if="modelError" class="text-xs text-amber-600">{{ t('benefits.modelErr') }}</p>
          <div class="flex max-h-32 flex-wrap gap-1 overflow-y-auto">
            <button v-for="m in options" :key="m" type="button" class="btn btn-secondary btn-sm" @click="addModel(m)">{{ m }}</button>
          </div>
        </template>
      </fieldset>
      <label class="block"><span class="input-label">{{ t('benefits.expiry') }}</span>
        <input v-model="expiry" type="datetime-local" class="input" />
      </label>
      <p class="text-xs text-gray-500 dark:text-dark-300">{{ t('benefits.tip') }}</p>
    </form>
    <template #footer>
      <button class="btn btn-secondary" :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button type="submit" form="benefit-form" class="btn btn-primary"
        :disabled="saving || !form.name || !form.group_ids.length || (restricted && (!form.models.length || !!model))">{{ t('benefits.save') }}</button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getModelAllowlistCandidates } from '@/api/admin/groups'
import type { Benefit } from '@/api/benefits'
import type { AdminGroup } from '@/types'
import BaseDialog from '@/components/common/BaseDialog.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import { campaignTimeInput, parseCampaignTimeInput } from '@/utils/campaignTime'

const props = defineProps<{ benefit: Benefit, groups: AdminGroup[], saving: boolean }>()
const emit = defineEmits<{ close: [], save: [Benefit] }>()
const { t } = useI18n()
const form = reactive({ ...props.benefit, group_ids: [...props.benefit.group_ids], models: [...props.benefit.models] })
const expiry = ref(form.expires_at ? campaignTimeInput(form.expires_at) : '')
const restricted = ref(form.models.length > 0)
const model = ref('')
const modelError = ref(false)
const candidates = ref<string[]>([])
const options = computed(() => candidates.value.filter(m =>
  !m.includes('*') && !form.models.includes(m) && m.toLowerCase().includes(model.value.toLowerCase())
))
watch(() => restricted.value ? [...form.group_ids] : [], async (ids, _, onCleanup) => {
  let active = true
  onCleanup(() => { active = false })
  candidates.value = []
  modelError.value = false
  const results = await Promise.allSettled(ids.map(async id => {
    const list = props.groups.find(g => g.id === id)?.model_allowlist
    if (list?.enabled && list.models?.length && !list.models.some(m => m.includes('*'))) return [...list.models, ...(list.hidden_models ?? [])]
    return getModelAllowlistCandidates(id)
  }))
  if (!active) return
  modelError.value = results.some(r => r.status === 'rejected')
  candidates.value = [...new Set(results.flatMap(r => r.status === 'fulfilled' ? r.value : []))]
}, { immediate: true })

function addModel(id: string) {
  if (!id || id.includes('*') || id.length > 256) return
  if (!form.models.includes(id)) form.models.push(id)
  model.value = ''
}
function submit() {
  if (!form.name || !form.group_ids.length || (restricted.value && (!form.models.length || model.value))) return
  emit('save', { ...form, models: restricted.value ? form.models : [], expires_at: expiry.value ? parseCampaignTimeInput(expiry.value) : null })
}
</script>
