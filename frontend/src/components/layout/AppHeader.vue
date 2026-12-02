<template>
  <header class="sticky top-0 z-30 bg-white transition-colors duration-200 dark:bg-dark-950">
    <div class="flex h-16 items-center justify-between gap-2 px-2 pt-2 sm:px-4 md:px-6">
      <!-- Left: Mobile Menu Toggle + Page Title -->
      <div class="flex shrink-0 items-center gap-2 sm:gap-4">
        <button
          v-if="props.showSidebarToggle"
          @click="toggleMobileSidebar"
          class="btn-ghost btn-icon lg:hidden"
          :aria-label="t('common.toggleMenu')"
        >
          <Icon name="menu" size="md" />
        </button>

        <router-link
          v-if="route.path === '/data-dashboard'"
          to="/data-dashboard"
          class="flex items-center gap-2.5 rounded-xl focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/70"
        >
          <img :src="siteLogo || '/logo.svg'" alt="" class="h-8 w-8 shrink-0 rounded-lg object-contain sm:h-9 sm:w-9" />
          <span class="text-sm font-semibold tracking-wide text-gray-800 dark:text-gray-200">{{ siteName }}</span>
        </router-link>
        <div
          v-else-if="pageTitle || pageDescription"
          :class="props.showSidebarToggle ? 'hidden lg:block' : 'block'"
        >
          <h1 class="text-lg font-semibold text-gray-900 dark:text-white">
            {{ pageTitle }}
          </h1>
          <p v-if="pageDescription" class="text-xs text-gray-500 dark:text-dark-400">
            {{ pageDescription }}
          </p>
        </div>
      </div>

      <!-- Right: Announcements + Docs + Model Plaza + Language + Balance + User Dropdown -->
      <div class="flex min-w-0 items-center gap-1 sm:gap-3">
        <!-- Announcement Bell -->
        <AnnouncementBell v-if="user" />

        <!-- Docs Link -->
        <a
          v-if="docUrl"
          data-tour="header-docs"
          :href="docUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-100 hover:text-gray-900 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white sm:flex"
        >
          <Icon name="book" size="sm" />
          <span class="hidden sm:inline">{{ t('nav.docs') }}</span>
        </a>

        <!-- Model Plaza Entry (icon only below sm) -->
        <router-link
          v-if="user && modelPlazaEnabled"
          :to="{ path: '/model-plaza', query: { embedded: '1' } }"
          :title="t('nav.modelPlaza')"
          :aria-label="t('nav.modelPlaza')"
          class="flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-100 hover:text-gray-900 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
        >
          <Icon name="grid" size="sm" />
          <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
        </router-link>

        <!-- Theme Toggle -->
        <button
          @click="toggleTheme"
          :title="isDark ? t('nav.lightMode') : t('nav.darkMode')"
          :aria-label="isDark ? t('nav.lightMode') : t('nav.darkMode')"
          class="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-xl text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-emerald-500/40 dark:text-dark-300 dark:hover:bg-dark-800 dark:hover:text-white"
        >
          <Icon v-if="isDark" name="sun" size="sm" class="text-amber-400" />
          <Icon v-else name="moon" size="sm" />
        </button>

        <!-- Balance Display -->
        <div
          v-if="user"
          class="group relative hidden items-center gap-2 rounded-xl bg-[#eef6f2] px-3 py-1.5 ring-1 ring-[#d4e7dd] dark:bg-[#10211d]/80 dark:ring-[#285043]/70 sm:flex"
        >
          <button
            type="button"
            class="relative flex h-4 w-4 shrink-0 items-center justify-center rounded-sm text-[#3c806d] transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-emerald-500/50 dark:text-[#8fcbb0]"
            :aria-label="balanceHidden ? t('common.showBalance') : t('common.hideBalance')"
            :title="balanceHidden ? t('common.showBalance') : t('common.hideBalance')"
            @click.stop="toggleBalanceVisibility"
          >
            <svg
              class="absolute inset-0 h-4 w-4 transition-opacity group-hover:opacity-0 group-focus-within:opacity-0"
              fill="none"
              viewBox="0 0 24 24"
              stroke="currentColor"
              stroke-width="1.5"
              aria-hidden="true"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M2.25 18.75a60.07 60.07 0 0115.797 2.101c.727.198 1.453-.342 1.453-1.096V18.75M3.75 4.5v.75A.75.75 0 013 6h-.75m0 0v-.375c0-.621.504-1.125 1.125-1.125H20.25M2.25 6v9m18-10.5v.75c0 .414.336.75.75.75h.75m-1.5-1.5h.375c.621 0 1.125.504 1.125 1.125v9.75c0 .621-.504 1.125-1.125 1.125h-.375m1.5-1.5H21a.75.75 0 00-.75.75v.75m0 0H3.75m0 0h-.375a1.125 1.125 0 01-1.125-1.125V15m1.5 1.5v-.75A.75.75 0 003 15h-.75M15 10.5a3 3 0 11-6 0 3 3 0 016 0zm3 0h.008v.008H18V10.5zm-12 0h.008v.008H6V10.5z"
              />
            </svg>
            <Icon
              :name="balanceHidden ? 'eyeOff' : 'eye'"
              size="sm"
              class="absolute opacity-0 transition-opacity group-hover:opacity-100 group-focus-within:opacity-100"
              aria-hidden="true"
            />
          </button>
          <span class="text-sm font-semibold text-[#34715c] dark:text-[#a0d4bd]">
            {{ formatBalanceMoney(availableBalance) }}
          </span>
          <span
            v-if="frozenBalance > 0"
            class="rounded-full bg-amber-100 px-1.5 py-0.5 text-xs font-medium text-amber-700 dark:bg-amber-900/40 dark:text-amber-200"
          >
            {{ balanceFrozenLabel }}
          </span>
          <div
            v-if="frozenBalance > 0"
            class="pointer-events-none absolute right-0 top-full mt-2 hidden w-56 rounded-lg border border-gray-200 bg-white p-3 text-xs shadow-lg group-hover:block dark:border-dark-700 dark:bg-dark-800"
          >
            <div class="flex items-center justify-between">
              <span class="text-gray-500 dark:text-dark-400">{{ balanceAvailableText }}</span>
              <span class="font-medium text-[#34715c] dark:text-[#a0d4bd]">{{ formatBalanceMoney(availableBalance) }}</span>
            </div>
            <div class="mt-2 flex items-center justify-between">
              <span class="text-gray-500 dark:text-dark-400">{{ balanceFrozenText }}</span>
              <span class="font-medium text-amber-700 dark:text-amber-200">{{ formatBalanceMoney(frozenBalance) }}</span>
            </div>
            <div class="mt-2 border-t border-gray-100 pt-2 dark:border-dark-700">
              <div class="flex items-center justify-between">
                <span class="text-gray-500 dark:text-dark-400">{{ balanceTotalText }}</span>
                <span class="font-semibold text-gray-900 dark:text-white">{{ formatBalanceMoney(totalBalance) }}</span>
              </div>
            </div>
          </div>
        </div>

        <!-- User Dropdown -->
        <div v-if="user" class="relative" ref="dropdownRef">
          <span v-if="showAffiliateMenuItem && showAffiliateGuide" :id="affiliateGuideHintId" class="sr-only">
            {{ t('nav.affiliateGuideHint') }}
          </span>
          <button
            @click="toggleDropdown"
            class="relative flex items-center justify-center rounded-xl p-1.5 transition-colors hover:bg-gray-100 dark:hover:bg-dark-800"
            :aria-label="t('common.userMenu')"
            :aria-describedby="showAvatarGuide ? affiliateGuideHintId : undefined"
            :aria-expanded="dropdownOpen"
          >
            <div class="flex h-8 w-8 items-center justify-center overflow-hidden rounded-xl bg-gray-900 text-sm font-medium text-white shadow-sm dark:bg-gray-100 dark:text-gray-900">
              <img
                v-if="avatarUrl"
                :src="avatarUrl"
                :alt="displayName"
                class="h-full w-full object-cover"
              >
              <span v-else>{{ userInitials }}</span>
            </div>
            <span
              v-if="showAvatarGuide"
              class="pointer-events-none absolute right-1 top-1 h-2.5 w-2.5 rounded-full bg-red-500 ring-2 ring-white dark:ring-dark-950"
              aria-hidden="true"
            />
          </button>

          <!-- Dropdown Menu -->
          <transition name="dropdown">
            <div v-if="dropdownOpen" class="dropdown avatar-menu right-0 mt-2 w-56">
              <!-- User Info -->
              <div class="border-b border-gray-100 px-4 py-3 dark:border-dark-700">
                <div class="text-sm font-medium text-gray-900 dark:text-white">
                  {{ displayName }}
                </div>
                <div class="text-xs text-gray-500 dark:text-dark-400">{{ user.email }}</div>
              </div>

              <!-- Balance (mobile only) -->
              <div class="border-b border-gray-100 px-4 py-2 dark:border-dark-700 sm:hidden">
                <div class="text-xs text-gray-500 dark:text-dark-400">
                  {{ t('common.balance') }}
                </div>
                <div class="flex items-center justify-between gap-3 text-sm font-semibold text-[#34715c] dark:text-[#a0d4bd]">
                  <span>{{ formatBalanceMoney(availableBalance) }}</span>
                  <button
                    type="button"
                    class="rounded-md p-1 text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-emerald-500/40 dark:text-gray-400 dark:hover:bg-dark-700 dark:hover:text-white"
                    :aria-label="balanceHidden ? t('common.showBalance') : t('common.hideBalance')"
                    :title="balanceHidden ? t('common.showBalance') : t('common.hideBalance')"
                    @click.stop="toggleBalanceVisibility"
                  >
                    <Icon :name="balanceHidden ? 'eyeOff' : 'eye'" size="sm" />
                  </button>
                </div>
                <div v-if="frozenBalance > 0" class="mt-1 text-xs text-amber-600 dark:text-amber-300">
                  {{ balanceFrozenText }} {{ formatBalanceMoney(frozenBalance) }}
                </div>
              </div>

              <div class="py-1">
                <router-link to="/profile" @click="closeDropdown" class="dropdown-item">
                  <Icon name="user" size="sm" />
                  {{ t('nav.profile') }}
                </router-link>

                <router-link to="/dashboard" @click="closeDropdown" class="dropdown-item">
                  <Icon name="chart" size="sm" />
                  {{ t('nav.dashboard') }}
                </router-link>

                <router-link
                  v-if="!authStore.isSimpleMode"
                  to="/usage"
                  @click="closeDropdown"
                  class="dropdown-item"
                >
                  <Icon name="clipboard" size="sm" />
                  {{ t('nav.usage') }}
                </router-link>

                <router-link
                  v-if="!authStore.isSimpleMode && paymentFeatureEnabled"
                  to="/orders"
                  @click="closeDropdown"
                  class="dropdown-item"
                >
                  <Icon name="document" size="sm" />
                  {{ t('nav.myOrders') }}
                </router-link>

                <router-link
                  v-if="!authStore.isSimpleMode"
                  to="/redeem"
                  @click="closeDropdown"
                  class="dropdown-item"
                >
                  <Icon name="gift" size="sm" />
                  {{ t('nav.redeem') }}
                </router-link>

                <router-link
                  v-if="showAffiliateMenuItem"
                  to="/affiliate"
                  :aria-describedby="showAffiliateGuide ? affiliateGuideHintId : undefined"
                  @click="openAffiliate"
                  class="dropdown-item"
                >
                  <Icon name="users" size="sm" />
                  {{ t('nav.affiliate') }}
                  <span v-if="showAffiliateGuide" class="ml-auto h-2 w-2 shrink-0 rounded-full bg-red-500" aria-hidden="true" />
                </router-link>

                <a
                  v-if="authStore.isAdmin"
                  href="https://github.com/Wei-Shaw/sub2api"
                  target="_blank"
                  rel="noopener noreferrer"
                  @click="closeDropdown"
                  class="dropdown-item"
                >
                  <svg class="h-4 w-4" fill="currentColor" viewBox="0 0 24 24">
                    <path
                      fill-rule="evenodd"
                      clip-rule="evenodd"
                      d="M12 2C6.477 2 2 6.477 2 12c0 4.42 2.865 8.17 6.839 9.49.5.092.682-.217.682-.482 0-.237-.008-.866-.013-1.7-2.782.604-3.369-1.34-3.369-1.34-.454-1.156-1.11-1.464-1.11-1.464-.908-.62.069-.608.069-.608 1.003.07 1.531 1.03 1.531 1.03.892 1.529 2.341 1.087 2.91.831.092-.646.35-1.086.636-1.336-2.22-.253-4.555-1.11-4.555-4.943 0-1.091.39-1.984 1.029-2.683-.103-.253-.446-1.27.098-2.647 0 0 .84-.269 2.75 1.025A9.578 9.578 0 0112 6.836c.85.004 1.705.114 2.504.336 1.909-1.294 2.747-1.025 2.747-1.025.546 1.377.203 2.394.1 2.647.64.699 1.028 1.592 1.028 2.683 0 3.842-2.339 4.687-4.566 4.935.359.309.678.919.678 1.852 0 1.336-.012 2.415-.012 2.743 0 .267.18.578.688.48C19.138 20.167 22 16.418 22 12c0-5.523-4.477-10-10-10z"
                    />
                  </svg>
                  {{ t('nav.github') }}
                </a>

              </div>

              <!-- Contact Support (only show if configured) -->
              <div
                v-if="contactInfo"
                class="border-t border-gray-100 px-4 py-2.5 dark:border-dark-700"
              >
                <div class="flex items-center gap-2 text-xs text-gray-500 dark:text-gray-400">
                  <svg
                    class="h-3.5 w-3.5 flex-shrink-0"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                    stroke-width="1.5"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      d="M20.25 8.511c.884.284 1.5 1.128 1.5 2.097v4.286c0 1.136-.847 2.1-1.98 2.193-.34.027-.68.052-1.02.072v3.091l-3-3c-1.354 0-2.694-.055-4.02-.163a2.115 2.115 0 01-.825-.242m9.345-8.334a2.126 2.126 0 00-.476-.095 48.64 48.64 0 00-8.048 0c-1.131.094-1.976 1.057-1.976 2.192v4.286c0 .837.46 1.58 1.155 1.951m9.345-8.334V6.637c0-1.621-1.152-3.026-2.76-3.235A48.455 48.455 0 0011.25 3c-2.115 0-4.198.137-6.24.402-1.608.209-2.76 1.614-2.76 3.235v6.226c0 1.621 1.152 3.026 2.76 3.235.577.075 1.157.14 1.74.194V21l4.155-4.155"
                    />
                  </svg>
                  <span>{{ t('common.contactSupport') }}:</span>
                  <span class="font-medium text-gray-700 dark:text-gray-300">{{
                    contactInfo
                  }}</span>
                </div>
              </div>

              <div v-if="showOnboardingButton" class="border-t border-gray-100 py-1 dark:border-dark-700">
                <button @click="handleReplayGuide" class="dropdown-item w-full">
                  <svg class="h-4 w-4" fill="currentColor" viewBox="0 0 24 24">
                    <path
                      d="M12 2a10 10 0 100 20 10 10 0 000-20zm0 14a1 1 0 110 2 1 1 0 010-2zm1.07-7.75c0-.6-.49-1.25-1.32-1.25-.7 0-1.22.4-1.43 1.02a1 1 0 11-1.9-.62A3.41 3.41 0 0111.8 5c2.02 0 3.25 1.4 3.25 2.9 0 2-1.83 2.55-2.43 3.12-.43.4-.47.75-.47 1.23a1 1 0 01-2 0c0-1 .16-1.82 1.1-2.7.69-.64 1.82-1.05 1.82-2.06z"
                    />
                  </svg>
                  {{ $t('onboarding.restartTour') }}
                </button>
              </div>

              <div class="border-t border-gray-100 py-1 dark:border-dark-700">
                <button
                  @click="handleLogout"
                  class="dropdown-item avatar-menu-logout w-full"
                >
                  <svg
                    class="h-4 w-4"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                    stroke-width="1.5"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      d="M15.75 9V5.25A2.25 2.25 0 0013.5 3h-6a2.25 2.25 0 00-2.25 2.25v13.5A2.25 2.25 0 007.5 21h6a2.25 2.25 0 002.25-2.25V15M12 9l-3 3m0 0l3 3m-3-3h12.75"
                    />
                  </svg>
                  {{ t('nav.logout') }}
                </button>
              </div>
            </div>
          </transition>
        </div>
      </div>
    </div>
  </header>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, useId, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore, useOnboardingStore } from '@/stores'
