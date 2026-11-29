import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import UserMailDialog from '../UserMailDialog.vue'
import type { UserMailJobDetail } from '@/api/admin/userMail'

const {
  getUserMail, getUserMailQueueStatus, listUserMail, previewUserMail, queueUserMail,
  resumeUserMailQueue, retryFailedUserMailRecipients, retryUserMailRecipient,
} = vi.hoisted(() => ({
  getUserMail: vi.fn(),
  getUserMailQueueStatus: vi.fn(),
  listUserMail: vi.fn(),
  previewUserMail: vi.fn(),
  queueUserMail: vi.fn(),
  resumeUserMailQueue: vi.fn(),
  retryFailedUserMailRecipients: vi.fn(),
  retryUserMailRecipient: vi.fn(),
}))

vi.mock('@/api/admin/userMail', () => ({
  getUserMail,
  getUserMailQueueStatus,
  listUserMail,
  previewUserMail,
  queueUserMail,
  resumeUserMailQueue,
  retryFailedUserMailRecipients,
  retryUserMailRecipient,
}))

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({
    t: (key: string) => key === 'admin.userMail.errors.USER_MAIL_SMTP_RESUME_FAILED' ? 'SMTP verification failed' : key,
    locale: { value: 'zh' },
  }),
}))

function mountDialog(props: { selectedUserIds: number[]; filters: { api_key_group_id?: number }; singleEmail?: string }) {
  return mount(UserMailDialog, {
    props,
    global: {
      stubs: { BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' }, Icon: true },
    },
  })
}

async function setDraft(dialog: ReturnType<typeof mountDialog>) {
  await dialog.get('input[placeholder="admin.userMail.subjectPlaceholder"]').setValue('维护通知')
  await dialog.get('textarea').setValue('维护时间为 02:00。')
}

async function preview(dialog: ReturnType<typeof mountDialog>) {
  const button = dialog.findAll('button').find(button => button.text() === 'admin.userMail.previewAction')
  await button!.trigger('click')
  await flushPromises()
}

describe('user mail recipient scopes', () => {
  beforeEach(() => {
    getUserMail.mockReset()
    getUserMailQueueStatus.mockReset()
    listUserMail.mockReset()
    previewUserMail.mockReset()
    queueUserMail.mockReset()
    resumeUserMailQueue.mockReset()
    retryFailedUserMailRecipients.mockReset()
    retryUserMailRecipient.mockReset()
    getUserMailQueueStatus.mockResolvedValue({ paused: false })
    previewUserMail.mockResolvedValue({ html: '<p>维护时间</p>', user_ids: [7], skipped: 0 })
  })

  it('clears the preview when changing scopes and sends an empty filter for all site users', async () => {
    const dialog = mountDialog({ selectedUserIds: [7], filters: { api_key_group_id: 2 } })
    const scope = dialog.get('select')
    expect(scope.element.value).toBe('selected')
    await setDraft(dialog)
    await preview(dialog)
    expect(previewUserMail).toHaveBeenLastCalledWith(expect.any(Object), { user_ids: [7] })
    expect(dialog.find('iframe').exists()).toBe(true)

    await scope.setValue('filtered')
    expect(dialog.find('iframe').exists()).toBe(false)
    await preview(dialog)
    expect(previewUserMail).toHaveBeenLastCalledWith(expect.any(Object), { filters: { api_key_group_id: 2 } })

    await scope.setValue('all')
    expect(dialog.find('iframe').exists()).toBe(false)
    expect(dialog.findAll('button').map(button => button.text())).not.toContain('admin.userMail.sendTo')
    await preview(dialog)
    expect(previewUserMail).toHaveBeenLastCalledWith(expect.any(Object), { filters: {} })
    expect(queueUserMail).not.toHaveBeenCalled()
    dialog.unmount()
  })

  it('defaults to all users when the list has no filters or selections', () => {
    const dialog = mountDialog({ selectedUserIds: [], filters: {} })
    expect(dialog.get('select').element.value).toBe('all')
    dialog.unmount()
  })

  it('keeps single-user mail locked to that recipient', async () => {
    const dialog = mountDialog({ selectedUserIds: [7], filters: { api_key_group_id: 2 }, singleEmail: 'user@example.test' })
    expect(dialog.find('select').exists()).toBe(false)
    expect(dialog.text()).toContain('user@example.test')
    await setDraft(dialog)
    await preview(dialog)
    expect(previewUserMail).toHaveBeenLastCalledWith(expect.any(Object), { user_ids: [7] })
    dialog.unmount()
  })

  it('shows a persisted pause on open and keeps it until SMTP verification succeeds', async () => {
    getUserMailQueueStatus.mockResolvedValue({ paused: true })
    resumeUserMailQueue
      .mockRejectedValueOnce({ reason: 'USER_MAIL_SMTP_RESUME_FAILED' })
      .mockResolvedValueOnce({ paused: false })
    const dialog = mountDialog({ selectedUserIds: [], filters: {} })
    await flushPromises()

    expect(dialog.get('[role="status"]').text()).toContain('admin.userMail.queuePaused')
    const resume = dialog.findAll('button').find(button => button.text() === 'admin.userMail.resumeQueue')!
    await resume.trigger('click')
    await flushPromises()
    expect(dialog.get('[role="alert"]').text()).toBe('SMTP verification failed')
    expect(dialog.get('[role="status"]').text()).toContain('admin.userMail.queuePaused')

    await resume.trigger('click')
    await flushPromises()
    expect(dialog.find('[role="status"]').exists()).toBe(false)
    expect(dialog.find('[role="alert"]').exists()).toBe(false)
    dialog.unmount()
  })

  it('refreshes pause state with selected-job polling and stops polling after close', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const job = {
      id: 'job-1', subject: 'Service update', created_at: '2026-11-29T08:00:00Z', is_test: false,
      pending: 1, accepted: 0, failed: 0, skipped: 0, uncertain: 0,
    }
    listUserMail.mockResolvedValue({ items: [job], page: 1, pages: 1 })
    getUserMail.mockResolvedValue({
      ...job,
      recipients: [{ user_id: 7, email: 'user@example.test', status: 'pending' }],
    })
    const dialog = mountDialog({ selectedUserIds: [], filters: {} })
    try {
      const history = dialog.findAll('button').find(button => button.text() === 'admin.userMail.history')!
      await history.trigger('click')
      await flushPromises()
      const jobButton = dialog.findAll('button').find(button => button.text().includes(job.subject))!
      await jobButton.trigger('click')
      await flushPromises()

      getUserMailQueueStatus.mockResolvedValue({ paused: true })
      await vi.advanceTimersByTimeAsync(2500)
      expect(dialog.get('[role="status"]').text()).toContain('admin.userMail.queuePaused')
      const recipient = dialog.findAll('li').find(row => row.text().includes('user@example.test'))
      expect(recipient?.text()).toContain('admin.userMail.status.pending')
    } finally {
      dialog.unmount()
      const statusCalls = getUserMailQueueStatus.mock.calls.length
      await vi.advanceTimersByTimeAsync(5000)
      vi.useRealTimers()
      expect(getUserMailQueueStatus).toHaveBeenCalledTimes(statusCalls)
    }
  })

  it('requeues all failed recipients in one request and shows them as pending while paused', async () => {
    const job: UserMailJobDetail = {
      id: 'job-1', subject: 'Service update', created_at: '2026-11-29T08:00:00Z', is_test: false,
      pending: 0, accepted: 1, failed: 2, skipped: 0, uncertain: 0,
      recipients: [
        { user_id: 7, email: 'first@example.test', status: 'failed' },
        { user_id: 8, email: 'second@example.test', status: 'failed' },
        { user_id: 9, email: 'accepted@example.test', status: 'accepted' },
      ],
    }
    getUserMailQueueStatus.mockResolvedValue({ paused: true })
    listUserMail.mockResolvedValue({ items: [job], page: 1, pages: 1 })
    getUserMail.mockResolvedValue(job)

    let finishRetry!: (result: UserMailJobDetail) => void
    retryFailedUserMailRecipients.mockReturnValue(new Promise<UserMailJobDetail>(resolve => { finishRetry = resolve }))
    const dialog = mountDialog({ selectedUserIds: [], filters: {} })
    const button = (label: string) => dialog.findAll('button').find(item => item.text() === label)!
    try {
      await button('admin.userMail.history').trigger('click')
      await flushPromises()
      await dialog.findAll('button').find(item => item.text().includes(job.subject))!.trigger('click')
      await flushPromises()

      await button('admin.userMail.retryFailed').trigger('click')
      expect(retryFailedUserMailRecipients).toHaveBeenCalledTimes(1)
      expect(retryFailedUserMailRecipients).toHaveBeenCalledWith(job.id)
      expect(button('admin.userMail.retryingFailed').element.disabled).toBe(true)
      const individualRetry = button('admin.userMail.retry')
      expect(individualRetry.element.disabled).toBe(true)
      await individualRetry.trigger('click')
      expect(retryUserMailRecipient).not.toHaveBeenCalled()

      finishRetry({
        ...job,
        pending: 2,
        failed: 0,
        recipients: job.recipients.map(row => row.status === 'failed' ? { ...row, status: 'pending' } : row),
      })
      await flushPromises()
      expect(dialog.findAll('button').some(item => item.text() === 'admin.userMail.retryFailed')).toBe(false)
      expect(dialog.get('[role="status"]').text()).toContain('admin.userMail.queuePaused')
      expect(dialog.text()).toContain('admin.userMail.status.pending 2')
      expect(dialog.text()).toContain('admin.userMail.status.accepted 1')
    } finally {
      dialog.unmount()
    }
  })
})
