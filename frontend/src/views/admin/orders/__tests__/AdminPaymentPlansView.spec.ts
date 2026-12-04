import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import AdminPaymentPlansView from '../AdminPaymentPlansView.vue'

const { getPlans, getConfig, getGroups, updatePlan } = vi.hoisted(() => ({
  getPlans: vi.fn(),
  getConfig: vi.fn(),
  getGroups: vi.fn(),
  updatePlan: vi.fn(),
}))

vi.mock('@/api/admin/payment', () => ({
  adminPaymentAPI: {
    getPlans,
    getConfig,
    updatePlan,
  },
}))

vi.mock('@/api/admin', () => ({
  default: {
    groups: {
      getAll: getGroups,
    },
  },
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

const DataTableStub = {
  props: ['data'],
  template: `
    <div>
      <div v-for="row in data" :key="row.id">
        <slot name="cell-price" :value="row.price" :row="row" />
        <slot name="cell-for_sale" :value="row.for_sale" :row="row" />
      </div>
    </div>
  `,
}

const mountPlans = () => mount(AdminPaymentPlansView, {
  global: {
    plugins: [createPinia()],
    stubs: {
      AppLayout: { template: '<div><slot /></div>' },
      DataTable: DataTableStub,
      ConfirmDialog: true,
      GroupBadge: true,
      Icon: true,
      PlanEditDialog: true,
    },
  },
})

describe('AdminPaymentPlansView', () => {
  beforeEach(() => {
    getGroups.mockResolvedValue([])
    getConfig.mockResolvedValue({ data: {} })
    getPlans.mockResolvedValue({
      data: [
        {
          id: 1,
          name: 'CNY plan',
          group_id: 1,
          price: 499,
          original_price: 599,
          currency: 'CNY',
          validity_days: 30,
          validity_unit: 'day',
          sort_order: 0,
          for_sale: true,
          features: [],
        },
        {
          id: 2,
          name: 'Legacy plan',
          group_id: 1,
          price: 10,
          original_price: 0,
          currency: '',
          validity_days: 30,
          validity_unit: 'day',
          sort_order: 0,
          for_sale: true,
          features: [],
        },
      ],
    })
  })

  it('uses the configured currency symbol and keeps legacy prices in USD', async () => {
    const wrapper = mountPlans()
    await flushPromises()

    expect(wrapper.text()).toContain('¥499.00CNY')
    expect(wrapper.text()).toContain('¥599.00')
    expect(wrapper.text()).toContain('$10.00')
  })

  it('uses the shared enabled state for an on-sale plan', async () => {
    updatePlan.mockResolvedValueOnce({})
    const wrapper = mountPlans()
    await flushPromises()

    const toggle = wrapper.get('[role="switch"][aria-label="CNY plan · payment.admin.forSale"]')
    expect(toggle.attributes('aria-checked')).toBe('true')
    expect(toggle.classes()).toContain('switch-active')

    await toggle.trigger('click')
    await flushPromises()

    expect(updatePlan).toHaveBeenCalledWith(1, { for_sale: false })
    expect(toggle.attributes('aria-checked')).toBe('false')
    expect(toggle.classes()).not.toContain('switch-active')
  })
})