import { useAdminSettingsStore } from '@/stores/adminSettings'
import AnnouncementBell from '@/components/common/AnnouncementBell.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { resolveRouteMetaKeys } from '@/router/title'
import { resolveSiteBillingMode } from '@/utils/siteBillingMode'
import { toggleThemeWithReveal } from '@/utils/theme-transition'

const router = useRouter()
const route = useRoute()
const { t } = useI18n()
const props = withDefaults(defineProps<{ showSidebarToggle?: boolean }>(), {
  showSidebarToggle: true,
})
const appStore = useAppStore()
const authStore = useAuthStore()
const adminSettingsStore = useAdminSettingsStore()
const onboardingStore = useOnboardingStore()

const siteName = computed(() => appStore.siteName || 'SecAPI')
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const user = computed(() => authStore.user)
const dropdownOpen = ref(false)
const dropdownRef = ref<HTMLElement | null>(null)
const isDark = ref(document.documentElement.classList.contains('dark'))
const balanceHidden = ref(false)
const contactInfo = computed(() => appStore.contactInfo)
const docUrl = computed(() => sanitizeUrl(appStore.docUrl))
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))
const paymentFeatureEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.payment))
const showAffiliateMenuItem = computed(() => !authStore.isSimpleMode && isFeatureFlagEnabled(FeatureFlags.affiliate))
const showAvatarGuide = computed(() => showAffiliateMenuItem.value && authStore.affiliateGuideStep === 0)
const showAffiliateGuide = computed(() => {
  const step = authStore.affiliateGuideStep
  return step !== undefined && step < 2
})
const affiliateGuideHintId = useId()
const avatarUrl = computed(() => user.value?.avatar_url?.trim() || '')
const availableBalance = computed(() => Number(user.value?.balance || 0))
const frozenBalance = computed(() => Number(user.value?.frozen_balance || 0))
const totalBalance = computed(() => availableBalance.value + frozenBalance.value)
const balanceVisibilityStorageKey = computed(() => user.value ? `sub2api:balance-hidden:${user.value.id}` : '')
const balanceAvailableText = computed(() => t('common.availableBalance') === 'common.availableBalance' ? '可用余额' : t('common.availableBalance'))
const balanceFrozenText = computed(() => t('common.frozenBalance') === 'common.frozenBalance' ? '冻结金额' : t('common.frozenBalance'))
const balanceTotalText = computed(() => t('common.totalBalance') === 'common.totalBalance' ? '总余额' : t('common.totalBalance'))
const balanceFrozenLabel = computed(() => `${balanceFrozenText.value} ${formatBalanceMoney(frozenBalance.value)}`)

