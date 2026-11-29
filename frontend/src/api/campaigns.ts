import { apiClient } from './client'
import type { PaginatedResponse } from '@/types'

export type CampaignType = 'first_invite_recharge'
export type CampaignStatus = 'draft' | 'scheduled' | 'active' | 'settling' | 'ended'
export type CampaignRewardStatus = 'issued' | 'recovery_pending' | 'recovered' | 'recovery_shortfall'

export interface CampaignDraft {
  type: CampaignType
  name: string
  starts_at: string
  ends_at: string
}

export interface Campaign extends CampaignDraft {
  id: number
  status: CampaignStatus
  stopped_at?: string | null
  published_at?: string | null
}

export interface CampaignReward {
  id: number
  campaign_id: number
  campaign_name: string
  order_id?: number
  user_id: number
  invitee_id?: number
  role: 'inviter' | 'invitee'
  amount_usd: number
  recovered_usd: number
  unrecovered_usd: number
  status: CampaignRewardStatus
  credited_at: string
  recovered_at?: string | null
}

export interface UserCampaigns {
  campaign: Campaign | null
  eligible_campaign?: Campaign | null
  eligible_until?: string | null
  rewards: CampaignReward[]
}

const adminPath = '/admin/campaigns'

export const campaignsAPI = {
  async list(): Promise<Campaign[]> {
    return (await apiClient.get<Campaign[]>(adminPath)).data
  },
  async saveDraft(draft: CampaignDraft, id?: number): Promise<Campaign> {
    return id === undefined
      ? (await apiClient.post<Campaign>(adminPath, draft)).data
      : (await apiClient.put<Campaign>(`${adminPath}/${id}`, draft)).data
  },
  async publish(id: number): Promise<Campaign> {
    return (await apiClient.post<Campaign>(`${adminPath}/${id}/publish`)).data
  },
  async end(id: number): Promise<Campaign> {
    return (await apiClient.post<Campaign>(`${adminPath}/${id}/end`)).data
  },
  async rewards(id: number, params: { page: number; page_size: number; order_id?: number }): Promise<PaginatedResponse<CampaignReward>> {
    return (await apiClient.get<PaginatedResponse<CampaignReward>>(`${adminPath}/${id}/rewards`, { params })).data
  },
  async user(): Promise<UserCampaigns> {
    return (await apiClient.get<UserCampaigns>('/user/campaigns')).data
  },
}
