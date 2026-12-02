import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Campaign, UserCampaigns } from '@/api/campaigns'
import DashboardCampaignBanner from '../DashboardCampaignBanner.vue'

const { fetchCampaign, appStore, authStore } = vi.hoisted(() => ({
  fetchCampaign: vi.fn<() => Promise<UserCampaigns>>(),
  appStore: { cachedPublicSettings: { affiliate_enabled: true } },
  authStore: { user: { id: 1 } as { id: number } | null, isSimpleMode: false },
}))

vi.mock('@/api/campaigns', () => ({ campaignsAPI: { user: fetchCampaign } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => appStore }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => authStore }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

enableAutoUnmount(afterEach)

const activeCampaign: Campaign = {
  id: 1,
  type: 'first_invite_recharge',
  name: 'SecAPI 好友首充礼',
  status: 'active',
  starts_at: '2026-12-01T00:00:00Z',
  ends_at: '2026-12-03T00:00:00Z',
}

async function mountBanner() {
  const wrapper = mount(DashboardCampaignBanner, {
    global: { stubs: { RouterLink: RouterLinkStub, Icon: true } },
  })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] })
  vi.setSystemTime(new Date('2026-12-02T00:00:00Z'))
  appStore.cachedPublicSettings.affiliate_enabled = true
  authStore.user = { id: 1 }
  authStore.isSimpleMode = false
  fetchCampaign.mockReset()
  fetchCampaign.mockResolvedValue({ campaign: activeCampaign, rewards: [] })
})

afterEach(() => vi.useRealTimers())

describe('DashboardCampaignBanner', () => {
  it('links to the running invitation campaign', async () => {
    const wrapper = await mountBanner()

    expect(fetchCampaign).toHaveBeenCalledOnce()
    expect(wrapper.getComponent(RouterLinkStub).props('to')).toBe('/affiliate#referral-campaign')
    expect(wrapper.text()).toContain(activeCampaign.name)
  })

  it('removes the link when the campaign reaches an earlier stop time', async () => {
    fetchCampaign.mockResolvedValue({
      campaign: { ...activeCampaign, stopped_at: '2026-12-02T00:00:30Z' },
      rewards: [],
    })
    const wrapper = await mountBanner()

    expect(wrapper.findComponent(RouterLinkStub).exists()).toBe(true)
    await vi.advanceTimersByTimeAsync(30_000)
    expect(wrapper.findComponent(RouterLinkStub).exists()).toBe(false)
  })

  it.each<Campaign | null>([null, { ...activeCampaign, status: 'settling' }])(
    'omits the link when there is no running campaign (%j)',
    async (campaign) => {
      fetchCampaign.mockResolvedValue({ campaign, rewards: [] })

      expect((await mountBanner()).findComponent(RouterLinkStub).exists()).toBe(false)
    },
  )

  it('omits the link when campaign information is unavailable', async () => {
    fetchCampaign.mockRejectedValue(new Error('request failed'))

    expect((await mountBanner()).findComponent(RouterLinkStub).exists()).toBe(false)
  })

  it.each([
    { affiliateEnabled: false, signedIn: true, simpleMode: false },
    { affiliateEnabled: true, signedIn: false, simpleMode: false },
    { affiliateEnabled: true, signedIn: true, simpleMode: true },
  ])('skips the request when the invitation page is unavailable (%j)', async ({ affiliateEnabled, signedIn, simpleMode }) => {
    appStore.cachedPublicSettings.affiliate_enabled = affiliateEnabled
    authStore.user = signedIn ? { id: 1 } : null
    authStore.isSimpleMode = simpleMode

    expect((await mountBanner()).findComponent(RouterLinkStub).exists()).toBe(false)
    expect(fetchCampaign).not.toHaveBeenCalled()
  })
})