watch(
  balanceVisibilityStorageKey,
  (key) => {
    if (!key) {
      balanceHidden.value = false
      return
    }
    try {
      balanceHidden.value = localStorage.getItem(key) === 'true'
    } catch {
      balanceHidden.value = false
    }
  },
  { immediate: true }
)

// 只在标准模式的管理员下显示新手引导按钮
const showOnboardingButton = computed(() => {
  return !authStore.isSimpleMode && !!user.value
})

const userInitials = computed(() => {
  if (!user.value) return ''
  // Prefer username, fallback to email
  if (user.value.username) {
    return user.value.username.substring(0, 2).toUpperCase()
  }
  if (user.value.email) {
    // Get the part before @ and take first 2 chars
    const localPart = user.value.email.split('@')[0]
    return localPart.substring(0, 2).toUpperCase()
  }
  return ''
})

const displayName = computed(() => {
  if (!user.value) return ''
  return user.value.username || user.value.email?.split('@')[0] || ''
})

// /purchase 的标题/描述随站点计费模式切换，与 document.title 共用同一解析。
const routeMetaKeys = computed(() => resolveRouteMetaKeys(route, {
  billingMode: resolveSiteBillingMode(appStore.cachedPublicSettings),
}))

const pageTitle = computed(() => {
  if (route.name === 'DataDashboard') return ''

  // For custom pages, use the menu item's label instead of generic "自定义页面"
  if (route.name === 'CustomPage') {
    const id = route.params.id as string
    const publicItems = appStore.cachedPublicSettings?.custom_menu_items ?? []
    const menuItem = publicItems.find((item) => item.id === id)
      ?? (authStore.isAdmin ? adminSettingsStore.customMenuItems.find((item) => item.id === id) : undefined)
    if (menuItem?.label) return menuItem.label
  }
  const titleKey = routeMetaKeys.value.titleKey
  if (titleKey) {
    return t(titleKey)
  }
  return (route.meta.title as string) || ''
})

