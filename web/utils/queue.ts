import type { QueueItem } from '~/components/QueueCard.vue'

export function firstClaimableItem(items: QueueItem[], deviceId: string) {
  return items.find(item => item.status === 'active' && item.ownerId !== deviceId)
}

export function sameQueue(left: QueueItem[], right: QueueItem[]) {
  return left.length === right.length && left.every((item, index) => item.id === right[index]?.id && item.status === right[index]?.status)
}
