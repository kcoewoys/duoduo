import { describe, expect, it } from 'vitest'
import type { QueueItem } from '~/components/QueueCard.vue'
import { firstClaimableItem, sameQueue } from '~/utils/queue'

const item = (id: string, ownerId: string): QueueItem => ({
  id, ownerId, body: '12345678', status: 'active', createdAt: '', expiresAt: ''
})

describe('firstClaimableItem', () => {
  it('skips the current device own item', () => {
    const other = item('other', 'device-b')
    expect(firstClaimableItem([item('own', 'device-a'), other], 'device-a')).toBe(other)
  })

  it('detects whether the visible queue actually changed', () => {
    const first = item('first', 'device-a')
    expect(sameQueue([first], [{ ...first }])).toBe(true)
    expect(sameQueue([first], [item('second', 'device-b')])).toBe(false)
  })
})