const pageDescription = computed(() => {
  const descKey = routeMetaKeys.value.descriptionKey
  if (descKey) {
    return t(descKey)
  }
  return (route.meta.description as string) || ''
})

function toggleMobileSidebar() {
  appStore.toggleMobileSidebar()
}

function toggleTheme(event: MouseEvent) {
  toggleThemeWithReveal(event, isDark.value, (nextDark) => {
    isDark.value = nextDark
  })
}

function toggleDropdown() {
  dropdownOpen.value = !dropdownOpen.value
  if (dropdownOpen.value && showAvatarGuide.value) {
    void authStore.advanceAffiliateGuide(1)
  }
}

function closeDropdown() {
  dropdownOpen.value = false
}

function openAffiliate() {
  void authStore.advanceAffiliateGuide(2)
  closeDropdown()
}

async function handleLogout() {
  closeDropdown()
  try {
    await authStore.logout()
  } catch (error) {
    // Ignore logout errors - still redirect to login
    console.error('Logout error:', error)
  }
  await router.push('/login')
}

function handleReplayGuide() {
  closeDropdown()
  onboardingStore.replay()
}

function formatHeaderMoney(value: number) {
  if (!Number.isFinite(value)) return '$0.00'
  return `$${value.toFixed(2)}`
}

function formatBalanceMoney(value: number) {
  return balanceHidden.value ? '$••••' : formatHeaderMoney(value)
}

