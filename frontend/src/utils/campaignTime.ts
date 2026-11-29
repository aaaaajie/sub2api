import { formatDateTime } from '@/utils/format'

const campaignTimeZone = 'Asia/Shanghai'
const campaignInputFormatter = new Intl.DateTimeFormat('en-GB', {
  timeZone: campaignTimeZone,
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
})

export function formatCampaignTime(value: string): string {
  return formatDateTime(value, {
    timeZone: campaignTimeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  })
}

export function campaignTimeInput(value: Date | string): string {
  const date = new Date(value)
  const parts = Object.fromEntries(campaignInputFormatter.formatToParts(date).map(({ type, value }) => [type, value]))
  return `${parts.year}-${parts.month}-${parts.day}T${parts.hour}:${parts.minute}`
}

export function parseCampaignTimeInput(value: string): string {
  const date = new Date(`${value}:00+08:00`)
  if (!Number.isFinite(date.getTime()) || campaignTimeInput(date) !== value) {
    throw new RangeError('Invalid campaign date')
  }
  return date.toISOString()
}
