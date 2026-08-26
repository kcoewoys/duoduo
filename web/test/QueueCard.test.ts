import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import QueueCard from '../components/QueueCard.vue'

const item = {
  id: 'AbCd123456', body: '测试内容', ownerId: 'dev_owner', status: 'active' as const,
  createdAt: new Date().toISOString(), expiresAt: new Date(Date.now() + 1000).toISOString()
}

describe('QueueCard', () => {
  it('allows another device to claim', async () => {
    const wrapper = mount(QueueCard, { props: { item, own: false } })
    await wrapper.get('button').trigger('click')
    expect(wrapper.emitted('claim')).toHaveLength(1)
  })

  it('prevents the owner from claiming', () => {
    const wrapper = mount(QueueCard, { props: { item, own: true } })
    expect(wrapper.get('button').attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('我发布的')
  })

  it('shows a claimed item as disabled', () => {
    const wrapper = mount(QueueCard, { props: { item: { ...item, status: 'claimed' }, own: false } })
    expect(wrapper.get('button').attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('已领取')
  })
})