function toggleBalanceVisibility() {
  balanceHidden.value = !balanceHidden.value
  const key = balanceVisibilityStorageKey.value
  if (!key) return
  try {
    localStorage.setItem(key, String(balanceHidden.value))
  } catch {
    // Keep the current page toggle usable if browser storage is unavailable.
  }
}

function handleClickOutside(event: MouseEvent) {
  if (dropdownRef.value && !dropdownRef.value.contains(event.target as Node)) {
    closeDropdown()
  }
}

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
})

onBeforeUnmount(() => {
  document.removeEventListener('click', handleClickOutside)
})
</script>

<style scoped>
.avatar-menu {
  padding: 6px;
  border-radius: 18px;
  @apply border-gray-200/80 bg-white dark:border-white/10 dark:bg-dark-950;
  box-shadow: 0 12px 36px rgb(0 0 0 / 10%), 0 2px 8px rgb(0 0 0 / 4%);
}
.avatar-menu > .border-b,
.avatar-menu > .border-t {
  @apply border-gray-100 dark:border-white/[0.06];
}
.avatar-menu .dropdown-item {
  border-radius: 10px;
  padding: 9px 12px;
  font-size: 12px;
  @apply hover:bg-gray-100/80 dark:hover:bg-white/[0.06];
}
.avatar-menu .dropdown-item:focus-visible {
  outline: 2px solid currentColor;
  outline-offset: -2px;
}
.avatar-menu .avatar-menu-logout {
  @apply text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-400/[0.08];
}

.dropdown-enter-active,
.dropdown-leave-active {
  transition: all 0.2s ease;
}

.dropdown-enter-from,
.dropdown-leave-to {
  opacity: 0;
  transform: scale(0.95) translateY(-4px);
}
</style>
