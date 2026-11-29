import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import CampaignsView from '../CampaignsView.vue'
import type { Campaign, CampaignReward } from '@/api/campaigns'

const { campaignsAPI, showError } = vi.hoisted(() => ({
  campaignsAPI: {
    list: vi.fn(),
    saveDraft: vi.fn(),
    publish: vi.fn(),
    end: vi.fn(),
    rewards: vi.fn(),
  },
  showError: vi.fn(),
}))

vi.mock('@/api/campaigns', () => ({ campaignsAPI }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess: vi.fn() }) }))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ t: (key: string) => key }),
}))

const draft: Campaign = {
  id: 1,
  type: 'first_invite_recharge',
  name: 'Winter referral',
  status: 'draft',
  starts_at: '2026-12-10T16:05:00Z',
  ends_at: '2026-12-11T16:05:00Z',
}

const mountView = () => mount(CampaignsView, {
  global: {
    stubs: {
      AppLayout: { template: '<main><slot /></main>' },
      BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' },
      ConfirmDialog: true,
      Pagination: true,
      Icon: true,
    },
  },
})

function rewardPage(items: CampaignReward[] = []) {
  return { items, total: items.length, page: 1, page_size: 20, pages: items.length ? 1 : 0 }
}

describe('CampaignsView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    campaignsAPI.list.mockResolvedValue([draft])
    campaignsAPI.rewards.mockResolvedValue(rewardPage())
    campaignsAPI.saveDraft.mockResolvedValue(draft)
  })

  it('edits and saves draft times in Beijing time even at midnight', async () => {
    const wrapper = mountView()
    await flushPromises()
    const button = wrapper.findAll('button').find(item => item.text() === 'campaigns.edit')
    await button?.trigger('click')
    expect(wrapper.get<HTMLInputElement>('#campaign-start').element.value).toBe('2026-12-11T00:05')
    await wrapper.get('#campaign-end').setValue('2026-12-13T00:05')
    await wrapper.get('#campaign-draft-form').trigger('submit')
    await flushPromises()

    expect(campaignsAPI.saveDraft).toHaveBeenCalledWith({
      type: draft.type,
      name: draft.name,
      starts_at: '2026-12-10T16:05:00.000Z',
      ends_at: '2026-12-12T16:05:00.000Z',
    }, draft.id)
  })

  it('filters rewards by order and identifies both participants and their recovery status', async () => {
    const wrapper = mountView()
    await flushPromises()
    const reward: CampaignReward = {
      id: 11,
      campaign_id: 1,
      campaign_name: draft.name,
      user_id: 41,
      order_id: 124,
      role: 'inviter',
      amount_usd: 0.3,
      recovered_usd: 0.12,
      unrecovered_usd: 0.18,
      status: 'recovery_shortfall',
      credited_at: draft.starts_at,
    }
    campaignsAPI.rewards.mockResolvedValue(rewardPage([
      reward,
      { ...reward, id: 12, user_id: 42, role: 'invitee', recovered_usd: 0.3, unrecovered_usd: 0, status: 'recovered' },
    ]))

    await wrapper.get('#campaign-order-filter').setValue('124')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(campaignsAPI.rewards).toHaveBeenLastCalledWith(1, { page: 1, page_size: 20, order_id: 124 })
    expect(wrapper.findAll('tbody tr')).toHaveLength(2)
    expect(wrapper.text()).toContain('campaigns.role.inviter')
    expect(wrapper.text()).toContain('campaigns.role.invitee')
    expect(wrapper.text()).toContain('campaigns.rewardStatuses.recovery_shortfall')
  })
})
