import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import AffiliateView from '../AffiliateView.vue'

const { copyToClipboard, getAffiliateDetail, getUserCampaigns } = vi.hoisted(() => ({
  copyToClipboard: vi.fn(),
  getAffiliateDetail: vi.fn(),
  getUserCampaigns: vi.fn(),
}))

vi.mock('@/api/user', () => ({
  default: {
    getAffiliateDetail,
    transferAffiliateQuota: vi.fn(),
  },
}))

vi.mock('@/api/campaigns', () => ({
  campaignsAPI: { user: getUserCampaigns },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: vi.fn(),
    showSuccess: vi.fn(),
  }),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    refreshUser: vi.fn(),
  }),
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard }),
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

describe('AffiliateView', () => {
  const affiliateCode = 'affiliate-code-that-is-long-enough-to-overflow-a-mobile-viewport'

  beforeEach(() => {
    vi.clearAllMocks()
    copyToClipboard.mockResolvedValue(true)
    getUserCampaigns.mockResolvedValue({ campaign: null, rewards: [] })
    getAffiliateDetail.mockResolvedValue({
      user_id: 1,
      aff_code: affiliateCode,
      inviter_id: null,
      aff_count: 0,
      aff_quota: 0,
      aff_frozen_quota: 0,
      aff_history_quota: 0,
      effective_rebate_rate_percent: 10,
      invitees: [],
    })
  })

  it('stacks long values and copy controls on mobile while retaining desktop rows', async () => {
    const wrapper = mount(AffiliateView, {
      global: {
        stubs: {
          AppLayout: { template: '<main><slot /></main>' },
          Icon: true,
        },
      },
    })

    await flushPromises()

    const values = wrapper.findAll('code')
    expect(values).toHaveLength(2)
    for (const value of values) {
      expect(value.classes()).toEqual(expect.arrayContaining([
        'min-w-0',
        'break-all',
        'sm:flex-1',
        'sm:truncate',
      ]))
      expect(Array.from(value.element.parentElement?.classList ?? [])).toEqual(expect.arrayContaining([
        'flex-col',
        'items-stretch',
        'sm:flex-row',
        'sm:items-center',
      ]))
    }

    const copyButtons = wrapper.findAll('button').filter((button) =>
      ['affiliate.copyCode', 'affiliate.copyLink'].includes(button.text()),
    )
    expect(copyButtons).toHaveLength(2)
    for (const button of copyButtons) {
      expect(button.classes()).toEqual(expect.arrayContaining([
        'w-full',
        'sm:w-auto',
        'sm:shrink-0',
      ]))
    }

    await copyButtons[0].trigger('click')
    await copyButtons[1].trigger('click')
    await flushPromises()

    expect(copyToClipboard).toHaveBeenNthCalledWith(1, affiliateCode, 'affiliate.codeCopied')
    expect(copyToClipboard).toHaveBeenNthCalledWith(
      2,
      `${window.location.origin}/register?aff=${encodeURIComponent(affiliateCode)}`,
      'affiliate.linkCopied',
    )
  })

  it('shows both welcome credits and copies the existing invitation link from the active campaign', async () => {
    getUserCampaigns.mockResolvedValue({
      campaign: {
        id: 1,
        name: 'Referral campaign',
        type: 'first_invite_recharge',
        status: 'active',
        starts_at: '2026-11-29T12:49:00Z',
        ends_at: '2026-12-29T12:37:00Z',
      },
      rewards: [],
    })
    const wrapper = mount(AffiliateView, {
      global: { stubs: { AppLayout: { template: '<main><slot /></main>' }, Icon: true } },
    })
    await flushPromises()

    const campaign = wrapper.get('section[aria-labelledby]')
    expect(campaign.findAll('dd').map(credit => credit.get('strong').text())).toEqual(['$0.30', '$0.30'])
    expect(campaign.findAll('ol li')).toHaveLength(3)
    await campaign.get('button').trigger('click')
    expect(copyToClipboard).toHaveBeenCalledWith(
      `${window.location.origin}/register?aff=${encodeURIComponent(affiliateCode)}`,
      'affiliate.linkCopied',
    )
  })

  it('shows current campaign activity in the hero and keeps same-name historical rewards separate', async () => {
    const campaign = {
      id: 1,
      name: 'Referral campaign',
      type: 'first_invite_recharge',
      status: 'active',
      starts_at: '2026-11-29T12:49:00Z',
      ends_at: '2026-12-29T12:37:00Z',
    }
    getUserCampaigns.mockResolvedValue({
      campaign,
      eligible_campaign: campaign,
      eligible_until: '2026-12-15T16:30:00Z',
      rewards: [
        {
          id: 1,
          campaign_id: campaign.id,
          campaign_name: campaign.name,
          role: 'inviter',
          amount_usd: 0.3,
          recovered_usd: 0,
          status: 'issued',
          credited_at: '2026-12-02T00:00:00Z',
        },
        {
          id: 2,
          campaign_id: 2,
          campaign_name: campaign.name,
          role: 'invitee',
          amount_usd: 0.3,
          recovered_usd: 0.3,
          status: 'recovered',
          credited_at: '2026-11-02T00:00:00Z',
        },
      ],
    })
    const wrapper = mount(AffiliateView, {
      global: { stubs: { AppLayout: { template: '<main><slot /></main>' }, Icon: true } },
    })
    await flushPromises()

    const hero = wrapper.get('.campaign-hero')
    expect(hero.text()).toContain('campaigns.personalDeadline')
    expect(hero.text()).toContain('campaigns.card.recentRewards')
    expect(hero.text()).toContain('campaigns.role.inviter')
    expect(hero.text()).not.toContain('campaigns.role.invitee')
    expect(hero.text()).not.toContain('campaigns.pastRewards')

    const history = wrapper.findAll('section').find((section) => section.text().includes('campaigns.pastRewards'))
    expect(history?.text()).toContain('campaigns.role.invitee')
    expect(history?.text()).not.toContain('campaigns.role.inviter')
    expect(history?.text()).not.toContain('campaigns.personalDeadline')
  })

  it('shows a personal deadline and previous reward after enrollment closes', async () => {
    getUserCampaigns.mockResolvedValue({
      campaign: null,
      eligible_campaign: { id: 1, name: 'Referral campaign', type: 'first_invite_recharge' },
      eligible_until: '2026-12-15T16:30:00Z',
      rewards: [{
        id: 1,
        campaign_id: 1,
        campaign_name: 'Earlier campaign',
        role: 'inviter',
        amount_usd: 0.3,
        recovered_usd: 0.2,
        status: 'recovery_shortfall',
        credited_at: '2026-12-01T00:00:00Z',
      }],
    })
    const wrapper = mount(AffiliateView, {
      global: { stubs: { AppLayout: { template: '<main><slot /></main>' }, Icon: true } },
    })
    await flushPromises()

    expect(wrapper.text()).toContain('Referral campaign')
    expect(wrapper.text()).toContain('campaigns.personalDeadline')
    expect(wrapper.text()).toContain('campaigns.rules.first_invite_recharge.personalSummary')
    expect(wrapper.text()).toContain('Earlier campaign')
    expect(wrapper.text()).toContain('campaigns.rewardStatuses.recovery_shortfall')
    expect(wrapper.text()).toContain('affiliate.copyLink')
  })
})
