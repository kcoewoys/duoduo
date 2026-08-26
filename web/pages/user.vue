<script setup lang="ts">
import { copyClaimedText } from '~/utils/clipboard'

const { deviceId, recoverable, initialize, api } = useDevice()
const stats = ref<{ deviceId: string; publishedCount: number; claimedCount: number } | null>(null)
const loading = ref(true)
const copied = ref(false)

onMounted(async () => {
  try {
    await initialize()
    stats.value = await api('/api/me')
  } finally {
    loading.value = false
  }
})

async function copyDeviceId() {
  if (!deviceId.value) return
  await copyClaimedText(Promise.resolve(deviceId.value))
  copied.value = true
  window.setTimeout(() => { copied.value = false }, 1500)
}
</script>

<template>
  <section class="pb-6 pt-5">
    <p class="mb-2 text-xs font-bold uppercase tracking-[0.22em] text-brand">MY DEVICE</p>
    <h1 class="text-[32px] font-black tracking-tight">我的数据</h1>
    <p class="mt-2 text-sm leading-6 text-slate-500">数据跟随当前浏览器指纹，无需注册账号。</p>

    <div v-if="loading" class="card mt-8 p-8 text-center text-sm text-slate-400">正在读取数据…</div>
    <template v-else-if="stats">
      <button type="button" class="card mt-8 w-full p-5 text-left active:scale-[0.99]" @click="copyDeviceId">
        <span class="text-xs font-bold text-slate-400">设备 ID · 点击复制</span>
        <span class="mt-2 block break-all font-mono text-[15px] font-bold text-ink">{{ stats.deviceId }}</span>
        <span class="mt-3 block text-xs" :class="recoverable ? 'text-emerald-600' : 'text-amber-600'">
          {{ copied ? '已复制' : recoverable ? '可通过浏览器指纹恢复' : '临时身份，清理浏览器数据后无法恢复' }}
        </span>
      </button>

      <div class="mt-4 grid grid-cols-2 gap-4">
        <div class="card p-5" data-testid="published-count">
          <p class="text-xs font-bold text-slate-400">累计发布</p>
          <p class="mt-3 text-4xl font-black tracking-tight">{{ stats.publishedCount }}</p>
          <p class="mt-2 text-xs text-slate-400">条内容</p>
        </div>
        <div class="card p-5" data-testid="claimed-count">
          <p class="text-xs font-bold text-slate-400">累计领取</p>
          <p class="mt-3 text-4xl font-black tracking-tight">{{ stats.claimedCount }}</p>
          <p class="mt-2 text-xs text-slate-400">条内容</p>
        </div>
      </div>
    </template>
    <div v-else class="card mt-8 p-8 text-center text-sm text-red-500">用户数据暂时不可用</div>
  </section>
</template>
