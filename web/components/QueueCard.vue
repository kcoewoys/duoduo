<script setup lang="ts">
export type QueueItem = {
  id: string
  body: string
  ownerId: string
  status: 'active' | 'claimed'
  createdAt: string
  expiresAt: string
  claiming?: boolean
}

const props = defineProps<{ item: QueueItem; own: boolean }>()
defineEmits<{ claim: [item: QueueItem] }>()

const maskedCode = computed(() => {
  const code = props.item.body.trim()
  return code.length > 5 ? `${code.slice(0, 3)}**${code.slice(-3)}` : code
})

const time = computed(() => new Intl.DateTimeFormat('zh-CN', {
  month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false
}).format(new Date(props.item.createdAt)).replaceAll('/', '/'))
</script>

<template>
  <article class="flex min-h-[66px] items-center rounded-xl border border-[#9be9b8] bg-[#effcf4] px-3 py-2.5">
    <div class="min-w-0">
      <p class="font-mono text-[17px] font-black tracking-[0.15em] text-[#086650]">{{ maskedCode }}</p>
      <p class="mt-1 truncate text-[11px] text-[#a8b0bc]">{{ time }}<span v-if="own">　我发布的</span></p>
    </div>
    <button
      type="button"
      class="ml-auto min-h-10 min-w-[76px] rounded-xl border border-[#77e9a2] bg-[#edfff4] px-3 text-sm font-black text-[#11884b] transition active:scale-95 disabled:cursor-not-allowed disabled:opacity-50"
      :disabled="item.status !== 'active' || own || item.claiming"
      :aria-label="`${item.status === 'claimed' ? '已领取' : own ? '我发布的' : item.claiming ? '使用中' : '使用'}：${item.body}`"
      @click="$emit('claim', item)"
    >
      {{ item.status === 'claimed' ? '已领取' : own ? '我的' : item.claiming ? '使用中…' : '↗ 使用' }}
    </button>
  </article>
</template>
