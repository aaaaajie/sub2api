import { apiClient } from './client'

export interface Benefit {
  id: number
  name: string
  daily_usd: number
  group_ids: number[]
  models: string[]
  expires_at: string | null
  enabled: boolean
  members?: number
}
export interface BenefitMember {
  user_id: number
  email: string
  used: number
}
export interface BenefitOverview {
  balance: number
  remaining: number
  available: number
  reset_at: string
  paused_reason?: 'debt'
  grants: (Benefit & { used: number, remaining: number })[]
}

export const benefitsAPI = {
  async mine() {
    return (await apiClient.get<BenefitOverview>('/user/benefits')).data
  },
  async list() {
    return (await apiClient.get<Benefit[]>('/admin/benefits')).data
  },
  async save(b: Benefit) {
    const url = '/admin/benefits'
    if (b.id) await apiClient.put(url + '/' + b.id, b)
    else await apiClient.post(url, b)
  },
  async members(id: number) {
    return (await apiClient.get<BenefitMember[]>('/admin/benefits/' + id + '/members')).data
  },
  async assign(id: number, user_ids: number[], active: boolean) {
    await apiClient.put('/admin/benefits/' + id + '/members', { user_ids, active })
  },
}

export const creditAmount = (n: number) => '$' + n.toLocaleString('en-US', {
  minimumFractionDigits: 2, maximumFractionDigits: 8,
})
