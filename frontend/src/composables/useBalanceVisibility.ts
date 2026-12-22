import { computed, ref, watch } from 'vue'
import { createSharedComposable } from '@vueuse/core'
import { useAuthStore } from '@/stores/auth'

// Keep the header, profile balance and debt notice in sync for the current user.
export const useBalanceVisibility = createSharedComposable(() => {
  const auth = useAuthStore()
  const balanceHidden = ref(false)
  const storageKey = computed(() => auth.user ? `sub2api:balance-hidden:${auth.user.id}` : '')

  watch(storageKey, key => {
    try {
      balanceHidden.value = !!key && localStorage.getItem(key) === 'true'
    } catch {
      balanceHidden.value = false
    }
  }, { immediate: true })

  function toggleBalanceVisibility() {
    balanceHidden.value = !balanceHidden.value
    if (!storageKey.value) return
    try {
      localStorage.setItem(storageKey.value, String(balanceHidden.value))
    } catch {
      // Keep the in-memory toggle usable when browser storage is unavailable.
    }
  }

  return { balanceHidden, toggleBalanceVisibility }
})
